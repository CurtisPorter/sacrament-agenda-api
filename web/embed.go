// Package web serves the embedded React UI.
package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed all:dist
var dist embed.FS

// Handler serves the built single-page UI from web/dist.
func Handler() http.Handler {
	content, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	_, indexErr := fs.Stat(content, "index.html")
	files := http.FileServer(http.FS(content))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if indexErr != nil {
			http.Error(w, "UI assets are not built. Run `make ui` or `cd web && npm install && npm run build`.", http.StatusServiceUnavailable)
			return
		}
		if r.URL.Path == "/" {
			w.Header().Set("Cache-Control", "no-store")
		}
		files.ServeHTTP(w, r)
	})
}
