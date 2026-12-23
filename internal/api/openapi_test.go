package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIKeyRequired(t *testing.T) {
	h, _ := newTestHandler(t)
	mux := http.NewServeMux()
	Register(mux, h)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	wrapped := RequireAPIKey("secret", mux)

	// Public routes should be accessible without a key.
	for _, path := range []string{"/", "/assets/index.js", "/favicon.svg", "/api/healthz", "/docs", "/docs/openapi.json"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s should be public, got %d", path, rec.Code)
		}
	}

	// API routes require a valid key.
	for _, tc := range []struct {
		name string
		key  string
	}{
		{name: "missing key", key: ""},
		{name: "wrong key", key: "wrong"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/programs/2026-12-27", nil)
			if tc.key != "" {
				req.Header.Set("X-API-Key", tc.key)
			}
			rec := httptest.NewRecorder()
			wrapped.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
			}
		})
	}

	// A valid key allows access to protected routes.
	req := httptest.NewRequest(http.MethodGet, "/api/programs/2026-12-27", nil)
	req.Header.Set("X-API-Key", "secret")
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("authorized request status = %d, want %d (not found, but authed)", rec.Code, http.StatusNotFound)
	}
}

func TestSeparateUIAPIKeyAccepted(t *testing.T) {
	h, _ := newTestHandler(t)
	mux := http.NewServeMux()
	Register(mux, h)
	wrapped := RequireAPIKeys([]string{"backend", "ui"}, mux)

	for _, tc := range []struct {
		name string
		key  string
		want int
	}{
		{name: "backend key", key: "backend", want: http.StatusNotFound},
		{name: "ui key", key: "ui", want: http.StatusNotFound},
		{name: "wrong key", key: "other", want: http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/programs/2026-12-27", nil)
			req.Header.Set("X-API-Key", tc.key)
			rec := httptest.NewRecorder()
			wrapped.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestSpecReflectsRoutesAndTypes(t *testing.T) {
	spec := Spec()

	if spec["openapi"] != "3.0.3" {
		t.Errorf("openapi = %v", spec["openapi"])
	}
	paths, ok := spec["paths"].(map[string]any)
	if !ok {
		t.Fatalf("paths = %v", spec["paths"])
	}
	for _, ep := range endpoints {
		item, ok := paths[ep.Path].(map[string]any)
		if !ok {
			t.Errorf("spec missing path %s", ep.Path)
			continue
		}
		if _, ok := item[strings.ToLower(ep.Method)]; !ok {
			t.Errorf("spec missing %s %s", ep.Method, ep.Path)
		}
	}

	create := paths["/api/programs"].(map[string]any)["post"].(map[string]any)
	content := create["requestBody"].(map[string]any)["content"].(map[string]any)
	if _, ok := content["application/json"]; ok {
		t.Error("request should not accept JSON")
	}
	requestSchema := content["text/plain"].(map[string]any)["schema"].(map[string]any)
	if requestSchema["type"] != "string" {
		t.Errorf("request schema type = %v, want string", requestSchema["type"])
	}
	if _, ok := requestSchema["properties"]; ok {
		t.Errorf("request schema should be a plain string, got properties: %v", requestSchema["properties"])
	}

	responseSchema := create["responses"].(map[string]any)["201"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
	extracted := responseSchema["properties"].(map[string]any)["extracted"].(map[string]any)
	if _, ok := extracted["properties"].(map[string]any)["sequence"]; !ok {
		t.Error("extracted schema missing sequence")
	}
}

func TestDocsEndpoints(t *testing.T) {
	h, _ := newTestHandler(t)
	mux := http.NewServeMux()
	Register(mux, h)
	wrapped := RequireAPIKey("secret", mux)

	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, req)
		return rec
	}

	rec := get("/docs")
	if rec.Code != http.StatusOK {
		t.Fatalf("/docs = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "SwaggerUIBundle") || !strings.Contains(rec.Body.String(), "/docs/openapi.json") {
		t.Error("/docs did not return Swagger UI wired to the spec")
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}

	rec = get("/docs?format=json")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Errorf("/docs?format=json = %d, content type %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	rec = get("/docs/openapi.json")
	if rec.Code != http.StatusOK {
		t.Fatalf("/docs/openapi.json = %d", rec.Code)
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["openapi"] != "3.0.3" {
		t.Errorf("openapi = %v", doc["openapi"])
	}
}
