package program

import (
	"regexp"
	"sort"
	"strings"
)

var (
	dateRe = regexp.MustCompile(`^(\*\*Date:\*\*\s*)(.*?)(\s*)$`)

	fieldReByLabel = map[string]*regexp.Regexp{
		"Presiding":            simpleFieldRe("Presiding"),
		"Conducting":           simpleFieldRe("Conducting"),
		"Organist":             simpleFieldRe("Organist"),
		"Music Leader":         simpleFieldRe("Music Leader"),
		"Visiting Authorities": simpleFieldRe("Visiting Authorities"),
		"Invocation":           simpleFieldRe("Invocation"),
		"Stake Business":       simpleFieldRe("Stake Business"),
		"Benediction":          simpleFieldRe("Benediction"),
	}

	hymnReByLabel = map[string]*regexp.Regexp{
		"Opening Hymn":   hymnFieldRe("Opening Hymn"),
		"Sacrament Hymn": hymnFieldRe("Sacrament Hymn"),
		"Closing Hymn":   hymnFieldRe("Closing Hymn"),
	}

	placeholderRe = regexp.MustCompile(`^[\s_]*$`)
)

func simpleFieldRe(label string) *regexp.Regexp {
	return regexp.MustCompile(`^(\*\s+\*\*` + regexp.QuoteMeta(label) + `:\*\*\s*)(.*?)(\s*)$`)
}

func hymnFieldRe(label string) *regexp.Regexp {
	return regexp.MustCompile(`^(\*\s+\*\*` + regexp.QuoteMeta(label) + `:\*\*\s*)(.*?)(\s+\*\*Number:\*\*\s*)(.*?)(\s*)$`)
}

// Apply fills the fields present in p into doc and returns the updated
// markdown. Empty fields are left as-is, so the same function works both for
// a fresh copy of the template and for an already completed program.
func Apply(doc string, p Program) string {
	lines := strings.Split(doc, "\n")

	if v := cleanInline(p.Date); v != "" {
		setField(&lines, dateRe, v)
	}

	simple := []struct {
		label string
		value string
	}{
		{"Presiding", p.Presiding},
		{"Conducting", p.Conducting},
		{"Organist", p.Organist},
		{"Music Leader", p.MusicLeader},
		{"Visiting Authorities", strings.Join(cleanList(p.VisitingAuthorities), ", ")},
		{"Invocation", p.Invocation},
		{"Stake Business", p.StakeBusiness},
		{"Benediction", p.Benediction},
	}
	for _, f := range simple {
		if v := cleanInline(f.value); v != "" {
			setField(&lines, fieldReByLabel[f.label], v)
		}
	}

	setHymn(&lines, hymnReByLabel["Opening Hymn"], p.OpeningHymn)
	setHymn(&lines, hymnReByLabel["Sacrament Hymn"], p.SacramentHymn)
	setHymn(&lines, hymnReByLabel["Closing Hymn"], p.ClosingHymn)

	replaceBulletsUnder(&lines, "**Announcements:**", 1, cleanList(p.Announcements))
	applySequence(&lines, p.Sequence)

	replaceTableRows(&lines, "### Sustainings", callingRows(p.Sustainings, false))
	replaceTableRows(&lines, "### Releases", callingRows(p.Releases, true))
	replaceTableRows(&lines, "### Memberships Received", twoColumnRows(cleanList(p.MembershipRecords)))
	replaceTableRows(&lines, "### Ordinances & Recognition", twoColumnRows(cleanList(p.Ordinances)))

	applyMeetingType(&lines, p.MeetingType)
	applyNotes(&lines, p.Notes)

	result := strings.Join(lines, "\n")
	for strings.Contains(result, "\n\n\n") {
		result = strings.ReplaceAll(result, "\n\n\n", "\n\n")
	}
	return result
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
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

// applySequence renders the ordered program section (speakers and musical
// items) into the template. The template has two "**Speaker(s):**" blocks with
// an intermediate-item slot between them, so we map the sequence onto that
// structure: speakers before the first intermediate item go in the first block,
// the intermediate item fills the middle slot, and remaining items (speakers or
// additional musical items) go in the trailing block.
func applySequence(lines *[]string, sequence []ProgramItem) {
	if len(sequence) == 0 {
		return
	}

	var before []string
	var intermediate string
	var after []string
	intermediateSeen := false

	for _, item := range sequence {
		switch strings.ToLower(strings.TrimSpace(item.Kind)) {
		case "speaker", "speakers", "":
			line := speakerLine(item.Name, item.Topic)
			if line == "" {
				continue
			}
			if intermediateSeen {
				after = append(after, line)
			} else {
				before = append(before, line)
			}
		case "intermediate_item", "intermediate", "hymn", "musical_number", "musical item", "musical":
			title := cleanInline(item.Title)
			if title == "" {
				title = cleanInline(item.Name)
			}
			if num := cleanInline(item.Number); num != "" {
				if title == "" {
					title = "Hymn " + num
				} else {
					title += " (" + num + ")"
				}
			}
			// Preserve placement even when details are unknown.
			if title == "" {
				title = "_____________________________________________________"
			}
			if !intermediateSeen {
				intermediate = title
				intermediateSeen = true
			} else {
				// Template only has one intermediate slot; keep extra musical
				// items in order in the trailing section.
				after = append(after, title)
			}
		}
	}

	// Sequence is the source of truth for this section; always normalize all
	// three template slots so stale content from a previous render is cleared.
	setBulletsUnder(lines, "**Speaker(s):**", 1, beforeOrPlaceholder(before))
	if intermediate != "" {
		setBulletsUnder(lines, "**Intermediate Hymn or Special Musical Number", 1, []string{intermediate})
	} else {
		setBulletsUnder(lines, "**Intermediate Hymn or Special Musical Number", 1, []string{"_____________________________________________________"})
	}
	setBulletsUnder(lines, "**Speaker(s):**", 2, beforeOrPlaceholder(after))
}

func speakerLine(name, topic string) string {
	name = cleanInline(name)
	topic = cleanInline(topic)
	if name == "" && topic == "" {
		return ""
	}
	if topic == "" {
		return name
	}
	if name == "" {
		return topic
	}
	return name + " ( " + topic + " )"
}

func beforeOrPlaceholder(items []string) []string {
	if len(items) == 0 {
		return []string{"_____________________________ ( ____________________ )"}
	}
	return items
}

func callingRows(cs []Calling, released bool) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		name, calling := cleanInline(c.Name), cleanInline(c.Calling)
		if name == "" && calling == "" {
			continue
		}
		if released && calling != "" {
			calling = "From " + calling
		}
		out = append(out, "| "+cell(name)+" | "+cell(calling)+" |")
	}
	return out
}

func twoColumnRows(items []string) []string {
	out := make([]string, 0, (len(items)+1)/2)
	for i := 0; i < len(items); i += 2 {
		right := ""
		if i+1 < len(items) {
			right = items[i+1]
		}
		out = append(out, "| "+cell(items[i])+" | "+cell(right)+" |")
	}
	return out
}

func cell(s string) string {
	return strings.ReplaceAll(s, "|", `\|`)
}

func setField(lines *[]string, pattern *regexp.Regexp, value string) {
	for i, line := range *lines {
		m := pattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		(*lines)[i] = m[1] + value + m[3]
		return
	}
}

func setHymn(lines *[]string, pattern *regexp.Regexp, h Hymn) {
	title, number := cleanInline(h.Title), cleanInline(h.Number)
	if title == "" && number == "" {
		return
	}
	for i, line := range *lines {
		m := pattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if title == "" {
			title = keepValue(m[2])
		}
		if number == "" {
			number = keepValue(m[4])
		}
		(*lines)[i] = m[1] + title + m[3] + number + m[5]
		return
	}
}

func keepValue(existing string) string {
	existing = strings.TrimRight(existing, " \t")
	if placeholderRe.MatchString(existing) {
		return ""
	}
	return existing
}

func findLine(lines []string, prefix string, occurrence int) int {
	seen := 0
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), prefix) {
			seen++
			if seen == occurrence {
				return i
			}
		}
	}
	return -1
}

func isPlainBullet(s string) bool {
	return (strings.HasPrefix(s, "* ") || strings.HasPrefix(s, "- ")) && !strings.Contains(s, "**")
}

func leadingWhitespace(s string) string {
	return s[:len(s)-len(strings.TrimLeft(s, " \t"))]
}

func replaceBulletsUnder(lines *[]string, headingPrefix string, occurrence int, items []string) {
	if len(items) == 0 {
		return
	}
	setBulletsUnder(lines, headingPrefix, occurrence, items)
}

func setBulletsUnder(lines *[]string, headingPrefix string, occurrence int, items []string) {
	start := findLine(*lines, headingPrefix, occurrence)
	if start < 0 {
		return
	}

	indent := ""
	indentFound := false
	end := start + 1
	for end < len(*lines) {
		t := strings.TrimSpace((*lines)[end])
		if isPlainBullet(t) {
			if !indentFound {
				indent = leadingWhitespace((*lines)[end])
				indentFound = true
			}
			end++
			continue
		}
		if t == "" && end > start+1 && isPlainBullet(strings.TrimSpace((*lines)[end-1])) {
			next := end + 1
			if next < len(*lines) && isPlainBullet(strings.TrimSpace((*lines)[next])) {
				end++
				continue
			}
		}
		break
	}
	replacement := make([]string, 0, len(items))
	for _, item := range items {
		if item = cleanInline(item); item != "" {
			replacement = append(replacement, indent+"* "+item)
		}
	}
	replaceRange(lines, start+1, end, replacement)
}

func replaceTableRows(lines *[]string, heading string, rows []string) {
	if len(rows) == 0 {
		return
	}
	idx := findLine(*lines, heading, 1)
	if idx < 0 {
		return
	}

	start := -1
	for i := idx + 1; i < len(*lines); i++ {
		t := strings.TrimSpace((*lines)[i])
		if strings.HasPrefix(t, "|") {
			start = i
			break
		}
		if strings.HasPrefix(t, "### ") || t == "---" {
			break
		}
	}
	if start < 0 || start+2 >= len(*lines) {
		return
	}

	dataStart := start + 2 // skip the header row and the separator row
	dataEnd := dataStart
	for dataEnd < len(*lines) && strings.HasPrefix(strings.TrimSpace((*lines)[dataEnd]), "|") {
		dataEnd++
	}
	replaceRange(lines, dataStart, dataEnd, rows)
}

func applyMeetingType(lines *[]string, meetingType string) {
	mt := strings.ToLower(strings.TrimSpace(meetingType))
	mt = strings.NewReplacer(" ", "_", "-", "_").Replace(mt)

	var ranges [][2]int
	switch mt {
	case "regular":
		a := findLine(*lines, "### Option A:", 1)
		b := findLine(*lines, "### Option B:", 1)
		if a >= 0 && b > a {
			ranges = append(ranges, [2]int{a, b})
		}
	case "fast_testimony", "fast_and_testimony", "fast", "testimony":
		b := findLine(*lines, "### Option B:", 1)
		conclusion := findLine(*lines, "## Conclusion", 1)
		if b >= 0 {
			sep := -1
			for i := b + 1; i < len(*lines) && (conclusion < 0 || i < conclusion); i++ {
				if strings.TrimSpace((*lines)[i]) == "---" {
					sep = i
					break
				}
			}
			if sep > b {
				ranges = append(ranges, [2]int{b, sep})
			}
		}
	default:
		return
	}

	if i := findLine(*lines, "*(Use either", 1); i >= 0 {
		ranges = append(ranges, [2]int{i, i + 1})
	}
	// Delete from the bottom up so earlier indexes stay valid.
	sort.Slice(ranges, func(i, j int) bool { return ranges[i][0] > ranges[j][0] })
	for _, r := range ranges {
		replaceRange(lines, r[0], r[1], nil)
	}
}

func applyNotes(lines *[]string, notes string) {
	notes = strings.TrimSpace(notes)
	if notes == "" {
		return
	}
	notes = strings.ReplaceAll(notes, "\r\n", "\n")

	if idx := findLine(*lines, "**Notes:**", 1); idx >= 0 {
		end := idx + 1
		for end < len(*lines) {
			t := strings.TrimSpace((*lines)[end])
			if t == "" || t == "---" {
				break
			}
			end++
		}
		replaceRange(lines, idx+1, end, strings.Split(notes, "\n"))
		return
	}

	for i, line := range *lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "*Give this form") {
			replaceRange(lines, i, i, []string{"", "**Notes:**", notes, ""})
			return
		}
	}
	*lines = append(*lines, "", "**Notes:**", notes)
}

func replaceRange(lines *[]string, start, end int, replacement []string) {
	if start < 0 || end < start || end > len(*lines) {
		return
	}
	out := make([]string, 0, len(*lines)-(end-start)+len(replacement))
	out = append(out, (*lines)[:start]...)
	out = append(out, replacement...)
	out = append(out, (*lines)[end:]...)
	*lines = out
}
