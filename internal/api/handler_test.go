package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sacrament-program/internal/agent"
	"sacrament-program/internal/program"
)

type fakeExtractor struct {
	calls int
}

func (f *fakeExtractor) Extract(_ context.Context, date, _ string, _ map[string]string, existing program.Program) (program.Program, error) {
	f.calls++
	if f.calls == 1 {
		if !existing.IsZero() {
			// first call should see empty existing
		}
		return program.Program{Date: date, Presiding: "Bishop First", Organist: "Organist First"}, nil
	}
	// second call should see existing state
	_ = existing
	return program.Program{Date: date, Presiding: "Bishop Second"}, nil
}

func newTestHandler(t *testing.T) (*Handler, string) {
	t.Helper()
	dir := t.TempDir()
	template := filepath.Join(dir, "template.md")
	b, err := os.ReadFile("../../sacrament_meeting_agenda_template.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(template, b, 0o644); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(dir, "data")
	store, err := program.NewStore(dataDir, template)
	if err != nil {
		t.Fatal(err)
	}
	return &Handler{Extractor: &fakeExtractor{}, Store: store}, dataDir
}

func doRequest(t *testing.T, mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestCreateThenUpdateThenRead(t *testing.T) {
	h, dataDir := newTestHandler(t)
	mux := http.NewServeMux()
	Register(mux, h)

	rec := doRequest(t, mux, http.MethodPost, "/api/programs", `{"date":"2026-12-27","text":"Bishop First presides"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("first POST = %d: %s", rec.Code, rec.Body.String())
	}
	var first createResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if !first.Created || first.File != filepath.Join(dataDir, "2026-12-27.md") {
		t.Errorf("unexpected response: %+v", first)
	}
	if first.JSONFile != filepath.Join(dataDir, "2026-12-27.json") {
		t.Errorf("json file = %q", first.JSONFile)
	}
	if _, err := os.Stat(first.JSONFile); err != nil {
		t.Errorf("json file not written: %v", err)
	}

	rec = doRequest(t, mux, http.MethodPost, "/api/programs", `{"date":"2026-12-27","parts":{"speakers":"Ann Lee speaks"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("second POST = %d: %s", rec.Code, rec.Body.String())
	}
	var second createResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &second); err != nil {
		t.Fatal(err)
	}
	if second.Created {
		t.Error("second request should update, not create")
	}
	if second.Program.Organist != "Organist First" {
		t.Errorf("merged program lost organist: %+v", second.Program)
	}

	rec = doRequest(t, mux, http.MethodGet, "/api/programs/2026-12-27", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d: %s", rec.Code, rec.Body.String())
	}
	var got getResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Markdown, "Bishop Second") {
		t.Error("new value was not saved")
	}
	if !strings.Contains(got.Markdown, "Organist First") {
		t.Error("previous value was lost")
	}

	rec = doRequest(t, mux, http.MethodGet, "/api/programs/2026-12-27/data", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET data = %d: %s", rec.Code, rec.Body.String())
	}
	var gotData getProgramResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &gotData); err != nil {
		t.Fatal(err)
	}
	if gotData.Date != "2026-12-27" {
		t.Errorf("date = %q", gotData.Date)
	}
	if gotData.JSONFile != filepath.Join(dataDir, "2026-12-27.json") {
		t.Errorf("json_file = %q", gotData.JSONFile)
	}
	if gotData.Program.Presiding != "Bishop Second" {
		t.Errorf("presiding = %q", gotData.Program.Presiding)
	}
	if gotData.Program.Organist != "Organist First" {
		t.Errorf("organist = %q", gotData.Program.Organist)
	}
}

func TestBadRequests(t *testing.T) {
	h, _ := newTestHandler(t)
	mux := http.NewServeMux()
	Register(mux, h)

	tests := []struct {
		name, method, path, body string
		want                     int
	}{
		{"invalid date", http.MethodPost, "/api/programs", `{"date":"nope","text":"hi"}`, http.StatusBadRequest},
		{"empty text", http.MethodPost, "/api/programs", `{"date":"2026-01-01"}`, http.StatusBadRequest},
		{"bad json", http.MethodPost, "/api/programs", `{`, http.StatusBadRequest},
		{"missing file", http.MethodGet, "/api/programs/2026-01-01", "", http.StatusNotFound},
		{"missing data file", http.MethodGet, "/api/programs/2026-01-01/data", "", http.StatusNotFound},
		{"invalid path date", http.MethodGet, "/api/programs/2026-1-1", "", http.StatusBadRequest},
		{"invalid data path date", http.MethodGet, "/api/programs/2026-1-1/data", "", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(t, mux, tt.method, tt.path, tt.body)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body.String())
			}
		})
	}
}

func TestUnnamedIntermediateHymnIsSavedBetweenSpeakers(t *testing.T) {
	h, dataDir := newTestHandler(t)
	// Mimic the model returning the complete sequence with an unnamed
	// intermediate item between the two existing speakers.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"choices":[{"message":{"tool_calls":[{"function":{"name":"record_sacrament_program","arguments":"{\"sequence\":[{\"kind\":\"speaker\",\"name\":\"Kyle Hansen\"},{\"kind\":\"intermediate_item\"},{\"kind\":\"speaker\",\"name\":\"President Pehrson\"}]}"}}]}}]}`)
	}))
	defer srv.Close()
	h.Extractor = agent.New("test-key", srv.URL, "test-model", "", "", "5s")

	seed := `{"date":"2026-12-27","opening_hymn":{},"sacrament_hymn":{},"sequence":[{"kind":"speaker","name":"Kyle Hansen"},{"kind":"speaker","name":"President Pehrson"}],"closing_hymn":{}}`
	if err := os.WriteFile(filepath.Join(dataDir, "2026-12-27.json"), []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	Register(mux, h)
	rec := doRequest(t, mux, http.MethodPost, "/api/programs", `{"date":"2026-12-27","text":"There will be an intermediate hymn between the speakers"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST = %d: %s", rec.Code, rec.Body.String())
	}

	rec = doRequest(t, mux, http.MethodGet, "/api/programs/2026-12-27/data", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET data = %d: %s", rec.Code, rec.Body.String())
	}
	var got getProgramResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	seq := got.Program.Sequence
	if len(seq) != 3 {
		t.Fatalf("len(sequence) = %d: %+v", len(seq), seq)
	}
	if seq[0].Name != "Kyle Hansen" || seq[1].Kind != "intermediate_item" || seq[2].Name != "President Pehrson" {
		t.Fatalf("sequence = %+v", seq)
	}

	rec = doRequest(t, mux, http.MethodGet, "/api/programs/2026-12-27", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET markdown = %d: %s", rec.Code, rec.Body.String())
	}
	var doc getResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc.Markdown, "* Kyle Hansen\n") || !strings.Contains(doc.Markdown, "* President Pehrson") {
		t.Errorf("speakers missing from markdown: %s", doc.Markdown)
	}
	if i, j := strings.Index(doc.Markdown, "Kyle Hansen"), strings.Index(doc.Markdown, "**Intermediate Hymn or Special Musical Number"); i < 0 || j < 0 || i >= j {
		t.Errorf("intermediate slot not between speakers in markdown")
	}
}
