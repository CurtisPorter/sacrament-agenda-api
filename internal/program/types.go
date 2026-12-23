// Package program models and renders sacrament meeting programs.
package program

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Hymn is a hymn title/name plus its hymnbook number, when known.
type Hymn struct {
	Title  string `json:"title,omitempty" doc:"Hymn or musical number name"`
	Number string `json:"number,omitempty" doc:"Hymn number, if stated"`
}

// UnmarshalJSON accepts either the structured hymn object or a plain string.
// Some models return "" for an unknown hymn; treat that as empty.
func (h *Hymn) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" || s == `""` {
		*h = Hymn{}
		return nil
	}
	if len(s) > 0 && s[0] == '"' {
		var title string
		if err := json.Unmarshal(data, &title); err != nil {
			return err
		}
		title = strings.TrimSpace(title)
		if placeholderRe.MatchString(title) {
			title = ""
		}
		h.Title = title
		h.Number = ""
		return nil
	}
	type alias Hymn
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*h = Hymn(a)
	return nil
}

// ProgramItem is one element in the ordered program after the sacrament and
// before the closing hymn, such as a speaker or an intermediate musical item.
type ProgramItem struct {
	Kind   string `json:"kind" doc:"speaker or intermediate_item"`
	Name   string `json:"name,omitempty" doc:"Speaker name (for kind=speaker)"`
	Topic  string `json:"topic,omitempty" doc:"Speaker topic or subject, if stated"`
	Title  string `json:"title,omitempty" doc:"Musical/intermediate item title (for kind=intermediate_item)"`
	Number string `json:"number,omitempty" doc:"Hymn number, if stated"`
}

// Calling is a name paired with a calling (for sustainings or releases).
type Calling struct {
	Name    string `json:"name,omitempty" doc:"Person's full name"`
	Calling string `json:"calling,omitempty" doc:"Calling or position"`
}

// Program is the structured information extracted from free-form text.
// Values left empty mean "not provided" and leave the markdown untouched.
type Program struct {
	Date                string        `json:"date,omitempty" doc:"Meeting date in YYYY-MM-DD form"`
	Presiding           string        `json:"presiding,omitempty" doc:"Who presides over the meeting"`
	Conducting          string        `json:"conducting,omitempty" doc:"Who conducts the meeting"`
	Organist            string        `json:"organist,omitempty" doc:"Who accompanies on the organ"`
	MusicLeader         string        `json:"music_leader,omitempty" doc:"Music leader, if stated"`
	VisitingAuthorities []string      `json:"visiting_authorities,omitempty" doc:"Visiting authorities"`
	Announcements       []string      `json:"announcements,omitempty" doc:"Announcements"`
	OpeningHymn         Hymn          `json:"opening_hymn,omitempty" doc:"Opening hymn"`
	Invocation          string        `json:"invocation,omitempty" doc:"Person offering the opening prayer"`
	Sustainings         []Calling     `json:"sustainings,omitempty" doc:"People to be sustained and their callings"`
	Releases            []Calling     `json:"releases,omitempty" doc:"People released and their callings"`
	MembershipRecords   []string      `json:"membership_records,omitempty" doc:"Membership records received"`
	Ordinances          []string      `json:"ordinances,omitempty" doc:"Ordinances and recognitions"`
	StakeBusiness       string        `json:"stake_business,omitempty" doc:"Stake business details"`
	SacramentHymn       Hymn          `json:"sacrament_hymn,omitempty" doc:"Sacrament hymn"`
	Sequence            []ProgramItem `json:"sequence,omitempty" doc:"Ordered program after the sacrament hymn and before the closing hymn: speakers and musical items in the exact order stated"`
	ClosingHymn         Hymn          `json:"closing_hymn,omitempty" doc:"Closing hymn"`
	Benediction         string        `json:"benediction,omitempty" doc:"Person offering the closing prayer"`
	MeetingType         string        `json:"meeting_type,omitempty" doc:"regular or fast_testimony"`
	Notes               string        `json:"notes,omitempty" doc:"Other program details"`
}

// ValidateDate accepts only canonical YYYY-MM-DD calendar dates.
func ValidateDate(s string) error {
	if s == "" {
		return fmt.Errorf("date is required")
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Format("2006-01-02") != s {
		return fmt.Errorf("date must be a valid YYYY-MM-DD value")
	}
	return nil
}

// DateFileName returns the .docx filename used for a date.
func DateFileName(date string) string { return date + ".docx" }

// PDFFileName returns the .pdf filename used for a date.
func PDFFileName(date string) string { return date + ".pdf" }

// IsZero reports whether p carries no meaningful program content.
func (p Program) IsZero() bool {
	return p.Presiding == "" && p.Conducting == "" && p.Organist == "" && p.MusicLeader == "" &&
		len(p.VisitingAuthorities) == 0 && len(p.Announcements) == 0 &&
		p.OpeningHymn.IsZero() && p.Invocation == "" &&
		len(p.Sustainings) == 0 && len(p.Releases) == 0 && len(p.MembershipRecords) == 0 && len(p.Ordinances) == 0 &&
		p.StakeBusiness == "" && p.SacramentHymn.IsZero() &&
		len(p.Sequence) == 0 && p.ClosingHymn.IsZero() && p.Benediction == "" && p.MeetingType == "" && p.Notes == ""
}

// IsZero reports whether the hymn has no title or number.
func (h Hymn) IsZero() bool {
	return strings.TrimSpace(h.Title) == "" && strings.TrimSpace(h.Number) == ""
}

// Merge combines an existing program with an update extracted from new notes.
// Non-empty scalar fields in update override existing values. Lists are
// replaced only when the update provides items; this lets callers patch a single
// field without erasing unrelated content. Sequence is special-cased to append
// new items when the update looks additive (e.g. "add a speaker") rather than a
// full replacement.
func Merge(existing, update Program) Program {
	out := existing
	if v := cleanInline(update.Date); v != "" {
		out.Date = v
	}
	if v := cleanInline(update.Presiding); v != "" {
		out.Presiding = v
	}
	if v := cleanInline(update.Conducting); v != "" {
		out.Conducting = v
	}
	if v := cleanInline(update.Organist); v != "" {
		out.Organist = v
	}
	if v := cleanInline(update.MusicLeader); v != "" {
		out.MusicLeader = v
	}
	if v := cleanList(update.VisitingAuthorities); len(v) > 0 {
		out.VisitingAuthorities = v
	}
	if v := cleanList(update.Announcements); len(v) > 0 {
		out.Announcements = v
	}
	out.OpeningHymn = mergeHymn(existing.OpeningHymn, update.OpeningHymn)
	if v := cleanInline(update.Invocation); v != "" {
		out.Invocation = v
	}
	if v := cleanCallings(update.Sustainings); len(v) > 0 {
		out.Sustainings = v
	}
	if v := cleanCallings(update.Releases); len(v) > 0 {
		out.Releases = v
	}
	if v := cleanList(update.MembershipRecords); len(v) > 0 {
		out.MembershipRecords = v
	}
	if v := cleanList(update.Ordinances); len(v) > 0 {
		out.Ordinances = v
	}
	if v := cleanInline(update.StakeBusiness); v != "" {
		out.StakeBusiness = v
	}
	out.SacramentHymn = mergeHymn(existing.SacramentHymn, update.SacramentHymn)
	if items := cleanSequence(update.Sequence); len(items) > 0 {
		out.Sequence = mergeSequence(existing.Sequence, items)
	}
	out.ClosingHymn = mergeHymn(existing.ClosingHymn, update.ClosingHymn)
	if v := cleanInline(update.Benediction); v != "" {
		out.Benediction = v
	}
	if v := cleanInline(update.MeetingType); v != "" {
		out.MeetingType = v
	}
	if v := strings.TrimSpace(update.Notes); v != "" {
		if out.Notes == "" {
			out.Notes = v
		} else if !containsNote(out.Notes, v) {
			out.Notes = out.Notes + "\n" + v
		}
	}
	return out
}

func mergeHymn(existing, update Hymn) Hymn {
	out := existing
	if v := cleanInline(update.Title); v != "" {
		out.Title = v
	}
	if v := cleanInline(update.Number); v != "" {
		out.Number = v
	}
	return out
}

func cleanCallings(in []Calling) []Calling {
	out := make([]Calling, 0, len(in))
	for _, c := range in {
		c.Name = cleanInline(c.Name)
		c.Calling = cleanInline(c.Calling)
		if c.Name == "" && c.Calling == "" {
			continue
		}
		out = append(out, c)
	}
	return out
}

func cleanSequence(in []ProgramItem) []ProgramItem {
	out := make([]ProgramItem, 0, len(in))
	for _, item := range in {
		item.Kind = strings.ToLower(strings.TrimSpace(item.Kind))
		item.Name = cleanInline(item.Name)
		item.Topic = cleanInline(item.Topic)
		item.Title = cleanInline(item.Title)
		item.Number = cleanInline(item.Number)
		if item.Kind == "" {
			if item.Title != "" || item.Number != "" {
				item.Kind = "intermediate_item"
			} else if item.Name != "" || item.Topic != "" {
				item.Kind = "speaker"
			}
		}
		// Keep intermediate items even when title/number are unknown so the
		// sequence can represent "an intermediate hymn between speakers" and
		// renderers/merge logic can preserve its position.
		if item.Name == "" && item.Topic == "" && item.Title == "" && item.Number == "" {
			if !isIntermediateKind(item.Kind) {
				continue
			}
		}
		out = append(out, item)
	}
	return out
}

func mergeSequence(existing, update []ProgramItem) []ProgramItem {
	if len(existing) == 0 {
		return update
	}
	// If update contains all existing items in order, treat as authoritative
	// (superset / full replacement / insertion).
	if sequenceContainsInOrder(update, existing) {
		return update
	}
	// If update is purely additive (all items are new), merge them in.
	allNew := true
	for _, item := range update {
		if sequenceHasItem(existing, item) {
			allNew = false
			break
		}
	}
	if allNew {
		// If existing has an intermediate item but the update omitted it
		// (common when notes only mention a speaker after the hymn), insert new
		// speakers after the intermediate item rather than after the whole list.
		if hasIntermediate(existing) && !hasIntermediate(update) && allSpeakers(update) {
			return insertAfterIntermediate(existing, update)
		}
		// A standalone unnamed intermediate item (e.g. "an intermediate hymn
		// between the speakers") belongs between the existing speakers, not
		// after the last one.
		if !hasIntermediate(existing) && allIntermediates(update) && countSpeakers(existing) >= 2 {
			return insertBeforeLastSpeaker(existing, update)
		}
		return append(append([]ProgramItem{}, existing...), update...)
	}
	// If update dropped an existing intermediate item but kept/added speakers,
	// preserve the intermediate item at its previous position as a safeguard.
	if hasIntermediate(existing) && !hasIntermediate(update) {
		return preserveIntermediate(existing, update)
	}
	// Otherwise the model likely returned an intentional final sequence
	// (reorder, deletion, or mixed edit). Prefer it.
	return update
}

func hasIntermediate(items []ProgramItem) bool {
	for _, item := range items {
		if isIntermediateKind(item.Kind) {
			return true
		}
	}
	return false
}

func allSpeakers(items []ProgramItem) bool {
	if len(items) == 0 {
		return false
	}
	for _, item := range items {
		if isIntermediateKind(item.Kind) {
			return false
		}
	}
	return true
}

func allIntermediates(items []ProgramItem) bool {
	if len(items) == 0 {
		return false
	}
	for _, item := range items {
		if !isIntermediateKind(item.Kind) {
			return false
		}
	}
	return true
}

func countSpeakers(items []ProgramItem) int {
	n := 0
	for _, item := range items {
		if !isIntermediateKind(item.Kind) {
			n++
		}
	}
	return n
}

func insertBeforeLastSpeaker(existing, toAdd []ProgramItem) []ProgramItem {
	lastSpeaker := -1
	for i, item := range existing {
		if !isIntermediateKind(item.Kind) {
			lastSpeaker = i
		}
	}
	out := make([]ProgramItem, 0, len(existing)+len(toAdd))
	for i, item := range existing {
		if i == lastSpeaker {
			out = append(out, toAdd...)
		}
		out = append(out, item)
	}
	if lastSpeaker < 0 {
		out = append(out, toAdd...)
	}
	return out
}

func isIntermediateKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "intermediate_item", "intermediate", "intermediate_hymn", "hymn", "musical_number", "musical item", "musical":
		return true
	default:
		return false
	}
}

func insertAfterIntermediate(existing, toAdd []ProgramItem) []ProgramItem {
	out := make([]ProgramItem, 0, len(existing)+len(toAdd))
	inserted := false
	for _, item := range existing {
		out = append(out, item)
		if !inserted && isIntermediateKind(item.Kind) {
			out = append(out, toAdd...)
			inserted = true
		}
	}
	if !inserted {
		out = append(out, toAdd...)
	}
	return out
}

func preserveIntermediate(existing, update []ProgramItem) []ProgramItem {
	// Keep existing intermediate item(s) in place; use update for the rest.
	var inter []ProgramItem
	for _, item := range existing {
		if isIntermediateKind(item.Kind) {
			inter = append(inter, item)
		}
	}
	if len(inter) == 0 {
		return update
	}
	// If update already contains no intermediates, insert the first existing one
	// at the end of existing's pre-intermediate prefix position best-effort:
	// place it after any leading update items that match leading existing speakers.
	out := make([]ProgramItem, 0, len(update)+len(inter))
	// find position: number of speakers before intermediate in existing
	pos := 0
	for _, item := range existing {
		if isIntermediateKind(item.Kind) {
			break
		}
		pos++
	}
	if pos > len(update) {
		pos = len(update)
	}
	out = append(out, update[:pos]...)
	out = append(out, inter[0])
	out = append(out, update[pos:]...)
	// append any extra intermediates
	for _, item := range inter[1:] {
		if !sequenceHasItem(out, item) {
			out = append(out, item)
		}
	}
	return out
}

func sequenceContainsInOrder(haystack, needles []ProgramItem) bool {
	if len(needles) == 0 {
		return true
	}
	j := 0
	for _, h := range haystack {
		if sameSequenceItem(h, needles[j]) {
			j++
			if j == len(needles) {
				return true
			}
		}
	}
	return false
}

func sequenceHasItem(items []ProgramItem, needle ProgramItem) bool {
	for _, item := range items {
		if sameSequenceItem(item, needle) {
			return true
		}
	}
	return false
}

func sameSequenceItem(a, b ProgramItem) bool {
	if strings.ToLower(strings.TrimSpace(a.Kind)) != strings.ToLower(strings.TrimSpace(b.Kind)) {
		return false
	}
	return strings.EqualFold(cleanInline(a.Name), cleanInline(b.Name)) &&
		strings.EqualFold(cleanInline(a.Topic), cleanInline(b.Topic)) &&
		strings.EqualFold(cleanInline(a.Title), cleanInline(b.Title)) &&
		strings.EqualFold(cleanInline(a.Number), cleanInline(b.Number))
}

func containsNote(existing, note string) bool {
	existingNorm := normalizeNote(existing)
	noteNorm := normalizeNote(note)
	return strings.Contains(existingNorm, noteNorm)
}

func normalizeNote(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

func cleanInline(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.TrimSpace(s)
	return s
}
