package web

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

// Serve starts the web server with the analysis data.
func Serve(port int, analysisData json.RawMessage) error {
	mux := http.NewServeMux()

	// API: serve the analysis result
	mux.HandleFunc("GET /api/analysis", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Write(analysisData)
	})

	// Health check
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	// Mount embedded SPA
	subFS, err := fs.Sub(distFS, "dist")
	if err != nil {
		return fmt.Errorf("failed to mount embedded UI: %w", err)
	}

	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		urlPath := path.Clean(r.URL.Path)
		filePath := strings.TrimPrefix(urlPath, "/")
		if filePath == "" {
			filePath = "index.html"
		}

		f, err := subFS.Open(filePath)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				if strings.HasPrefix(urlPath, "/assets/") {
					http.NotFound(w, r)
					return
				}
				// SPA fallback
				w.Header().Set("Cache-Control", "no-cache")
				data, err := fs.ReadFile(subFS, "index.html")
				if err != nil {
					http.Error(w, "index.html not found", http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Write(data)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer f.Close()

		if strings.HasPrefix(urlPath, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}

		http.FileServer(http.FS(subFS)).ServeHTTP(w, r)
	})

	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("\n🔍 Blindspot visualizer running at http://localhost%s\n", addr)
	fmt.Printf("   Press Ctrl+C to stop\n\n")
	return http.ListenAndServe(addr, mux)
}
