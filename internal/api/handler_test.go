package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sacrament-program/internal/program"
)

type fakeExtractor struct {
	calls int
}

func (f *fakeExtractor) Extract(_ context.Context, date, _ string, _ map[string]string) (program.Program, error) {
	f.calls++
	if f.calls == 1 {
		return program.Program{Date: date, Presiding: "Bishop First", Organist: "Organist First"}, nil
	}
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
		{"invalid path date", http.MethodGet, "/api/programs/2026-1-1", "", http.StatusBadRequest},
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
