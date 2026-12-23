package drive

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestUploadFilesCreatesThenUpdatesAndCachesToken(t *testing.T) {
	var mu sync.Mutex
	tokenCalls := 0
	created := map[string]string{}
	requests := []string{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, r.Method+" "+r.URL.Path)

		if r.URL.Path == "/token" {
			tokenCalls++
			if err := r.ParseForm(); err != nil {
				t.Errorf("parse token form: %v", err)
			}
			if r.Form.Get("grant_type") != "refresh_token" ||
				r.Form.Get("client_id") != "client-id" ||
				r.Form.Get("client_secret") != "client-secret" ||
				r.Form.Get("refresh_token") != "refresh-token" {
				t.Errorf("unexpected token form: %v", r.Form)
			}
			_, _ = io.WriteString(w, `{"access_token":"access-123","expires_in":3600}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer access-123" {
			t.Errorf("missing bearer token on %s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("supportsAllDrives") != "true" {
			t.Errorf("supportsAllDrives missing on %s", r.URL.String())
		}

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/drive/v3/files":
			q := r.URL.Query().Get("q")
			var files []map[string]string
			for name, id := range created {
				if strings.Contains(q, "name = '"+name+"'") {
					files = append(files, map[string]string{"id": id, "name": name})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"files": files})

		case r.Method == http.MethodPost && r.URL.Path == "/upload/drive/v3/files":
			mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mediaType != "multipart/related" {
				t.Errorf("content type = %q", r.Header.Get("Content-Type"))
				http.Error(w, "bad content type", http.StatusBadRequest)
				return
			}
			mr := multipart.NewReader(r.Body, params["boundary"])
			metaPart, err := mr.NextPart()
			if err != nil {
				t.Errorf("meta part: %v", err)
				return
			}
			var meta struct {
				Name    string   `json:"name"`
				Parents []string `json:"parents"`
			}
			if err := json.NewDecoder(metaPart).Decode(&meta); err != nil {
				t.Errorf("decode metadata: %v", err)
			}
			if len(meta.Parents) != 1 || meta.Parents[0] != "folder-1" {
				t.Errorf("parents = %v", meta.Parents)
			}
			mediaPart, err := mr.NextPart()
			if err != nil {
				t.Errorf("media part: %v", err)
				return
			}
			data, _ := io.ReadAll(mediaPart)
			if meta.Name == "2026-12-27.md" && !strings.Contains(string(data), "# Sacrament") {
				t.Errorf("markdown content = %q", data)
			}
			id := "id-" + meta.Name
			created[meta.Name] = id
			_ = json.NewEncoder(w).Encode(map[string]string{
				"id": id, "name": meta.Name, "webViewLink": "https://drive.example/" + id,
			})

		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/upload/drive/v3/files/"):
			id := strings.TrimPrefix(r.URL.Path, "/upload/drive/v3/files/")
			name := strings.TrimPrefix(id, "id-")
			data, _ := io.ReadAll(r.Body)
			if name == "2026-12-27.md" && !strings.Contains(string(data), "Updated") {
				t.Errorf("updated markdown = %q", data)
			}
			_ = json.NewEncoder(w).Encode(map[string]string{
				"id": id, "name": name, "webViewLink": "https://drive.example/" + id,
			})

		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := New("client-id", "client-secret", "refresh-token", "folder-1")
	c.APIBaseURL = srv.URL
	c.TokenURL = srv.URL + "/token"
	c.HTTP = srv.Client()

	first, err := c.UploadFiles(context.Background(), []File{
		{Name: "2026-12-27.md", ContentType: "text/markdown", Data: []byte("# Sacrament")},
		{Name: "2026-12-27.json", ContentType: "application/json", Data: []byte(`{"date":"2026-12-27"}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 2 || first[0].ID != "id-2026-12-27.md" || first[0].Link == "" {
		t.Errorf("first upload = %+v", first)
	}

	second, err := c.UploadFiles(context.Background(), []File{
		{Name: "2026-12-27.md", ContentType: "text/markdown", Data: []byte("Updated")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].ID != "id-2026-12-27.md" {
		t.Errorf("second upload = %+v", second)
	}
	if tokenCalls != 1 {
		t.Errorf("token calls = %d, want 1 (cached)", tokenCalls)
	}
	wantPatch := false
	for _, req := range requests {
		if req == "PATCH /upload/drive/v3/files/id-2026-12-27.md" {
			wantPatch = true
		}
	}
	if !wantPatch {
		t.Errorf("expected update request, got %v", requests)
	}
}

func TestSyncProgramUploadsDocxAndPDF(t *testing.T) {
	created := []string{}
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/token":
			_, _ = io.WriteString(w, `{"access_token":"access-123","expires_in":3600}`)
		case r.Method == http.MethodGet && r.URL.Path == "/drive/v3/files":
			_, _ = io.WriteString(w, `{"files":[]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/upload/drive/v3/files":
			mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mediaType != "multipart/related" {
				t.Errorf("content type = %q", r.Header.Get("Content-Type"))
				http.Error(w, "bad content type", http.StatusBadRequest)
				return
			}
			mr := multipart.NewReader(r.Body, params["boundary"])
			metaPart, err := mr.NextPart()
			if err != nil {
				t.Errorf("meta part: %v", err)
				return
			}
			var meta struct {
				Name string `json:"name"`
			}
			if err := json.NewDecoder(metaPart).Decode(&meta); err != nil {
				t.Errorf("decode metadata: %v", err)
			}
			created = append(created, meta.Name)
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "id-" + meta.Name, "name": meta.Name})
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	docxPath := filepath.Join(dir, "2026-12-27.docx")
	if err := os.WriteFile(docxPath, []byte("PK-docx"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2026-12-27.pdf"), []byte("%PDF-1.7"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2026-12-27.json"), []byte(`{"date":"2026-12-27"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	c := New("client-id", "client-secret", "refresh-token", "folder-1")
	c.APIBaseURL = srv.URL
	c.TokenURL = srv.URL + "/token"
	c.HTTP = srv.Client()

	files, err := c.SyncProgram(context.Background(), "2026-12-27", docxPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Name != "2026-12-27.docx" || files[1].Name != "2026-12-27.pdf" {
		t.Errorf("files = %+v", files)
	}
	if len(created) != 2 || created[0] != "2026-12-27.docx" || created[1] != "2026-12-27.pdf" {
		t.Errorf("uploaded = %v, want docx and pdf", created)
	}
}

func TestUploadReportsGoogleError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`)
			return
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	defer srv.Close()

	c := New("id", "secret", "refresh", "folder")
	c.APIBaseURL = srv.URL
	c.TokenURL = srv.URL + "/token"
	c.HTTP = srv.Client()

	_, err := c.UploadFiles(context.Background(), []File{{Name: "a.md", ContentType: "text/markdown", Data: []byte("x")}})
	if err == nil || !strings.Contains(err.Error(), "invalid_grant") {
		t.Fatalf("err = %v", err)
	}
}

func TestFindFileEscapesQuery(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("q")
		_, _ = io.WriteString(w, `{"files":[]}`)
	}))
	defer srv.Close()

	c := New("id", "secret", "refresh", "folder-1")
	c.APIBaseURL = srv.URL
	id, err := c.findFile(context.Background(), "token", "O'Brien.md")
	if err != nil {
		t.Fatal(err)
	}
	if id != "" {
		t.Errorf("id = %q", id)
	}
	want := fmt.Sprintf("name = 'O\\'Brien.md' and 'folder-1' in parents and trashed = false")
	if gotQuery != want {
		t.Errorf("q = %q, want %q", gotQuery, want)
	}
}
