package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestOfflineSalonStaticServesPwaShellAssets(t *testing.T) {
	dist := t.TempDir()
	for name, content := range map[string]string{
		"index.html":           "<html></html>",
		"sw.js":                "self.addEventListener('fetch',()=>{});",
		"manifest.webmanifest": `{\"name\":\"offline\"}`,
		"asset-manifest.json":  `{\"files\":[]}`,
		"icons/icon-192.png":   "png",
		"static/app.js":        "console.log('ok')",
	} {
		path := filepath.Join(dist, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("OFFLINE_SALON_DIST", dist)
	handler := offlineSalonStaticHandler()

	tests := []struct {
		path        string
		status      int
		contentType string
	}{
		{"/offline-salon/", http.StatusOK, "text/html"},
		{"/offline-salon/sw.js", http.StatusOK, "application/javascript"},
		{"/offline-salon/manifest.webmanifest", http.StatusOK, "application/manifest+json"},
		{"/offline-salon/asset-manifest.json", http.StatusOK, "application/json"},
		{"/offline-salon/icons/icon-192.png", http.StatusOK, "image/png"},
		{"/offline-salon/static/app.js", http.StatusOK, "javascript"},
		{"/offline-salon/../main.go", http.StatusNotFound, ""},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			res := httptest.NewRecorder()
			handler(res, req)
			if res.Code != tc.status {
				t.Fatalf("status = %d, want %d", res.Code, tc.status)
			}
			if tc.contentType != "" && res.Header().Get("Content-Type") == "" {
				t.Fatalf("missing content type for %s", tc.path)
			}
			if tc.contentType != "" && !contains(res.Header().Get("Content-Type"), tc.contentType) {
				t.Fatalf("content type = %q, want fragment %q", res.Header().Get("Content-Type"), tc.contentType)
			}
		})
	}
}

func contains(value, fragment string) bool {
	for i := 0; i+len(fragment) <= len(value); i++ {
		if value[i:i+len(fragment)] == fragment {
			return true
		}
	}
	return false
}
