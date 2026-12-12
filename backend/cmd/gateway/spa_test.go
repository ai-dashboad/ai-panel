package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSPAHandlerCacheHeaders(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"index.html":         "<html>ui</html>",
		"assets/index-ab.js": "console.log(1)",
		"favicon.svg":        "<svg/>",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := spaHandler(root)
	cases := []struct {
		path, cache string
	}{
		{"/", "no-cache"},
		{"/index.html", "no-cache"},
		{"/login", "no-cache"}, // client-side route falls back to index.html
		{"/docs/anything", "no-cache"},
		{"/assets/index-ab.js", "public, max-age=31536000, immutable"},
		{"/favicon.svg", "no-cache"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", c.path, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != c.cache {
			t.Errorf("%s: Cache-Control = %q, want %q", c.path, got, c.cache)
		}
	}
}
