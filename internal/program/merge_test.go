package program

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMergeSequenceAppendsPurelyAdditiveUpdate(t *testing.T) {
	existing := Program{
		Sequence: []ProgramItem{{Kind: "speaker", Name: "Ann Lee"}},
	}
	update := Program{
		Sequence: []ProgramItem{{Kind: "speaker", Name: "President Pehrson"}},
	}
	got := Merge(existing, update)
	if len(got.Sequence) != 2 {
		t.Fatalf("len(sequence) = %d, want 2: %+v", len(got.Sequence), got.Sequence)
	}
	if got.Sequence[0].Name != "Ann Lee" || got.Sequence[1].Name != "President Pehrson" {
		t.Fatalf("sequence = %+v", got.Sequence)
	}
}

func TestMergePreservesExistingFields(t *testing.T) {
	existing := Program{
		Presiding: "Bishop First",
		Organist:  "Sister Jones",
		Sequence:  []ProgramItem{{Kind: "speaker", Name: "Ann Lee"}},
	}
	update := Program{
		Presiding: "Bishop Second",
		Sequence:  []ProgramItem{{Kind: "speaker", Name: "Ann Lee"}, {Kind: "speaker", Name: "Sam Lee"}},
	}
	got := Merge(existing, update)
	if got.Presiding != "Bishop Second" {
		t.Errorf("presiding = %q", got.Presiding)
	}
	if got.Organist != "Sister Jones" {
		t.Errorf("organist lost: %q", got.Organist)
	}
	if len(got.Sequence) != 2 || got.Sequence[1].Name != "Sam Lee" {
		t.Errorf("sequence = %+v", got.Sequence)
	}
}

func TestStoreSaveMergesAndWritesJSON(t *testing.T) {
	dir := t.TempDir()
	template := filepath.Join(dir, "template.docx")
	b, err := os.ReadFile("../../Sacrament_Meeting_Agenda_hybrid.docx")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(template, b, 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(filepath.Join(dir, "data"), template)
	if err != nil {
		t.Fatal(err)
	}
	store.ConvertPDF = func(docxPath, pdfPath string) error {
		if _, err := os.Stat(docxPath); err != nil {
			return err
		}
		return os.WriteFile(pdfPath, []byte("%PDF-1.7\n"), 0o644)
	}

	path, created, merged, err := store.Save("2026-12-27", Program{Sequence: []ProgramItem{{Kind: "speaker", Name: "Ann Lee"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Error("expected created")
	}
	if path != filepath.Join(store.Dir, "2026-12-27.docx") {
		t.Errorf("path = %q", path)
	}
	if len(merged.Sequence) != 1 {
		t.Fatalf("merged sequence = %+v", merged.Sequence)
	}

	_, created2, merged2, err := store.Save("2026-12-27", Program{Sequence: []ProgramItem{{Kind: "speaker", Name: "President Pehrson"}}})
	if err != nil {
		t.Fatal(err)
	}
	if created2 {
		t.Error("expected update")
	}
	if len(merged2.Sequence) != 2 {
		t.Fatalf("merged sequence = %+v", merged2.Sequence)
	}
	if merged2.Sequence[0].Name != "Ann Lee" || merged2.Sequence[1].Name != "President Pehrson" {
		t.Fatalf("sequence not merged: %+v", merged2.Sequence)
	}

	if _, err := os.Stat(store.JSONPath("2026-12-27")); err != nil {
		t.Fatalf("json not saved: %v", err)
	}
	if _, err := os.Stat(store.Path("2026-12-27")); err != nil {
		t.Fatalf("docx not saved: %v", err)
	}
	if _, err := os.Stat(store.PDFPath("2026-12-27")); err != nil {
		t.Fatalf("pdf not saved: %v", err)
	}
	if docx, ok, err := store.ReadDocx("2026-12-27"); err != nil || !ok || len(docx) == 0 {
		t.Fatalf("read docx exists=%v err=%v len=%d", ok, err, len(docx))
	}
	if pdf, ok, err := store.ReadPDF("2026-12-27"); err != nil || !ok || len(pdf) == 0 {
		t.Fatalf("read pdf exists=%v err=%v len=%d", ok, err, len(pdf))
	}
}

func TestMergeSequenceInsertsAdditiveSpeakersAfterIntermediate(t *testing.T) {
	existing := Program{
		Sequence: []ProgramItem{
			{Kind: "speaker", Name: "Ann Lee"},
			{Kind: "intermediate_item", Title: "I Am a Child of God"},
		},
	}
	update := Program{
		Sequence: []ProgramItem{{Kind: "speaker", Name: "President Pehrson"}},
	}
	got := Merge(existing, update)
	if len(got.Sequence) != 3 {
		t.Fatalf("len(sequence) = %d: %+v", len(got.Sequence), got.Sequence)
	}
	if got.Sequence[0].Name != "Ann Lee" || got.Sequence[1].Title != "I Am a Child of God" || got.Sequence[2].Name != "President Pehrson" {
		t.Fatalf("sequence = %+v", got.Sequence)
	}
}

func TestMergeSequencePreservesIntermediateWhenUpdateDropsIt(t *testing.T) {
	existing := Program{
		Sequence: []ProgramItem{
			{Kind: "speaker", Name: "Ann Lee"},
			{Kind: "intermediate_item", Title: "Choir Number"},
			{Kind: "speaker", Name: "Bob"},
		},
	}
	// Model returned a reordered/partial sequence missing the intermediate.
	update := Program{
		Sequence: []ProgramItem{{Kind: "speaker", Name: "Ann Lee"}, {Kind: "speaker", Name: "Bob"}, {Kind: "speaker", Name: "Carol"}},
	}
	got := Merge(existing, update)
	found := false
	for _, item := range got.Sequence {
		if item.Kind == "intermediate_item" && item.Title == "Choir Number" {
			found = true
		}
	}
	if !found {
		t.Fatalf("intermediate item lost: %+v", got.Sequence)
	}
}

func TestMergeSequenceKeepsUnknownIntermediateHymnBetweenSpeakers(t *testing.T) {
	existing := Program{
		Sequence: []ProgramItem{
			{Kind: "speaker", Name: "Kyle Hansen"},
			{Kind: "speaker", Name: "President Pehrson"},
		},
	}
	// Notes said "intermediate hymn between the speakers" but gave no title/number.
	update := Program{
		Sequence: []ProgramItem{
			{Kind: "speaker", Name: "Kyle Hansen"},
			{Kind: "intermediate_item"},
			{Kind: "speaker", Name: "President Pehrson"},
		},
	}
	got := Merge(existing, update)
	if len(got.Sequence) != 3 {
		t.Fatalf("len(sequence) = %d: %+v", len(got.Sequence), got.Sequence)
	}
	if got.Sequence[0].Name != "Kyle Hansen" || !isIntermediateKind(got.Sequence[1].Kind) || got.Sequence[2].Name != "President Pehrson" {
		t.Fatalf("sequence = %+v", got.Sequence)
	}
}

func TestMergeSequenceInsertsStandaloneIntermediateBetweenSpeakers(t *testing.T) {
	existing := Program{
		Sequence: []ProgramItem{
			{Kind: "speaker", Name: "Kyle Hansen"},
			{Kind: "speaker", Name: "President Pehrson"},
		},
	}
	// Model returned just the new, unnamed intermediate item as a patch.
	update := Program{
		Sequence: []ProgramItem{{Kind: "intermediate_item"}},
	}
	got := Merge(existing, update)
	if len(got.Sequence) != 3 {
		t.Fatalf("len(sequence) = %d: %+v", len(got.Sequence), got.Sequence)
	}
	if got.Sequence[0].Name != "Kyle Hansen" || !isIntermediateKind(got.Sequence[1].Kind) || got.Sequence[2].Name != "President Pehrson" {
		t.Fatalf("sequence = %+v", got.Sequence)
	}
}
