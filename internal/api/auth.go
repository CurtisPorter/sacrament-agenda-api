package api

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// RequireAPIKey returns middleware that requires a matching X-API-Key header
// (or a Bearer token) for all routes except the health check and API docs.
func RequireAPIKey(key string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublicPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if key == "" || !apiKeyMatches(r, key) {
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

func apiKeyMatches(r *http.Request, want string) bool {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-API-Key")), []byte(want)) == 1 {
		return true
	}
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		token := strings.TrimPrefix(auth, "Bearer ")
		if subtle.ConstantTimeCompare([]byte(token), []byte(want)) == 1 {
			return true
		}
	}
	return false
}
