package api

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"strings"
)

// DebugRequestLogger logs the full incoming request payload and headers with
// the API key masked. It is intended only for opt-in debug mode.
func DebugRequestLogger(apiKey string, next http.Handler) http.Handler {
	return DebugRequestLoggerKeys([]string{apiKey}, next)
}

// DebugRequestLoggerKeys logs requests with all configured API keys masked.
func DebugRequestLoggerKeys(apiKeys []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(r.Body)
			_ = r.Body.Close()
			r.Body = io.NopCloser(bytes.NewReader(body))
		}

		headers := r.Header.Clone()
		if headers.Get("Authorization") != "" {
			headers.Set("Authorization", "[REDACTED]")
		}
		if headers.Get("X-API-Key") != "" {
			headers.Set("X-API-Key", "[REDACTED]")
		}
		log.Printf("debug: request %s %s headers=%v body=%s",
			r.Method,
			redactSecrets(r.URL.RequestURI(), apiKeys),
			headers,
			redactSecrets(string(body), apiKeys),
		)
		next.ServeHTTP(w, r)
	})
}

func redactSecret(s, secret string) string {
	return redactSecrets(s, []string{secret})
}

func redactSecrets(s string, secrets []string) string {
	for _, secret := range secrets {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "[REDACTED]")
		}
	}
	return s
}
