package main

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// uiFiles holds everything under ui/ inside the compiled program.
// "all:" also includes files starting with . or _ (Vite may produce some).
// ui/README.txt is committed, so this pattern always matches something, even before React is built.
//
//go:embed all:ui
var uiFiles embed.FS

// uiHandler serves the built React App (ui/dist) from inside the binary.
func uiHandler() http.Handler {
	// look inside ui/dist as if it were the root of the file system
	dist, _ := fs.Sub(uiFiles, "ui/dist")
	files := http.FileServer(http.FS(dist))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// if React has not been built, say so clearly 404 status code
		if _, err := fs.Stat(dist, "index.html"); err != nil {
			http.Error(w, "UI not built yet: run `npm run build` inside the web folder, then restart.", http.StatusServiceUnavailable)
		}

		// "/" -> "index.html", "/assets/app.js" -> "assets/app.js"
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}

		if _, err := fs.Stat(dist, p); err != nil {
			if path.Ext(p) != "" {
				http.NotFound(w, r) // missing .js/.css/.png
				return
			}

			// path with no extension is a page give React its index.html
			r.URL.Path = "/"
			p = "index.html"
		}

		if strings.HasPrefix(p, "assets/") {
			// hashed filenames never change, so browsers may keep them for a year
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}
