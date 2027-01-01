// Package server serves the static app and the JSON API.
package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/timjen/goaltracker/internal/config"
)

// CSP matches the meta tag in index.html and adds frame-ancestors, which only works as a header.
// New replaces 'unsafe-inline' for scripts with the hash of the inline script in index.html.
// Browsers enforce meta tag and header together, so only that exact script runs (T7).
const CSP = "default-src 'none'; script-src 'unsafe-inline' 'self'; style-src 'unsafe-inline'; img-src 'self' data: blob:; font-src data:; connect-src 'self'; manifest-src 'self'; worker-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

const placeholder = "__VERSION__"

// Only these exact spots get the version, so the placeholder may appear elsewhere in the code.
var (
	indexSpot = `<meta name="goaltracker-version" content="` + placeholder + `">`
	swSpot    = `'goaltracker-` + placeholder + `'`
)

type asset struct {
	body  []byte
	ctype string
	etag  string
}

// Server holds the prepared static files and the configuration.
type Server struct {
	cfg    config.Config
	assets map[string]asset
	csp    string
}

// New reads all files from files and replaces the version placeholder in index.html and sw.js.
// For local builds ("dev") the service worker cache name also gets the start time, so a rebuilt
// container never serves a stale cache.
func New(cfg config.Config, files fs.FS, started time.Time) (*Server, error) {
	s := &Server{cfg: cfg, assets: map[string]asset{}}
	cacheVersion := cfg.Version
	if cfg.Version == "dev" {
		cacheVersion = "dev-" + strconv.FormatInt(started.Unix(), 10)
	}
	err := fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".go") {
			return err
		}
		b, err := fs.ReadFile(files, p)
		if err != nil {
			return err
		}
		switch p {
		case "index.html":
			b, err = inject(b, indexSpot, cfg.Version, p)
		case "sw.js":
			b, err = inject(b, swSpot, cacheVersion, p)
		}
		if err != nil {
			return err
		}
		ct := mime.TypeByExtension(path.Ext(p))
		switch path.Ext(p) {
		case ".webmanifest":
			ct = "application/manifest+json"
		case ".html":
			ct = "text/html; charset=utf-8"
		case ".js":
			ct = "text/javascript; charset=utf-8"
		}
		sum := sha256.Sum256(b)
		s.assets["/"+p] = asset{body: b, ctype: ct, etag: `"` + hex.EncodeToString(sum[:8]) + `"`}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading static files: %w", err)
	}
	idx, ok := s.assets["/index.html"]
	if !ok {
		return nil, fmt.Errorf("index.html missing from static files")
	}
	hash, err := scriptHash(idx.body)
	if err != nil {
		return nil, err
	}
	s.csp = strings.Replace(CSP, "script-src 'unsafe-inline'", "script-src '"+hash+"'", 1)
	return s, nil
}

// scriptHash returns the CSP source for the single inline script of index.html.
func scriptHash(b []byte) (string, error) {
	const open, end = "<script>", "</script>"
	if bytes.Count(b, []byte("<script")) != 1 || bytes.Count(b, []byte(open)) != 1 {
		return "", fmt.Errorf("index.html must contain exactly one plain <script> element")
	}
	i := bytes.Index(b, []byte(open)) + len(open)
	j := bytes.Index(b[i:], []byte(end))
	if j < 0 {
		return "", fmt.Errorf("index.html: <script> is not closed")
	}
	sum := sha256.Sum256(b[i : i+j])
	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:]), nil
}

func inject(b []byte, spot, version, name string) ([]byte, error) {
	if bytes.Count(b, []byte(spot)) != 1 {
		return nil, fmt.Errorf("%s must contain %s exactly once", name, spot)
	}
	return bytes.Replace(b, []byte(spot), []byte(strings.Replace(spot, placeholder, version, 1)), 1), nil
}

// Handler returns the HTTP handler with security headers on every response.
// register adds further routes, such as the store API.
func (s *Server) Handler(register ...func(*http.ServeMux)) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	for _, r := range register {
		r(mux)
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	mux.HandleFunc("/", s.static)
	return headers(s.csp, mux)
}

func headers(csp string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("Strict-Transport-Security", "max-age=31536000")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": s.cfg.Version})
}

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := r.URL.Path
	if p == "/" {
		p = "/index.html"
	}
	a, ok := s.assets[p]
	if !ok {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	h := w.Header()
	h.Set("Content-Type", a.ctype)
	h.Set("ETag", a.etag)
	// Revalidate every time: the files are small, and a new version must show up at once.
	h.Set("Cache-Control", "no-cache")
	if r.Header.Get("If-None-Match") == a.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Length", strconv.Itoa(len(a.body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(a.body)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
