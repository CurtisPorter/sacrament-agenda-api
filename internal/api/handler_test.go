package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sacrament-program/internal/agent"
	"sacrament-program/internal/drive"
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
	template := filepath.Join(dir, "template.docx")
	b, err := os.ReadFile("../../Sacrament_Meeting_Agenda_hybrid.docx")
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
	store.ConvertPDF = func(docxPath, pdfPath string) error {
		if _, err := os.Stat(docxPath); err != nil {
			return err
		}
		return os.WriteFile(pdfPath, []byte("%PDF-1.7\n"), 0o644)
	}
	return &Handler{Extractor: &fakeExtractor{}, Store: store}, dataDir
}

func doRequest(t *testing.T, mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestCreateThenUpdateThenRead(t *testing.T) {
	h, dataDir := newTestHandler(t)
	mux := http.NewServeMux()
	Register(mux, h)

	rec := doRequest(t, mux, http.MethodPost, "/api/programs", "2026-12-27\nBishop First presides")
	if rec.Code != http.StatusCreated {
		t.Fatalf("first POST = %d: %s", rec.Code, rec.Body.String())
	}
	var first createResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if !first.Created || first.File != filepath.Join(dataDir, "2026-12-27.docx") {
		t.Errorf("unexpected response: %+v", first)
	}
	if first.PDFFile != filepath.Join(dataDir, "2026-12-27.pdf") {
		t.Errorf("pdf file = %q", first.PDFFile)
	}
	if first.JSONFile != filepath.Join(dataDir, "2026-12-27.json") {
		t.Errorf("json file = %q", first.JSONFile)
	}
	for _, f := range []string{first.File, first.PDFFile, first.JSONFile} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("file %s not written: %v", f, err)
		}
	}

	rec = doRequest(t, mux, http.MethodPost, "/api/programs", "2026-12-27\nAnn Lee speaks")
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
	docXML := docxXMLFromBase64(t, got.DocxBase64)
	if !strings.Contains(docXML, "Bishop Second") {
		t.Error("new value was not saved")
	}
	if !strings.Contains(docXML, "Organist First") {
		t.Error("previous value was lost")
	}
	if got.PDFFile != filepath.Join(dataDir, "2026-12-27.pdf") || got.PDFBase64 == "" {
		t.Errorf("pdf response = %q / %d bytes", got.PDFFile, len(got.PDFBase64))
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

func TestDebugRequestLoggerLogsFullBodyWithMaskedKey(t *testing.T) {
	var logs bytes.Buffer
	oldWriter := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(oldWriter)

	const secret = "client-secret-key"
	const body = "Full payload marker: Bishop First presides and Ann Lee speaks."
	var forwarded string
	h := DebugRequestLogger(secret, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		forwarded = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/programs", strings.NewReader(body))
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("X-API-Key", secret)
	req.Header.Set("Authorization", "Bearer "+secret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if forwarded != body {
		t.Errorf("forwarded body = %q, want %q", forwarded, body)
	}
	got := logs.String()
	for _, want := range []string{"debug: request POST /api/programs", "[REDACTED]", body} {
		if !strings.Contains(got, want) {
			t.Errorf("debug log missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, secret) {
		t.Errorf("debug log leaked API key:\n%s", got)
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
		{"empty text", http.MethodPost, "/api/programs", "", http.StatusBadRequest},
		{"whitespace text", http.MethodPost, "/api/programs", "  \n\t ", http.StatusBadRequest},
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

func TestCreateUsesDateFromText(t *testing.T) {
	h, dataDir := newTestHandler(t)
	h.Now = func() time.Time {
		return time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	}
	mux := http.NewServeMux()
	Register(mux, h)

	body := `Gordon Lane-Hymns
Hymns for Sunday, Dec 13
Opening: #205 “Once in Royal David’s City”
Sacrament: #191 “Behold the Great Redeemer Die”
Intermediate: #264 “Hark, All Ye Nations”
Closing: #1207 “Still, Still, Still”`
	rec := doRequest(t, mux, http.MethodPost, "/api/programs", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST = %d: %s", rec.Code, rec.Body.String())
	}
	var got createResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Date != "2026-12-13" {
		t.Errorf("date = %q, want 2026-12-13", got.Date)
	}
	if got.File != filepath.Join(dataDir, "2026-12-13.docx") {
		t.Errorf("file = %q", got.File)
	}
}

func TestCreateDefaultsToNearestUpcomingSunday(t *testing.T) {
	h, dataDir := newTestHandler(t)
	h.Now = func() time.Time {
		return time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	}
	mux := http.NewServeMux()
	Register(mux, h)

	rec := doRequest(t, mux, http.MethodPost, "/api/programs", "Opening hymn #205")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST = %d: %s", rec.Code, rec.Body.String())
	}
	var got createResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Date != "2026-12-27" {
		t.Errorf("date = %q, want 2026-12-27", got.Date)
	}
	if got.File != filepath.Join(dataDir, "2026-12-27.docx") {
		t.Errorf("file = %q", got.File)
	}
}

type fakeDrive struct {
	calls [][2]string
	err   error
}

func (f *fakeDrive) SyncProgram(_ context.Context, date, docxPath string) ([]drive.UploadedFile, error) {
	f.calls = append(f.calls, [2]string{date, docxPath})
	if f.err != nil {
		return nil, f.err
	}
	return []drive.UploadedFile{
		{Name: date + ".docx", ID: "id-docx"},
	}, nil
}

func TestCreatePushesFilesToDriveAfterSave(t *testing.T) {
	h, dataDir := newTestHandler(t)
	fd := &fakeDrive{}
	h.Drive = fd
	mux := http.NewServeMux()
	Register(mux, h)

	rec := doRequest(t, mux, http.MethodPost, "/api/programs", "2026-12-27\nBishop First presides")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST = %d: %s", rec.Code, rec.Body.String())
	}
	var got createResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.DriveFiles) != 1 || got.DriveFiles[0].ID != "id-docx" {
		t.Errorf("drive_files = %+v", got.DriveFiles)
	}
	if len(fd.calls) != 1 {
		t.Fatalf("drive calls = %d", len(fd.calls))
	}
	want := [2]string{"2026-12-27", filepath.Join(dataDir, "2026-12-27.docx")}
	if fd.calls[0] != want {
		t.Errorf("drive call = %v, want %v", fd.calls[0], want)
	}

	rec = doRequest(t, mux, http.MethodPost, "/api/programs", "2026-12-27\nBishop Second presides")
	if rec.Code != http.StatusOK {
		t.Fatalf("update = %d: %s", rec.Code, rec.Body.String())
	}
	if len(fd.calls) != 2 {
		t.Errorf("drive should also run on update; calls = %d", len(fd.calls))
	}
}

func TestDriveFailureReturnsBadGatewayAfterSave(t *testing.T) {
	h, dataDir := newTestHandler(t)
	h.Drive = &fakeDrive{err: errors.New("drive unavailable")}
	mux := http.NewServeMux()
	Register(mux, h)

	rec := doRequest(t, mux, http.MethodPost, "/api/programs", "2026-12-27\nBishop First presides")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("POST = %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "program saved") || !strings.Contains(rec.Body.String(), "drive unavailable") {
		t.Errorf("body = %s", rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dataDir, "2026-12-27.docx")); err != nil {
		t.Errorf("local file should still be saved: %v", err)
	}
}

func docxXMLFromBase64(t *testing.T, encoded string) string {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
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
	t.Fatal("word/document.xml not found in docx response")
	return ""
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
	rec := doRequest(t, mux, http.MethodPost, "/api/programs", "2026-12-27\nThere will be an intermediate hymn between the speakers")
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
	docXML := docxXMLFromBase64(t, doc.DocxBase64)
	if !strings.Contains(docXML, "Kyle Hansen") || !strings.Contains(docXML, "President Pehrson") {
		t.Errorf("speakers missing from docx")
	}
	kyle := strings.Index(docXML, "Kyle Hansen")
	inter := strings.Index(docXML, "Intermediate Hymn or Special Musical Number")
	pres := strings.Index(docXML, "President Pehrson")
	if kyle < 0 || inter < 0 || pres < 0 || !(kyle < inter && inter < pres) {
		t.Errorf("intermediate slot not between speakers: kyle=%d inter=%d pres=%d", kyle, inter, pres)
	}
}
