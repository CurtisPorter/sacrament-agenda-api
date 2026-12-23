package program

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"html"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
)

func loadDocxTemplate(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../Sacrament_Meeting_Agenda_hybrid.docx")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func docxDocumentXML(t *testing.T, data []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	t.Fatal("word/document.xml not found")
	return ""
}

func renderXML(t *testing.T, p Program) string {
	t.Helper()
	out, err := RenderDocx(loadDocxTemplate(t), p)
	if err != nil {
		t.Fatal(err)
	}
	return docxDocumentXML(t, out)
}

func paragraphTexts(t *testing.T, docXML string) []string {
	t.Helper()
	paras, err := findBodyParagraphs(docXML)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(paras))
	for i, p := range paras {
		out[i] = plainText(docXML[p.start:p.end])
	}
	return out
}

func TestRenderDocxFillsTemplate(t *testing.T) {
	p := Program{
		Date:                "2026-12-27",
		Presiding:           "Bishop Alan Reed",
		Conducting:          "Counselor Mary Reed",
		Organist:            "Sister Jones",
		MusicLeader:         "Brother Smith",
		VisitingAuthorities: []string{"Elder Brown", "Sister White"},
		Announcements:       []string{"Short note"},
		OpeningHymn:         Hymn{Title: "We Sing of God's Great Glory", Number: "12"},
		Invocation:          "Brother Davis",
		Sustainings:         []Calling{{Name: "Jane Doe", Calling: "Sunday School teacher"}},
		Releases:            []Calling{{Name: "John Roe", Calling: "Priest quorum adviser"}},
		MembershipRecords:   []string{"Alice Brown", "Bob Brown"},
		Ordinances:          []string{"Baby blessing: Sarah Smith"},
		StakeBusiness:       "Stake presidency visit",
		SacramentHymn:       Hymn{Title: "I Stand All Amazed", Number: "193"},
		Sequence: []ProgramItem{
			{Kind: "speaker", Name: "Ann Lee", Topic: "Faith"},
			{Kind: "speaker", Name: "Sam Lee", Topic: "Service"},
			{Kind: "intermediate_item", Title: "Primary children's song"},
			{Kind: "speaker", Name: "Ruth Hall"},
		},
		ClosingHymn: Hymn{Title: "God Be with You Till We Meet Again", Number: "241"},
		Benediction: "Bishop Reed",
	}

	docXML := renderXML(t, p)
	if strings.Contains(docXML, "{{") || strings.Contains(docXML, "}}") {
		t.Error("rendered document.xml contains placeholder tokens")
	}
	paras := paragraphTexts(t, docXML)
	want := map[int][]string{
		parDate:                {"Date:", "2026-12-27"},
		parPresiding:           {"Presiding: Bishop Alan Reed", "Conducting: Counselor Mary Reed"},
		parOrganist:            {"Organist: Sister Jones", "Music Leader: Brother Smith"},
		parVisitingAuthorities: {"Elder Brown, Sister White"},
		parAnnouncements:       {"Short note"},
		parOpeningHymn:         {"Opening Hymn: We Sing of God's Great Glory", "Number: 12"},
		parInvocation:          {"Invocation: Brother Davis"},
		parMemberships:         {"Alice Brown", "Bob Brown"},
		parOrdinances:          {"Baby blessing: Sarah Smith"},
		parStakeBusiness:       {"Stake presidency visit"},
		parSacramentHymn:       {"Sacrament Hymn: I Stand All Amazed", "Number: 193"},
		parFirstSpeaker0:       {"Ann Lee", "Faith"},
		parFirstSpeaker1:       {"Sam Lee", "Service"},
		parIntermediate:        {"Primary children's song"},
		parSecondSpeaker0:      {"Ruth Hall"},
		parClosingHymn:         {"Closing Hymn: God Be with You Till We Meet Again", "Number: 241"},
		parBenediction:         {"Benediction: Bishop Reed"},
	}
	for idx, subs := range want {
		if idx >= len(paras) {
			t.Fatalf("paragraph %d missing", idx)
		}
		for _, sub := range subs {
			if !strings.Contains(paras[idx], sub) {
				t.Errorf("paragraph %d = %q, missing %q", idx, paras[idx], sub)
			}
		}
	}
	// Ward business text boxes live inside paragraph 13.
	for _, sub := range []string{"John Roe From Priest quorum adviser", "Jane Doe To Sunday School teacher"} {
		if !strings.Contains(paras[parWardBusiness], sub) {
			t.Errorf("ward business paragraph missing %q: %q", sub, paras[parWardBusiness])
		}
	}
	// Line 8 should be untouched when the announcement fits on line 7.
	if !strings.Contains(paras[parAnnouncementsCont], "___") {
		t.Errorf("announcement continuation should remain underscores when not needed: %q", paras[parAnnouncementsCont])
	}
}

func colorOfText(t *testing.T, docXML, text string) string {
	t.Helper()
	nodes := parseXML(docXML)
	for _, n := range nodes {
		if n.name != "w:t" {
			continue
		}
		if !strings.Contains(html.UnescapeString(docXML[n.innerStart:n.innerEnd]), text) {
			continue
		}
		if n.parent < 0 || nodes[n.parent].name != "w:r" {
			t.Fatalf("w:t %q has no run parent", text)
		}
		for _, child := range nodes {
			if child.parent == n.parent && child.name == "w:rPr" {
				rPr := docXML[child.start:child.end]
				m := regexp.MustCompile(`<w:color[^>]*w:val="([^"]+)"`).FindStringSubmatch(rPr)
				if len(m) == 2 {
					return m[1]
				}
				return ""
			}
		}
		return ""
	}
	t.Fatalf("text %q not found in document.xml", text)
	return ""
}

func TestRenderDocxColorsInsertedDataBlue(t *testing.T) {
	docXML := renderXML(t, Program{
		Date:          "2026-12-27",
		Presiding:     "Bishop Alan Reed",
		Conducting:    "Counselor Mary Reed",
		OpeningHymn:   Hymn{Title: "Amazing Grace", Number: "23"},
		Announcements: []string{"Short note"},
		Releases:      []Calling{{Name: "John Roe", Calling: "Priest quorum adviser"}},
		Sequence: []ProgramItem{
			{Kind: "speaker", Name: "Ann Lee", Topic: "Faith"},
			{Kind: "intermediate_item", Title: "Choir Number"},
			{Kind: "speaker", Name: "Joe"},
		},
	})
	for _, value := range []string{
		"2026-12-27", "Bishop Alan Reed", "Counselor Mary Reed",
		"Amazing Grace", "23", "Short note", "John Roe", "Priest quorum adviser",
		"Ann Lee", "Faith", "Choir Number", "Joe",
	} {
		if got := colorOfText(t, docXML, value); got != insertedDataColor {
			t.Errorf("inserted text %q color = %q, want %q", value, got, insertedDataColor)
		}
	}
	for _, label := range []string{"Presiding: ", "Conducting: ", "From "} {
		if got := colorOfText(t, docXML, label); got != "" && got != "000000" {
			t.Errorf("template label %q should remain black, got color %q", label, got)
		}
	}
}

func TestRenderDocxSkipsEmptyFieldsAndKeepsUnderscores(t *testing.T) {
	tmpl := loadDocxTemplate(t)
	blank, err := RenderDocx(tmpl, Program{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := docxDocumentXML(t, blank), docxDocumentXML(t, tmpl); got != want {
		t.Error("blank program should leave the template document.xml untouched")
	}

	docXML := renderXML(t, Program{Presiding: "Bishop First"})
	paras := paragraphTexts(t, docXML)
	if !strings.Contains(paras[parPresiding], "Bishop First") {
		t.Errorf("presiding not filled: %q", paras[parPresiding])
	}
	if !strings.Contains(paras[parPresiding], "Conducting: _______________________________") {
		t.Errorf("empty conducting should retain underscores: %q", paras[parPresiding])
	}
	if !strings.Contains(paras[parOrganist], "Organist: ___________________________________") {
		t.Errorf("empty organist should retain underscores: %q", paras[parOrganist])
	}
	if !strings.Contains(paras[parDate], "Date:  ________________") {
		t.Errorf("empty date should retain underscores: %q", paras[parDate])
	}
}

func TestRenderDocxAnnouncementsUseContinuationOnlyOnOverflow(t *testing.T) {
	docXML := renderXML(t, Program{
		Announcements: []string{"Ward conference next week and Young Women activity Friday"},
	})
	paras := paragraphTexts(t, docXML)
	if !strings.Contains(paras[parAnnouncements], "Ward conference") {
		t.Errorf("line 7 announcement = %q", paras[parAnnouncements])
	}
	if !strings.Contains(paras[parAnnouncementsCont], "Young Women") {
		t.Errorf("overflow should be written to line 8: %q", paras[parAnnouncementsCont])
	}
	if strings.Trim(paras[parAnnouncementsCont], "_\t ") == "" {
		t.Errorf("line 8 still all underscores after overflow: %q", paras[parAnnouncementsCont])
	}
}

func TestRenderDocxLeavesRemainingRepeatingSlotsBlank(t *testing.T) {
	docXML := renderXML(t, Program{
		Releases:          []Calling{{Name: "John Roe", Calling: "Priest quorum adviser"}},
		Sustainings:       []Calling{{Name: "Jane Doe", Calling: "Sunday School teacher"}},
		MembershipRecords: []string{"Alice Brown"},
		Ordinances:        []string{"Baby blessing: Sarah Smith"},
		Sequence: []ProgramItem{
			{Kind: "speaker", Name: "Ann Lee", Topic: "Faith"},
			{Kind: "speaker", Name: "Sam Lee", Topic: "Service"},
			{Kind: "intermediate_item", Title: "Amazing Grace", Number: "23"},
			{Kind: "speaker", Name: "Joe"},
		},
	})
	paras := paragraphTexts(t, docXML)
	ward := paras[parWardBusiness]
	if count := strings.Count(ward, "____________________ From ____________________"); count < 5 {
		t.Errorf("expected 5 blank release lines, found %d in %q", count, ward)
	}
	if count := strings.Count(ward, "___________________ To _____________________"); count < 5 {
		t.Errorf("expected 5 blank sustaining lines, found %d in %q", count, ward)
	}
	if !strings.Contains(paras[parSecondSpeaker1], "_____________________________") {
		t.Errorf("unused second speaker slot should remain underscores: %q", paras[parSecondSpeaker1])
	}
	if !strings.Contains(paras[parSecondSpeaker2], "_____________________________") {
		t.Errorf("unused second speaker slot should remain underscores: %q", paras[parSecondSpeaker2])
	}
	if !strings.Contains(paras[parIntermediate], "Amazing Grace (23)") {
		t.Errorf("intermediate item = %q", paras[parIntermediate])
	}
}

func TestValidateDate(t *testing.T) {
	for _, good := range []string{"2026-01-02", "2024-02-29"} {
		if err := ValidateDate(good); err != nil {
			t.Errorf("ValidateDate(%q) = %v", good, err)
		}
	}
	for _, bad := range []string{"", "2026-1-2", "2026-02-30", "../../etc/passwd", "2026-01-02.md", "2026-01-02.docx"} {
		if err := ValidateDate(bad); err == nil {
			t.Errorf("ValidateDate(%q) unexpectedly succeeded", bad)
		}
	}
}

func TestHymnUnmarshalAcceptsString(t *testing.T) {
	var p Program
	err := json.Unmarshal([]byte(`{"opening_hymn":"","sacrament_hymn":"Amazing Grace","closing_hymn":{"title":"God Be with You","number":"152"}}`), &p)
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
