package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// offlineDistDir resolves the standalone offline salon build. Like the main
// static handler it is relative to the process working directory
// (operational_cycle_go in Docker/dev); OFFLINE_SALON_DIST overrides it.
func offlineDistDir() string {
	if dist := strings.TrimSpace(os.Getenv("OFFLINE_SALON_DIST")); dist != "" {
		return dist
	}
	return filepath.Join("web", "dist", "offline-salon")
}

// registerOfflineSalonRoutes wires the offline salon API and static app.
// Static assets are unauthenticated at this layer; access control for the
// public /operational/offline-salon/ path is enforced by the portal.
func (a *app) registerOfflineSalonRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/offline-salon/bootstrap", a.requireMenu("salon", a.offlineSalonBootstrap))
	mux.HandleFunc("/api/offline-salon/code-lease", a.requireMenu("salon", a.offlineSalonCodeLease))
	mux.HandleFunc("/api/offline-salon/sync", a.requireMenu("salon", a.offlineSalonSync))
	mux.HandleFunc("/api/offline-salon/coordination", a.requireMenu("salon", a.offlineSalonCoordination))
	mux.HandleFunc("/api/offline-salon/reconciliation", a.requireMenu("salon", a.salonReconciliation))
	mux.HandleFunc("/api/offline-salon/discrepancies", a.requireMenu("salon", a.salonDiscrepancies))
	mux.HandleFunc("/api/offline-salon/presence", a.requireMenu("salon", a.offlineSalonPresence))
	mux.HandleFunc("/api/offline-salon/sessions", a.requireMenu("salon", a.offlineSalonSessions))
	mux.Handle("/offline-salon/", offlineSalonStaticHandler())
}

func offlineSalonStaticHandler() http.HandlerFunc {
	dist := offlineDistDir()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		absDist, err := filepath.Abs(dist)
		if err != nil {
			offlineStaticUnavailable(w)
			return
		}
		if info, err := os.Stat(absDist); err != nil || !info.IsDir() {
			offlineStaticUnavailable(w)
			return
		}
		rel := strings.TrimPrefix(r.URL.Path, "/offline-salon/")
		if rel == "" || rel == "index.html" {
			offlineServeStaticFile(w, r, filepath.Join(absDist, "index.html"), "text/html; charset=utf-8", "no-cache")
			return
		}
		if strings.Contains(rel, "..") || strings.HasPrefix(rel, "/") || strings.ContainsAny(rel, "\\\x00") || filepath.IsAbs(rel) {
			http.NotFound(w, r)
			return
		}
		clean := filepath.ToSlash(filepath.Clean(rel))
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			http.NotFound(w, r)
			return
		}
		target := filepath.Join(absDist, filepath.FromSlash(clean))
		absTarget, err := filepath.Abs(target)
		if err != nil || !strings.HasPrefix(absTarget, absDist+string(filepath.Separator)) {
			http.NotFound(w, r)
			return
		}
		info, err := os.Stat(absTarget)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		switch {
		case clean == "sw.js":
			offlineServeStaticFile(w, r, absTarget, "application/javascript; charset=utf-8", "no-cache")
		case clean == "manifest.webmanifest":
			offlineServeStaticFile(w, r, absTarget, "application/manifest+json; charset=utf-8", "no-cache")
		case clean == "asset-manifest.json":
			offlineServeStaticFile(w, r, absTarget, "application/json; charset=utf-8", "no-cache")
		case strings.HasPrefix(clean, "static/") || strings.HasPrefix(clean, "icons/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			http.ServeFile(w, r, absTarget)
		default:
			http.NotFound(w, r)
		}
	}
}

func offlineServeStaticFile(w http.ResponseWriter, r *http.Request, absPath, contentType, cacheControl string) {
	file, err := os.Open(absPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	if cacheControl != "" {
		w.Header().Set("Cache-Control", cacheControl)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func offlineStaticUnavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(`<html dir="rtl"><body style="font-family:tahoma;background:#07101f;color:white;padding:30px"><h1>سالن تولید — ثبت طاقه</h1><p>نسخه آفلاین هنوز آماده نشده است. ابتدا offline_salon_web را build کنید.</p></body></html>`))
}
