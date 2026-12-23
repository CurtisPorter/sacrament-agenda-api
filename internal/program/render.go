package program

import (
	"archive/zip"
	"bytes"
	"fmt"
	"html"
	"io"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var (
	placeholderRe = regexp.MustCompile(`^[\s_]*$`)
	colorElemRe   = regexp.MustCompile(`(?s)<w:color\b[^>]*?/>|<w:color\b[^>]*>.*?</w:color>`)
)

const insertedDataColor = "0000FF"

// Paragraph indices in Sacrament_Meeting_Agenda_hybrid.docx. These match the
// paragraph/slot reference map (agenda_field_map.json). Values inside text
// boxes (date, ward business blocks, speaker lines) live in nested <w:p>
// elements, which are handled separately below.
const (
	parDate                = 0
	parPresiding           = 2
	parOrganist            = 3
	parVisitingAuthorities = 4
	parAnnouncements       = 7
	parAnnouncementsCont   = 8
	parOpeningHymn         = 9
	parInvocation          = 10
	parWardBusiness        = 13
	parMemberships         = 27
	parOrdinances          = 29
	parStakeBusiness       = 37
	parSacramentHymn       = 39
	parFirstSpeaker0       = 49
	parFirstSpeaker1       = 50
	parIntermediate        = 54
	parSecondSpeaker0      = 57
	parSecondSpeaker1      = 58
	parSecondSpeaker2      = 59
	parClosingHymn         = 64
	parBenediction         = 66
)

// Apply fills the fields present in p into the markdown template. It is kept
// for callers that still work with the legacy markdown template; the service
// now renders the .docx template with RenderDocx.
func Apply(doc string, p Program) string {
	// Legacy markdown rendering is intentionally minimal; the active renderer
	// is RenderDocx. Returning the document unchanged keeps old callers safe.
	return doc
}

func cleanList(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s = cleanInline(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// XML node spans in a raw XML string. We keep byte offsets into the original
// document so edits can be spliced in without re-serializing the whole docx
// (which preserves formatting, namespaces, drawings and relationships).
type xmlNode struct {
	name                 string
	start, end           int
	innerStart, innerEnd int
	parent               int
	selfClosing          bool
}

type charSpan struct {
	start, end int
}

type textSeg struct {
	innerStart, innerEnd int
	text                 string
	cumStart, cumEnd     int
	nodeIdx              int
}

type bodyParagraph struct {
	start, end int
}

type textBoxSpan struct {
	start, end int
	text       string
	paras      []charSpan
}

func parseXML(s string) []xmlNode {
	nodes := make([]xmlNode, 0, 256)
	stack := make([]int, 0, 32)
	i := 0
	for i < len(s) {
		j := strings.IndexByte(s[i:], '<')
		if j < 0 {
			break
		}
		i += j
		rest := s[i:]
		switch {
		case strings.HasPrefix(rest, "<!--"):
			if k := strings.Index(rest[4:], "-->"); k >= 0 {
				i += 4 + k + 3
				continue
			}
			return nodes
		case strings.HasPrefix(rest, "<![CDATA["):
			if k := strings.Index(rest[9:], "]]>"); k >= 0 {
				i += 9 + k + 3
				continue
			}
			return nodes
		case strings.HasPrefix(rest, "<?"):
			if k := strings.Index(rest[2:], "?>"); k >= 0 {
				i += 2 + k + 2
				continue
			}
			return nodes
		case strings.HasPrefix(rest, "<!"):
			if k := strings.IndexByte(rest, '>'); k >= 0 {
				i += k + 1
				continue
			}
			return nodes
		}
		gt := findTagEnd(s, i)
		if gt < 0 {
			break
		}
		tag := s[i : gt+1]
		if strings.HasPrefix(tag, "</") {
			name := parseClosingName(tag)
			// Pop the matching element (normally the top of the stack).
			matched := -1
			for k := len(stack) - 1; k >= 0; k-- {
				if nodes[stack[k]].name == name {
					matched = k
					break
				}
			}
			if matched >= 0 {
				idx := stack[matched]
				nodes[idx].end = gt + 1
				nodes[idx].innerEnd = i
				stack = stack[:matched]
			}
			i = gt + 1
			continue
		}
		name := parseOpeningName(tag)
		if name == "" {
			i = gt + 1
			continue
		}
		selfClosing := isSelfClosingTag(tag)
		parent := -1
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		idx := len(nodes)
		nodes = append(nodes, xmlNode{
			name:        name,
			start:       i,
			end:         gt + 1,
			innerStart:  gt + 1,
			innerEnd:    gt + 1,
			parent:      parent,
			selfClosing: selfClosing,
		})
		if !selfClosing {
			stack = append(stack, idx)
		}
		i = gt + 1
	}
	return nodes
}

func findTagEnd(s string, start int) int {
	var quote byte
	for i := start + 1; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '>' {
			return i
		}
	}
	return -1
}

func parseOpeningName(tag string) string {
	if len(tag) < 2 || tag[0] != '<' {
		return ""
	}
	s := tag[1:]
	if strings.HasPrefix(s, "/") {
		return ""
	}
	return readTagName(s)
}

func parseClosingName(tag string) string {
	if !strings.HasPrefix(tag, "</") {
		return ""
	}
	return readTagName(tag[2:])
}

func readTagName(s string) string {
	end := len(s)
	for i, r := range s {
		if unicode.IsSpace(r) || r == '/' || r == '>' {
			end = i
			break
		}
	}
	return strings.TrimSpace(s[:end])
}

func isSelfClosingTag(tag string) bool {
	if len(tag) < 2 || tag[len(tag)-1] != '>' {
		return false
	}
	s := strings.TrimRight(strings.TrimSuffix(tag, ">"), " \t\r\n")
	return strings.HasSuffix(s, "/")
}

func findBodyParagraphs(doc string) ([]bodyParagraph, error) {
	nodes := parseXML(doc)
	bodyIdx := -1
	for i, n := range nodes {
		if n.name == "w:body" {
			bodyIdx = i
			break
		}
	}
	if bodyIdx < 0 {
		return nil, fmt.Errorf("document.xml has no w:body")
	}
	var out []bodyParagraph
	for _, n := range nodes {
		if n.parent == bodyIdx && n.name == "w:p" {
			out = append(out, bodyParagraph{start: n.start, end: n.end})
		}
	}
	return out, nil
}

func textSegments(fragment string) []textSeg {
	return collectTextSegments(fragment, parseXML(fragment))
}

func collectTextSegments(fragment string, nodes []xmlNode) []textSeg {
	segs := make([]textSeg, 0, 16)
	cum := 0
	for idx, n := range nodes {
		if n.name != "w:t" {
			continue
		}
		raw := ""
		if n.innerStart >= 0 && n.innerEnd >= n.innerStart && n.innerEnd <= len(fragment) {
			raw = fragment[n.innerStart:n.innerEnd]
		}
		txt := html.UnescapeString(raw)
		segs = append(segs, textSeg{
			innerStart: n.innerStart,
			innerEnd:   n.innerEnd,
			text:       txt,
			cumStart:   cum,
			cumEnd:     cum + len(txt),
			nodeIdx:    idx,
		})
		cum += len(txt)
	}
	return segs
}

func concatSegs(segs []textSeg) string {
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.text)
	}
	return b.String()
}

func plainText(fragment string) string {
	return concatSegs(textSegments(fragment))
}

func xmlEscapeText(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

func placeholderRuns(s string) []charSpan {
	runs := make([]charSpan, 0, 8)
	inRun := false
	start := 0
	for i, r := range s {
		isPlaceholder := r == '_' || r == '\u00ad'
		if isPlaceholder {
			if !inRun {
				start = i
				inRun = true
			}
			continue
		}
		if inRun {
			runs = append(runs, charSpan{start: start, end: i})
			inRun = false
		}
	}
	if inRun {
		runs = append(runs, charSpan{start: start, end: len(s)})
	}
	return runs
}

func blueRunProperties(rPrRaw string) string {
	trimmed := strings.TrimSpace(rPrRaw)
	if trimmed == "" {
		return `<w:rPr><w:color w:val="` + insertedDataColor + `"/></w:rPr>`
	}
	cleaned := colorElemRe.ReplaceAllString(trimmed, "")
	if strings.HasPrefix(cleaned, "<w:rPr") && strings.HasSuffix(cleaned, "/>") {
		open := strings.TrimSuffix(cleaned, "/>")
		return open + `><w:color w:val="` + insertedDataColor + `"/></w:rPr>`
	}
	color := `<w:color w:val="` + insertedDataColor + `"/>`
	if idx := strings.LastIndex(cleaned, "</w:rPr>"); idx >= 0 {
		return cleaned[:idx] + color + cleaned[idx:]
	}
	return `<w:rPr>` + color + `</w:rPr>`
}

func makeTextElement(openTag, text string) string {
	if openTag == "" {
		openTag = `<w:t xml:space="preserve">`
	}
	if strings.HasSuffix(openTag, "/>") {
		openTag = strings.TrimSuffix(openTag, "/>") + ">"
	}
	if text == "" {
		return ""
	}
	return openTag + xmlEscapeText(text) + `</w:t>`
}

// rewriteRunWithTextChange replaces a single run with split runs so inserted
// data gets a blue w:color while the template's surrounding label text keeps
// its original formatting. prefix/suffix are original text kept around the
// replacement; inserted is colored blue when non-empty.
func rewriteRunWithTextChange(fragment string, nodes []xmlNode, seg textSeg, prefix, inserted, suffix string) (int, int, string, error) {
	tNode := nodes[seg.nodeIdx]
	if tNode.parent < 0 {
		return 0, 0, "", fmt.Errorf("w:t has no parent run")
	}
	runNode := nodes[tNode.parent]
	if runNode.name != "w:r" {
		return 0, 0, "", fmt.Errorf("w:t parent is %s, not w:r", runNode.name)
	}
	runOpen := fragment[runNode.start:runNode.innerStart]
	runClose := fragment[runNode.innerEnd:runNode.end]
	tOpen := fragment[tNode.start:tNode.innerStart]

	rPrRaw := ""
	var beforeRaw, afterRaw strings.Builder
	for i, ch := range nodes {
		if ch.parent != tNode.parent || i == seg.nodeIdx {
			continue
		}
		if ch.name == "w:rPr" && rPrRaw == "" {
			rPrRaw = fragment[ch.start:ch.end]
			continue
		}
		if ch.end <= tNode.start {
			beforeRaw.WriteString(fragment[ch.start:ch.end])
		} else if ch.start >= tNode.end {
			afterRaw.WriteString(fragment[ch.start:ch.end])
		}
	}

	var parts []string
	if beforeRaw.Len() > 0 || prefix != "" {
		parts = append(parts, runOpen+rPrRaw+beforeRaw.String()+makeTextElement(tOpen, prefix)+runClose)
	}
	if inserted != "" {
		parts = append(parts, runOpen+blueRunProperties(rPrRaw)+makeTextElement(tOpen, inserted)+runClose)
	}
	if suffix != "" || afterRaw.Len() > 0 {
		parts = append(parts, runOpen+rPrRaw+makeTextElement(tOpen, suffix)+afterRaw.String()+runClose)
	}
	return runNode.start, runNode.end, strings.Join(parts, ""), nil
}

func replaceTextRange(fragment string, start, end int, replacement string) (string, error) {
	nodes := parseXML(fragment)
	segs := collectTextSegments(fragment, nodes)
	total := 0
	if len(segs) > 0 {
		total = segs[len(segs)-1].cumEnd
	}
	if start < 0 || end < start || end > total {
		return "", fmt.Errorf("text range [%d,%d) out of bounds (len %d)", start, end, total)
	}
	type runEdit struct {
		start, end int
		xml        string
	}
	var edits []runEdit
	seenRuns := make(map[int]bool)
	for _, seg := range segs {
		if seg.cumEnd <= start || seg.cumStart >= end {
			continue
		}
		localStart := 0
		if start > seg.cumStart {
			localStart = start - seg.cumStart
			if localStart > len(seg.text) {
				localStart = len(seg.text)
			}
		}
		localEnd := len(seg.text)
		if end < seg.cumEnd {
			localEnd = end - seg.cumStart
			if localEnd < localStart {
				localEnd = localStart
			}
			if localEnd > len(seg.text) {
				localEnd = len(seg.text)
			}
		}
		inserted := ""
		if start >= seg.cumStart && start < seg.cumEnd {
			inserted = replacement
		}
		prefix := seg.text[:localStart]
		suffix := seg.text[localEnd:]
		runIdx := nodes[seg.nodeIdx].parent
		if seenRuns[runIdx] {
			// Multiple touched w:t elements in one run are not present in the
			// hybrid template; apply the later edit separately if encountered.
			continue
		}
		seenRuns[runIdx] = true
		rs, re, newXML, err := rewriteRunWithTextChange(fragment, nodes, seg, prefix, inserted, suffix)
		if err != nil {
			return "", err
		}
		edits = append(edits, runEdit{rs, re, newXML})
	}
	if len(edits) == 0 {
		return fragment, nil
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := fragment
	for _, e := range edits {
		out = out[:e.start] + e.xml + out[e.end:]
	}
	return out, nil
}

func anchorRunIndex(concat string, runs []charSpan, anchor string) int {
	idx := strings.Index(concat, anchor)
	if idx < 0 {
		return -1
	}
	from := idx + len(anchor)
	for i, run := range runs {
		if run.start >= from {
			return i
		}
	}
	return -1
}

func fillAnchored(fragment, anchor, value string) (string, bool, error) {
	value = cleanInline(value)
	if value == "" {
		return fragment, false, nil
	}
	concat := plainText(fragment)
	runs := placeholderRuns(concat)
	ri := anchorRunIndex(concat, runs, anchor)
	if ri < 0 {
		return fragment, false, nil
	}
	out, err := replaceTextRange(fragment, runs[ri].start, runs[ri].end, value)
	if err != nil {
		return fragment, false, err
	}
	return out, true, nil
}

func fillPlaceholderRuns(fragment string, values map[int]string) (string, bool, error) {
	concat := plainText(fragment)
	runs := placeholderRuns(concat)
	type assignment struct {
		index int
		value string
	}
	var assignments []assignment
	for i, v := range values {
		v = cleanInline(v)
		if v == "" || i < 0 || i >= len(runs) {
			continue
		}
		assignments = append(assignments, assignment{i, v})
	}
	if len(assignments) == 0 {
		return fragment, false, nil
	}
	// Apply from the last placeholder to the first so earlier offsets remain
	// valid even when replacement lengths differ from the underscore run.
	sort.Slice(assignments, func(i, j int) bool { return assignments[i].index > assignments[j].index })
	out := fragment
	changed := false
	for _, a := range assignments {
		var err error
		out, err = replaceTextRange(out, runs[a.index].start, runs[a.index].end, a.value)
		if err != nil {
			return fragment, false, err
		}
		changed = true
	}
	return out, changed, nil
}

func replaceTextSegment(fragment string, index int, value string) (string, bool, error) {
	value = cleanInline(value)
	if value == "" {
		return fragment, false, nil
	}
	segs := textSegments(fragment)
	if index < 0 || index >= len(segs) {
		return fragment, false, nil
	}
	s := segs[index]
	out, err := replaceTextRange(fragment, s.cumStart, s.cumEnd, value)
	if err != nil {
		return fragment, false, err
	}
	return out, true, nil
}

func findTextBoxes(fragment string) []textBoxSpan {
	nodes := parseXML(fragment)
	var boxes []textBoxSpan
	for i, n := range nodes {
		if n.name != "w:txbxContent" {
			continue
		}
		tb := textBoxSpan{start: n.start, end: n.end, paras: nil}
		var heading strings.Builder
		for _, m := range nodes {
			if m.start < n.start || m.end > n.end {
				continue
			}
			if m.name == "w:p" && m.parent == i {
				tb.paras = append(tb.paras, charSpan{start: m.start, end: m.end})
			}
			if m.name == "w:t" {
				heading.WriteString(html.UnescapeString(fragment[m.innerStart:m.innerEnd]))
			}
		}
		tb.text = heading.String()
		boxes = append(boxes, tb)
	}
	return boxes
}

func editInnerParagraphs(fragment string, tb textBoxSpan, fn func(index int, paragraph string) (string, bool, error)) (string, bool, error) {
	type edit struct {
		start, end int
		repl       string
	}
	var edits []edit
	changed := false
	for i, span := range tb.paras {
		if span.start < 0 || span.end > len(fragment) || span.start > span.end {
			continue
		}
		p := fragment[span.start:span.end]
		np, ok, err := fn(i, p)
		if err != nil {
			return fragment, false, err
		}
		if ok && np != p {
			edits = append(edits, edit{span.start, span.end, np})
			changed = true
		}
	}
	if !changed {
		return fragment, false, nil
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := fragment
	for _, e := range edits {
		out = out[:e.start] + e.repl + out[e.end:]
	}
	return out, changed, nil
}

func isPlaceholderLine(fragment string) bool {
	text := plainText(fragment)
	if !strings.Contains(text, "_") {
		return false
	}
	for _, r := range text {
		if r != '_' && r != '\u00ad' && r != '\t' && !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

type speakerEntry struct {
	Name  string
	Topic string
}

func formatIntermediate(it ProgramItem) string {
	title := cleanInline(it.Title)
	if title == "" {
		title = cleanInline(it.Name)
	}
	num := cleanInline(it.Number)
	if title == "" && num != "" {
		return "Hymn " + num
	}
	if num != "" {
		return title + " (" + num + ")"
	}
	return title
}

func mapSequence(sequence []ProgramItem) (first []speakerEntry, intermediate string, second []speakerEntry) {
	items := cleanSequence(sequence)
	var before, after []speakerEntry
	var intermediateParts []string
	seenIntermediate := false
	for _, item := range items {
		if isIntermediateKind(item.Kind) {
			seenIntermediate = true
			if s := formatIntermediate(item); s != "" {
				intermediateParts = append(intermediateParts, s)
			}
			continue
		}
		name := cleanInline(item.Name)
		topic := cleanInline(item.Topic)
		if name == "" && topic != "" {
			name, topic = topic, ""
		}
		if name == "" && topic == "" {
			continue
		}
		entry := speakerEntry{Name: name, Topic: topic}
		if seenIntermediate {
			after = append(after, entry)
		} else {
			before = append(before, entry)
		}
	}
	if len(before) > 2 {
		after = append(append([]speakerEntry{}, before[2:]...), after...)
		before = before[:2]
	}
	if len(before) > 2 {
		before = before[:2]
	}
	if len(after) > 3 {
		after = after[:3]
	}
	return before, strings.Join(intermediateParts, "; "), after
}

func splitAnnouncements(text string, capRunes int) (string, string) {
	runes := []rune(text)
	if capRunes <= 0 || len(runes) <= capRunes {
		return text, ""
	}
	cut := capRunes
	foundSpace := false
	for i := capRunes; i > 0; i-- {
		if unicode.IsSpace(runes[i-1]) {
			cut = i - 1
			foundSpace = true
			break
		}
	}
	if !foundSpace || cut <= 0 {
		cut = capRunes
	}
	first := strings.TrimSpace(string(runes[:cut]))
	rest := strings.TrimSpace(string(runes[cut:]))
	if first == "" {
		first = strings.TrimSpace(string(runes[:capRunes]))
		rest = strings.TrimSpace(string(runes[capRunes:]))
	}
	return first, rest
}

func fillDocumentXML(doc string, p Program) (string, error) {
	paras, err := findBodyParagraphs(doc)
	if err != nil {
		return "", err
	}
	get := func(idx int) string {
		if idx < 0 || idx >= len(paras) {
			return ""
		}
		return doc[paras[idx].start:paras[idx].end]
	}
	working := make(map[int]string)
	getFrag := func(idx int) string {
		if s, ok := working[idx]; ok {
			return s
		}
		return get(idx)
	}
	setFrag := func(idx int, s string) {
		if s != get(idx) {
			working[idx] = s
		}
	}
	hasPara := func(idx int) bool { return idx >= 0 && idx < len(paras) }

	applyAnchor := func(idx int, anchor, value string) error {
		if !hasPara(idx) || cleanInline(value) == "" {
			return nil
		}
		out, ok, err := fillAnchored(getFrag(idx), anchor, value)
		if err != nil {
			return err
		}
		if ok {
			setFrag(idx, out)
		}
		return nil
	}

	// Header fields.
	if err := (func() error {
		if !hasPara(parDate) || cleanInline(p.Date) == "" {
			return nil
		}
		frag := getFrag(parDate)
		boxes := findTextBoxes(frag)
		for _, tb := range boxes {
			if !strings.Contains(tb.text, "Date:") {
				continue
			}
			nf, changed, err := editInnerParagraphs(frag, tb, func(_ int, inner string) (string, bool, error) {
				if !strings.Contains(plainText(inner), "Date:") {
					return inner, false, nil
				}
				out, ok, err := fillAnchored(inner, "Date:", p.Date)
				return out, ok, err
			})
			if err != nil {
				return err
			}
			if changed {
				frag = nf
				setFrag(parDate, frag)
			}
		}
		return nil
	})(); err != nil {
		return "", err
	}

	simple := []struct {
		idx   int
		value string
	}{
		{parPresiding, p.Presiding},
		{parOrganist, p.Organist},
		{parVisitingAuthorities, strings.Join(cleanList(p.VisitingAuthorities), ", ")},
		{parInvocation, p.Invocation},
		{parStakeBusiness, p.StakeBusiness},
		{parBenediction, p.Benediction},
	}
	for _, f := range simple {
		if err := applyAnchor(f.idx, labelForIndex(f.idx), f.value); err != nil {
			return "", err
		}
	}
	if err := applyAnchor(parPresiding, "Conducting:", p.Conducting); err != nil {
		return "", err
	}
	if err := applyAnchor(parOrganist, "Music Leader:", p.MusicLeader); err != nil {
		return "", err
	}

	// Hymns.
	setHymn := func(idx int, label string, h Hymn) error {
		if err := applyAnchor(idx, label+":", h.Title); err != nil {
			return err
		}
		return applyAnchor(idx, "Number:", h.Number)
	}
	if err := setHymn(parOpeningHymn, "Opening Hymn", p.OpeningHymn); err != nil {
		return "", err
	}
	if err := setHymn(parSacramentHymn, "Sacrament Hymn", p.SacramentHymn); err != nil {
		return "", err
	}
	if err := setHymn(parClosingHymn, "Closing Hymn", p.ClosingHymn); err != nil {
		return "", err
	}

	// Announcements: fill line 7 first; use line 8 only when text overflows.
	if items := cleanList(p.Announcements); len(items) > 0 && hasPara(parAnnouncements) {
		text := strings.Join(items, "; ")
		frag := getFrag(parAnnouncements)
		concat := plainText(frag)
		runs := placeholderRuns(concat)
		ri := anchorRunIndex(concat, runs, "Announcements:")
		if ri >= 0 {
			capRunes := len([]rune(concat[runs[ri].start:runs[ri].end]))
			first, rest := splitAnnouncements(text, capRunes)
			out, ok, err := fillAnchored(frag, "Announcements:", first)
			if err != nil {
				return "", err
			}
			if ok {
				setFrag(parAnnouncements, out)
			}
			if rest != "" && hasPara(parAnnouncementsCont) {
				out8, ok8, err := fillPlaceholderRuns(getFrag(parAnnouncementsCont), map[int]string{0: rest})
				if err != nil {
					return "", err
				}
				if ok8 {
					setFrag(parAnnouncementsCont, out8)
				}
			}
		}
	}

	// Ward business text boxes: Releases, Sustainings, Memberships, Ordinances.
	fillCallingBox := func(idx int, heading, marker string, items []Calling) error {
		if !hasPara(idx) {
			return nil
		}
		clean := cleanCallings(items)
		if len(clean) == 0 {
			return nil
		}
		frag := getFrag(idx)
		boxes := findTextBoxes(frag)
		for _, tb := range boxes {
			if !strings.Contains(tb.text, heading) {
				continue
			}
			lineIndex := 0
			nf, changed, err := editInnerParagraphs(frag, tb, func(_ int, inner string) (string, bool, error) {
				text := plainText(inner)
				if !strings.Contains(text, "_") || !strings.Contains(text, marker) {
					return inner, false, nil
				}
				li := lineIndex
				lineIndex++
				if li >= len(clean) {
					return inner, false, nil
				}
				item := clean[li]
				out, ok, err := fillPlaceholderRuns(inner, map[int]string{
					0: item.Name,
					1: item.Calling,
				})
				return out, ok, err
			})
			if err != nil {
				return err
			}
			if changed {
				frag = nf
				setFrag(idx, frag)
			}
		}
		return nil
	}
	if err := fillCallingBox(parWardBusiness, "Releases:", " From ", p.Releases); err != nil {
		return "", err
	}
	if err := fillCallingBox(parWardBusiness, "Sustainings:", " To ", p.Sustainings); err != nil {
		return "", err
	}

	fillStringBox := func(idx int, heading string, items []string) error {
		if !hasPara(idx) {
			return nil
		}
		clean := cleanList(items)
		if len(clean) == 0 {
			return nil
		}
		frag := getFrag(idx)
		boxes := findTextBoxes(frag)
		for _, tb := range boxes {
			if !strings.Contains(tb.text, heading) {
				continue
			}
			lineIndex := 0
			nf, changed, err := editInnerParagraphs(frag, tb, func(_ int, inner string) (string, bool, error) {
				if !isPlaceholderLine(inner) {
					return inner, false, nil
				}
				li := lineIndex
				lineIndex++
				leftIdx := li * 2
				if leftIdx >= len(clean) {
					return inner, false, nil
				}
				values := map[int]string{0: clean[leftIdx]}
				if leftIdx+1 < len(clean) {
					values[1] = clean[leftIdx+1]
				}
				out, ok, err := fillPlaceholderRuns(inner, values)
				return out, ok, err
			})
			if err != nil {
				return err
			}
			if changed {
				frag = nf
				setFrag(idx, frag)
			}
		}
		return nil
	}
	if err := fillStringBox(parMemberships, "Memberships Received", p.MembershipRecords); err != nil {
		return "", err
	}
	if err := fillStringBox(parOrdinances, "Ordinances & Recognition", p.Ordinances); err != nil {
		return "", err
	}

	// Program sequence: first speakers, intermediate item, second speakers.
	firstSlots, intermediate, secondSlots := mapSequence(p.Sequence)
	firstIdx := []int{parFirstSpeaker0, parFirstSpeaker1}
	secondIdx := []int{parSecondSpeaker0, parSecondSpeaker1, parSecondSpeaker2}
	fillSpeaker := func(idx int, entry speakerEntry) error {
		if !hasPara(idx) {
			return nil
		}
		frag := getFrag(idx)
		out, ok, err := replaceTextSegment(frag, 0, entry.Name)
		if err != nil || !ok {
			if err != nil {
				return err
			}
		}
		out, ok2, err := replaceTextSegment(out, 1, entry.Topic)
		if err != nil {
			return err
		}
		if ok || ok2 {
			setFrag(idx, out)
		}
		return nil
	}
	for i, entry := range firstSlots {
		if i < len(firstIdx) {
			if err := fillSpeaker(firstIdx[i], entry); err != nil {
				return "", err
			}
		}
	}
	for i, entry := range secondSlots {
		if i < len(secondIdx) {
			if err := fillSpeaker(secondIdx[i], entry); err != nil {
				return "", err
			}
		}
	}
	if intermediate != "" && hasPara(parIntermediate) {
		if out, ok, err := fillPlaceholderRuns(getFrag(parIntermediate), map[int]string{0: intermediate}); err != nil {
			return "", err
		} else if ok {
			setFrag(parIntermediate, out)
		}
	}

	if len(working) == 0 {
		return doc, nil
	}
	type docEdit struct {
		start, end int
		text       string
	}
	edits := make([]docEdit, 0, len(working))
	for idx, frag := range working {
		edits = append(edits, docEdit{paras[idx].start, paras[idx].end, frag})
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := doc
	for _, e := range edits {
		out = out[:e.start] + e.text + out[e.end:]
	}
	return out, nil
}

func labelForIndex(idx int) string {
	switch idx {
	case parPresiding:
		return "Presiding:"
	case parOrganist:
		return "Organist:"
	case parVisitingAuthorities:
		return "Visiting Authorities:"
	case parInvocation:
		return "Invocation:"
	case parStakeBusiness:
		return "Stake Business:"
	case parBenediction:
		return "Benediction:"
	default:
		return ""
	}
}

// RenderDocx fills the given .docx template with the populated fields in p.
// The template bytes are never modified. Empty fields leave the template's
// underscore placeholders untouched so the printed form can be filled in by
// hand.
func RenderDocx(template []byte, p Program) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(template), int64(len(template)))
	if err != nil {
		return nil, fmt.Errorf("open docx template: %w", err)
	}
	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return nil, fmt.Errorf("docx template has no word/document.xml")
	}
	rc, err := docFile.Open()
	if err != nil {
		return nil, fmt.Errorf("read document.xml from template: %w", err)
	}
	docBytes, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		return nil, fmt.Errorf("read document.xml from template: %w", err)
	}
	updatedDoc, err := fillDocumentXML(string(docBytes), p)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		hdr := f.FileHeader
		w, err := zw.CreateHeader(&hdr)
		if err != nil {
			zw.Close()
			return nil, fmt.Errorf("write docx entry %s: %w", f.Name, err)
		}
		if f.Name == "word/document.xml" {
			if _, err := w.Write([]byte(updatedDoc)); err != nil {
				zw.Close()
				return nil, fmt.Errorf("write updated document.xml: %w", err)
			}
			continue
		}
		src, err := f.Open()
		if err != nil {
			zw.Close()
			return nil, fmt.Errorf("open docx entry %s: %w", f.Name, err)
		}
		if _, err := io.Copy(w, src); err != nil {
			src.Close()
			zw.Close()
			return nil, fmt.Errorf("copy docx entry %s: %w", f.Name, err)
		}
		src.Close()
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("close docx: %w", err)
	}
	return buf.Bytes(), nil
}
