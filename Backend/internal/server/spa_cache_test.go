package server

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAssetRevalidation(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"index.html", "assets/my-logo.svg", "assets/chunk-ZLWhy_Ir.js"} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte("fixture"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	handler := spaHandler(dir)
	for path, want := range map[string]string{
		"/":                         "no-cache",
		"/index.html":               "no-cache",
		"/gallery/pictures":         "no-cache",
		"/assets/my-logo.svg":       "no-cache",
		"/assets/chunk-ZLWhy_Ir.js": "public, max-age=31536000, immutable",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 || rec.Header().Get("Cache-Control") != want {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
}
