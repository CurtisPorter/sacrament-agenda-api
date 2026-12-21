package program

import (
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
		Speakers: []Speaker{
			{Name: "Ann Lee", Topic: "Faith"},
			{Name: "Sam Lee", Topic: "Service"},
			{Name: "Ruth Hall"},
		},
		IntermediateItem: "Primary children's song",
		ClosingHymn:      Hymn{Title: "God Be with You Till We Meet Again", Number: "241"},
		Benediction:      "Bishop Reed",
		MeetingType:      "regular",
		Notes:            "Meet at 9:00 am for choir practice.",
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

func TestApplyClearsStaleSpeakersWhenListShrinks(t *testing.T) {
	doc := Apply(loadTemplate(t), Program{Speakers: []Speaker{
		{Name: "Speaker One"}, {Name: "Speaker Two"}, {Name: "Speaker Three"}, {Name: "Speaker Four"},
	}})
	out := Apply(doc, Program{Speakers: []Speaker{{Name: "Only Speaker"}}})

	if !strings.Contains(out, "Only Speaker") {
		t.Error("new speaker missing")
	}
	for _, stale := range []string{"Speaker One", "Speaker Two", "Speaker Three", "Speaker Four"} {
		if strings.Contains(out, stale) {
			t.Errorf("stale speaker %q was not cleared", stale)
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
