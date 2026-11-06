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

	"github.com/manu/blindspot/internal/cfg"
	"github.com/manu/blindspot/internal/pipeline"
)

//go:embed all:dist
var distFS embed.FS

// ServeProject starts the web server in project mode with entry point manifest and analyses.
func ServeProject(port int, manifest *cfg.ProjectManifest, analyses map[string]*pipeline.Result) error {
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		return fmt.Errorf("failed to serialize manifest: %w", err)
	}

	analysesJSON := make(map[string][]byte)
	var defaultAnalysis []byte

	// Select high-priority default (first vulnerable entry point, or first entry point)
	var defaultKey string
	if manifest != nil && len(manifest.EntryPoints) > 0 {
		defaultKey = manifest.EntryPoints[0].ID
		for _, ep := range manifest.EntryPoints {
			if ep.Blindspots != nil && ep.Blindspots.Proven > 0 {
				defaultKey = ep.ID
				break
			}
		}
	}

	for k, v := range analyses {
		bytes, err := json.Marshal(v)
		if err == nil {
			analysesJSON[k] = bytes
			if k == defaultKey {
				defaultAnalysis = bytes
			}
		}
	}

	if defaultAnalysis == nil {
		for _, bytes := range analysesJSON {
			defaultAnalysis = bytes
			break
		}
	}

	mux := http.NewServeMux()

	// API: serve project manifest
	mux.HandleFunc("GET /api/project", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Write(manifestJSON)
	})

	// API: serve analysis by entry point id or func name
	mux.HandleFunc("GET /api/analysis", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")

		targetID := r.URL.Query().Get("id")
		if targetID == "" {
			targetID = r.URL.Query().Get("func")
		}

		if targetID != "" {
			if data, ok := analysesJSON[targetID]; ok {
				w.Write(data)
				return
			}
		}

		if defaultAnalysis != nil {
			w.Write(defaultAnalysis)
			return
		}

		http.Error(w, "analysis not found", http.StatusNotFound)
	})

	// Health check
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	return mountAndListen(mux, port)
}

// Serve starts the web server with single analysis data.
func Serve(port int, analysisData json.RawMessage) error {
	mux := http.NewServeMux()

	// API: serve single analysis
	mux.HandleFunc("GET /api/analysis", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Write(analysisData)
	})

	// Empty project manifest for single-function mode
	mux.HandleFunc("GET /api/project", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Write([]byte(`{"name":"single_function","entry_points":[]}`))
	})

	// Health check
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	return mountAndListen(mux, port)
}

func mountAndListen(mux *http.ServeMux, port int) error {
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
