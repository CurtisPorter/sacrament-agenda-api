package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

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
	requestSchema := create["requestBody"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
	required, _ := requestSchema["required"].([]string)
	if len(required) != 1 || required[0] != "date" {
		t.Errorf("required request fields = %v, want [date]", required)
	}
	props := requestSchema["properties"].(map[string]any)
	if _, ok := props["text"]; !ok {
		t.Error("request schema missing text")
	}
	if _, ok := props["parts"]; !ok {
		t.Error("request schema missing parts")
	}

	responseSchema := create["responses"].(map[string]any)["201"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
	extracted := responseSchema["properties"].(map[string]any)["extracted"].(map[string]any)
	if _, ok := extracted["properties"].(map[string]any)["speakers"]; !ok {
		t.Error("extracted schema missing speakers")
	}
}

func TestDocsEndpoints(t *testing.T) {
	h, _ := newTestHandler(t)
	mux := http.NewServeMux()
	Register(mux, h)

	rec := doRequest(t, mux, http.MethodGet, "/docs", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("/docs = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "SwaggerUIBundle") || !strings.Contains(rec.Body.String(), "/docs/openapi.json") {
		t.Error("/docs did not return Swagger UI wired to the spec")
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}

	rec = doRequest(t, mux, http.MethodGet, "/docs?format=json", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Errorf("/docs?format=json = %d, content type %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	rec = doRequest(t, mux, http.MethodGet, "/docs/openapi.json", "")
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
