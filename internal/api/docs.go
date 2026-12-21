package api

import (
	"encoding/json"
	"net/http"
	"strings"
)

const specURL = "/docs/openapi.json"

// docsUI serves Swagger UI. Clients asking for JSON (Accept: application/json
// or ?format=json) get the specification directly from the same endpoint.
// The UI assets come from a CDN; a link to the raw spec is shown if offline.
func docsUI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("format") == "json" || strings.Contains(r.Header.Get("Accept"), "application/json") {
		docsSpec(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(docsHTML))
}

// docsSpec serves the freshly generated OpenAPI document.
func docsSpec(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(Spec()); err != nil {
		http.Error(w, "could not encode specification", http.StatusInternalServerError)
	}
}

const docsHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Sacrament Program API</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
  <style>
    body { margin: 0; }
    .fallback { font-family: system-ui, sans-serif; padding: 2rem; }
  </style>
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js" crossorigin></script>
  <script>
    window.addEventListener('load', function () {
      var root = document.getElementById('swagger-ui');
      if (typeof SwaggerUIBundle !== 'function') {
        root.innerHTML = '<div class="fallback"><h1>Sacrament Program API</h1>' +
          '<p>Swagger UI could not be loaded. <a href="/docs/openapi.json">View the raw OpenAPI specification</a>.</p></div>';
        return;
      }
      SwaggerUIBundle({
        url: '/docs/openapi.json',
        dom_id: '#swagger-ui',
        deepLinking: true,
        presets: [SwaggerUIBundle.presets.apis],
        layout: 'BaseLayout'
      });
    });
  </script>
</body>
</html>
`
