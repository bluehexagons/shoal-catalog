package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFrontendServesEntryPageAndAssets(t *testing.T) {
	webDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(webDir, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	const entry = "<!doctype html><title>Shoal Catalog</title>"
	const script = "export const ready = true;"
	for name, body := range map[string]string{"index.html": entry, "assets/current.js": script} {
		if err := os.WriteFile(filepath.Join(webDir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := &Server{webDir: webDir}
	for _, tt := range []struct {
		path, body, cache string
		status            int
	}{
		{"/", entry, "no-cache", http.StatusOK},
		{"/?item=i", entry, "no-cache", http.StatusOK},
		{"/collection/example", entry, "no-cache", http.StatusOK},
		{"/assets/current.js", script, "", http.StatusOK},
		{"/assets/old.js", "404 page not found", "no-store", http.StatusNotFound},
	} {
		t.Run(tt.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			s.frontend(response, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if response.Code != tt.status || response.Header().Get("Cache-Control") != tt.cache || !strings.Contains(response.Body.String(), tt.body) {
				t.Fatalf("status %d, cache %q, body %q", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
			}
		})
	}
}
