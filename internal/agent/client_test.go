package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractUsesToolCallAndSendsHeaders(t *testing.T) {
	var gotRequest map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("HTTP-Referer"); got != "https://example.com" {
			t.Errorf("HTTP-Referer = %q", got)
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &gotRequest); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"tool_calls":[{"function":{"name":"record_sacrament_program","arguments":"{\"presiding\":\"Bishop Reed\",\"sequence\":[{\"kind\":\"speaker\",\"name\":\"Ann Lee\",\"topic\":\"Faith\"},{\"kind\":\"intermediate_item\",\"title\":\"Amazing Grace\",\"number\":\"23\"}],\"opening_hymn\":{\"title\":\"Amazing Grace\",\"number\":\"23\"}}"}}]}}]}`)
	}))
	defer srv.Close()

	c := New("test-key", srv.URL, "openai/gpt-4o-mini", "https://example.com", "Test App", "5s")
	p, err := c.Extract(context.Background(), "2026-12-27", "Bishop Reed presides. Ann Lee speaks on faith. We sing Amazing Grace #23.", map[string]string{"organist": "Sister Jones"})
	if err != nil {
		t.Fatal(err)
	}

	if p.Date != "2026-12-27" || p.Presiding != "Bishop Reed" || len(p.Sequence) != 2 || p.Sequence[0].Name != "Ann Lee" || p.OpeningHymn.Number != "23" {
		t.Errorf("unexpected program: %+v", p)
	}

	if got := gotRequest["model"]; got != "openai/gpt-4o-mini" {
		t.Errorf("model = %v", got)
	}
	tools, ok := gotRequest["tools"].([]any)
	if !ok || len(tools) != 1 {
		t.Fatalf("tools = %v", gotRequest["tools"])
	}
	choice, ok := gotRequest["tool_choice"].(map[string]any)
	if !ok || choice["type"] != "function" {
		t.Errorf("tool_choice = %v", gotRequest["tool_choice"])
	}
	messages, _ := gotRequest["messages"].([]any)
	user, _ := messages[1].(map[string]any)
	content, _ := user["content"].(string)
	for _, want := range []string{"2026-12-27", "Bishop Reed presides", "organist: Sister Jones"} {
		if !strings.Contains(content, want) {
			t.Errorf("user prompt missing %q: %s", want, content)
		}
	}
}

func TestExtractFallsBackToJSONContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "{\"choices\":[{\"message\":{\"content\":\"```json\\n{\\\"conducting\\\":\\\"Sam Hall\\\"}\\n```\"}}]}")
	}))
	defer srv.Close()

	c := New("key", srv.URL, "model", "", "", "5s")
	p, err := c.Extract(context.Background(), "2026-01-01", "conducted by Sam Hall", nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Conducting != "Sam Hall" || p.Date != "2026-01-01" {
		t.Errorf("unexpected program: %+v", p)
	}
}

func TestExtractReportsUpstreamErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "invalid key")
	}))
	defer srv.Close()

	c := New("bad", srv.URL, "model", "", "", "5s")
	_, err := c.Extract(context.Background(), "2026-01-01", "text", nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	if got := err.Error(); !strings.Contains(got, "401") {
		t.Errorf("error = %q", got)
	}
}
