package program

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func loadTemplate(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../sacrament_meeting_agenda_template.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func lineWith(t *testing.T, doc, prefix string) string {
	t.Helper()
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), prefix) {
			return strings.TrimSpace(line)
		}
	}
	t.Fatalf("no line starting with %q", prefix)
	return ""
}

func TestApplyFillsTemplate(t *testing.T) {
	p := Program{
		Date:              "2026-12-27",
		Presiding:         "Bishop Alan Reed",
		Conducting:        "Counselor Mary Reed",
		Organist:          "Sister Jones",
		MusicLeader:       "Brother Smith",
		Announcements:     []string{"Ward conference next week", "Young Women activity Friday"},
		OpeningHymn:       Hymn{Title: "We Sing of God's Great Glory", Number: "12"},
		Invocation:        "Brother Davis",
		Sustainings:       []Calling{{Name: "Jane Doe", Calling: "Sunday School teacher"}},
		Releases:          []Calling{{Name: "John Roe", Calling: "Priest quorum adviser"}},
		MembershipRecords: []string{"Alice Brown", "Bob Brown"},
		Ordinances:        []string{"Baby blessing: Sarah Smith"},
		StakeBusiness:     "Stake presidency visit",
		SacramentHymn:     Hymn{Title: "I Stand All Amazed", Number: "193"},
		Sequence: []ProgramItem{
			{Kind: "speaker", Name: "Ann Lee", Topic: "Faith"},
			{Kind: "speaker", Name: "Sam Lee", Topic: "Service"},
			{Kind: "intermediate_item", Title: "Primary children's song"},
			{Kind: "speaker", Name: "Ruth Hall"},
		},
		ClosingHymn: Hymn{Title: "God Be with You Till We Meet Again", Number: "241"},
		Benediction: "Bishop Reed",
		MeetingType: "regular",
		Notes:       "Meet at 9:00 am for choir practice.",
	}

	out := Apply(loadTemplate(t), p)

	checks := map[string]string{
		"**Date:**":             "**Date:** 2026-12-27",
		"* **Presiding:**":      "* **Presiding:** Bishop Alan Reed",
		"* **Conducting:**":     "* **Conducting:** Counselor Mary Reed",
		"* **Organist:**":       "* **Organist:** Sister Jones",
		"* **Music Leader:**":   "* **Music Leader:** Brother Smith",
		"* **Invocation:**":     "* **Invocation:** Brother Davis",
		"* **Stake Business:**": "* **Stake Business:** Stake presidency visit",
		"* **Benediction:**":    "* **Benediction:** Bishop Reed",
		"* **Opening Hymn:**":   "* **Opening Hymn:** We Sing of God's Great Glory **Number:** 12",
		"* **Sacrament Hymn:**": "* **Sacrament Hymn:** I Stand All Amazed **Number:** 193",
		"* **Closing Hymn:**":   "* **Closing Hymn:** God Be with You Till We Meet Again **Number:** 241",
		"**Notes:**":            "**Notes:**",
	}
	for prefix, want := range checks {
		if got := lineWith(t, out, prefix); got != want {
			t.Errorf("line %q = %q, want %q", prefix, got, want)
		}
	}

	for _, want := range []string{
		"* Ward conference next week",
		"* Young Women activity Friday",
		"| Jane Doe | Sunday School teacher |",
		"| John Roe | From Priest quorum adviser |",
		"| Alice Brown | Bob Brown |",
		"| Baby blessing: Sarah Smith |  |",
		"* Ann Lee ( Faith )",
		"* Sam Lee ( Service )",
		"* Ruth Hall",
		"* Primary children's song",
		"Meet at 9:00 am for choir practice.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q", want)
		}
	}
	if strings.Contains(out, "### Option A:") {
		t.Error("regular meeting should not contain the fast and testimony option")
	}
}

func TestApplyUpdatesExistingDocumentWithoutLosingOtherFields(t *testing.T) {
	doc := loadTemplate(t)
	doc = Apply(doc, Program{
		Presiding:   "Bishop First",
		Organist:    "Organist First",
		ClosingHymn: Hymn{Title: "Old Hymn", Number: "1"},
	})

	out := Apply(doc, Program{ClosingHymn: Hymn{Title: "New Hymn", Number: "99"}})

	if got := lineWith(t, out, "* **Presiding:**"); got != "* **Presiding:** Bishop First" {
		t.Errorf("presiding was lost: %q", got)
	}
	if got := lineWith(t, out, "* **Organist:**"); got != "* **Organist:** Organist First" {
		t.Errorf("organist was lost: %q", got)
	}
	if got := lineWith(t, out, "* **Closing Hymn:**"); got != "* **Closing Hymn:** New Hymn **Number:** 99" {
		t.Errorf("closing hymn = %q", got)
	}
}

func TestApplyFastTestimonyRemovesRegularProgram(t *testing.T) {
	out := Apply(loadTemplate(t), Program{MeetingType: "fast_testimony"})
	if strings.Contains(out, "### Option B:") {
		t.Error("fast testimony document should not contain Option B")
	}
	if !strings.Contains(out, "### Option A:") {
		t.Error("fast testimony document should contain Option A")
	}
}

func TestApplyKeepsUnknownMeetingType(t *testing.T) {
	out := Apply(loadTemplate(t), Program{MeetingType: "unknown"})
	if !strings.Contains(out, "### Option A:") || !strings.Contains(out, "### Option B:") {
		t.Error("an unrecognized meeting type should leave both options in place")
	}
}

func TestApplyUsesExplicitProgramSequence(t *testing.T) {
	out := Apply(loadTemplate(t), Program{
		Sequence: []ProgramItem{
			{Kind: "speaker", Name: "Jerry"},
			{Kind: "speaker", Name: "Fred"},
			{Kind: "intermediate_item", Title: "Amazing Grace", Number: "23"},
			{Kind: "speaker", Name: "Joe"},
		},
	})

	jerry := strings.Index(out, "Jerry")
	fred := strings.Index(out, "Fred")
	intermediate := strings.Index(out, "**Intermediate Hymn or Special Musical Number")
	joe := strings.Index(out, "Joe")
	if jerry < 0 || fred < 0 || intermediate < 0 || joe < 0 {
		t.Fatalf("missing sequence element: Jerry=%d Fred=%d intermediate=%d Joe=%d", jerry, fred, intermediate, joe)
	}
	if !(jerry < fred && fred < intermediate && intermediate < joe) {
		t.Errorf("wrong order: Jerry=%d Fred=%d intermediate=%d Joe=%d", jerry, fred, intermediate, joe)
	}
	if !strings.Contains(out, "* Amazing Grace (23)") {
		t.Error("intermediate item from sequence was not rendered")
	}
}

func TestApplyAllowsMusicalItemWithoutSpeakersBefore(t *testing.T) {
	out := Apply(loadTemplate(t), Program{
		Sequence: []ProgramItem{
			{Kind: "intermediate_item", Title: "Choir Number"},
			{Kind: "speaker", Name: "Joe"},
		},
	})

	intermediate := strings.Index(out, "Choir Number")
	joe := strings.Index(out, "Joe")
	if intermediate < 0 || joe < 0 {
		t.Fatalf("missing elements: intermediate=%d Joe=%d", intermediate, joe)
	}
	if intermediate >= joe {
		t.Errorf("musical item should appear before Joe: intermediate=%d Joe=%d", intermediate, joe)
	}
}

func TestApplyPreservesUnknownIntermediateHymnPlacement(t *testing.T) {
	out := Apply(loadTemplate(t), Program{
		Sequence: []ProgramItem{
			{Kind: "speaker", Name: "Kyle Hansen"},
			{Kind: "intermediate_item"},
			{Kind: "speaker", Name: "President Pehrson"},
		},
	})

	kyle := strings.Index(out, "Kyle Hansen")
	intermediate := strings.Index(out, "**Intermediate Hymn or Special Musical Number")
	president := strings.Index(out, "President Pehrson")
	if kyle < 0 || intermediate < 0 || president < 0 {
		t.Fatalf("missing sequence element: Kyle=%d intermediate=%d President=%d", kyle, intermediate, president)
	}
	if !(kyle < intermediate && intermediate < president) {
		t.Fatalf("wrong order: Kyle=%d intermediate=%d President=%d", kyle, intermediate, president)
	}
}

func TestApplyClearsStaleSequenceWhenListShrinks(t *testing.T) {
	doc := Apply(loadTemplate(t), Program{Sequence: []ProgramItem{
		{Kind: "speaker", Name: "Speaker One"},
		{Kind: "speaker", Name: "Speaker Two"},
		{Kind: "intermediate_item", Title: "Old Song"},
		{Kind: "speaker", Name: "Speaker Three"},
		{Kind: "speaker", Name: "Speaker Four"},
	}})
	out := Apply(doc, Program{Sequence: []ProgramItem{{Kind: "speaker", Name: "Only Speaker"}}})

	if !strings.Contains(out, "Only Speaker") {
		t.Error("new speaker missing")
	}
	for _, stale := range []string{"Speaker One", "Speaker Two", "Speaker Three", "Speaker Four", "Old Song"} {
		if strings.Contains(out, stale) {
			t.Errorf("stale sequence item %q was not cleared", stale)
		}
	}
}

func TestValidateDate(t *testing.T) {
	for _, good := range []string{"2026-01-02", "2024-02-29"} {
		if err := ValidateDate(good); err != nil {
			t.Errorf("ValidateDate(%q) = %v", good, err)
		}
	}
	for _, bad := range []string{"", "2026-1-2", "2026-02-30", "../../etc/passwd", "2026-01-02.md"} {
		if err := ValidateDate(bad); err == nil {
			t.Errorf("ValidateDate(%q) unexpectedly succeeded", bad)
		}
	}
}

func TestHymnUnmarshalAcceptsString(t *testing.T) {
	var p Program
	err := jsonUnmarshal([]byte(`{"opening_hymn":"","sacrament_hymn":"Amazing Grace","closing_hymn":{"title":"God Be with You","number":"152"}}`), &p)
	if err != nil {
		t.Fatal(err)
	}
	if p.OpeningHymn != (Hymn{}) {
		t.Errorf("opening hymn = %+v", p.OpeningHymn)
	}
	if p.SacramentHymn.Title != "Amazing Grace" || p.SacramentHymn.Number != "" {
		t.Errorf("sacrament hymn = %+v", p.SacramentHymn)
	}
	if p.ClosingHymn.Title != "God Be with You" || p.ClosingHymn.Number != "152" {
		t.Errorf("closing hymn = %+v", p.ClosingHymn)
	}
}

func jsonUnmarshal(b []byte, v any) error {
	return json.Unmarshal(b, v)
}
