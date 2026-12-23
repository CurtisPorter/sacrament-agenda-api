package api

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// RequireAPIKey returns middleware that requires a matching X-API-Key header
// (or a Bearer token) for all routes except the health check and API docs.
func RequireAPIKey(key string, next http.Handler) http.Handler {
	return RequireAPIKeys([]string{key}, next)
}

// RequireAPIKeys accepts any of the configured API keys. This allows a
// separate, shareable key for the UI while keeping the backend key private.
func RequireAPIKeys(keys []string, next http.Handler) http.Handler {
	valid := make([]string, 0, len(keys))
	for _, key := range keys {
		if key != "" {
			valid = append(valid, key)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublicPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if len(valid) == 0 || !apiKeyMatches(r, valid) {
			w.Header().Set("WWW-Authenticate", "ApiKey")
			writeError(w, http.StatusUnauthorized, "missing or invalid API key")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isPublicPath(path string) bool {
	if path == "/" || strings.HasPrefix(path, "/assets/") || path == "/favicon.svg" {
		return true
	}
	switch path {
	case "/api/healthz", "/docs", specURL:
		return true
	default:
		return false
	}
}

func apiKeyMatches(r *http.Request, want []string) bool {
	headerKey := r.Header.Get("X-API-Key")
	bearer := ""
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		bearer = strings.TrimPrefix(auth, "Bearer ")
	}
	matched := false
	for _, key := range want {
		if subtle.ConstantTimeCompare([]byte(headerKey), []byte(key)) == 1 {
			matched = true
		}
		if bearer != "" && subtle.ConstantTimeCompare([]byte(bearer), []byte(key)) == 1 {
			matched = true
		}
	}
	return matched
}
