package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSourceEndpoint(t *testing.T) {
	mux := http.NewServeMux()
	registerSourceEndpoint(mux)

	// 1. Missing file parameter
	req := httptest.NewRequest("GET", "/api/source", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", rec.Code)
	}

	// 2. Non-existent file
	req = httptest.NewRequest("GET", "/api/source?file=this_file_does_not_exist_at_all.go", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found, got %d", rec.Code)
	}

	// 3. Valid file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "sample.go")
	content := "package main\n\nfunc main() {\n\tprintln(\"hello world\")\n}\n"
	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	req = httptest.NewRequest("GET", "/api/source?file="+testFile, nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp SourceResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp.Total == 0 || len(resp.Lines) == 0 {
		t.Fatalf("expected non-empty lines, got total %d", resp.Total)
	}

	if resp.Lines[0] != "package main" {
		t.Fatalf("expected 'package main', got '%s'", resp.Lines[0])
	}
}
