package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/timjen/goaltracker/internal/config"
	"github.com/timjen/goaltracker/web"
)

func newTest(t *testing.T, version string) http.Handler {
	t.Helper()
	s, err := New(config.Config{Port: 8080, Version: version}, web.Files, time.Unix(1700000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	return s.Handler()
}

func do(h http.Handler, method, target string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestHealthReportsVersion(t *testing.T) {
	w := do(newTest(t, "v0.1.0"), "GET", "/api/health", nil)
	var body map[string]string
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil || body["status"] != "ok" || body["version"] != "v0.1.0" {
		t.Fatalf("health: %d %s", w.Code, w.Body)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("API responses must not be cached")
	}
}

func TestIndexGetsVersion(t *testing.T) {
	w := do(newTest(t, "v0.1.0"), "GET", "/", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `<meta name="goaltracker-version" content="v0.1.0">`) {
		t.Fatalf("index: %d, version not injected", w.Code)
	}
	if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatal("wrong content type")
	}
}

func TestServiceWorkerCacheChangesWithVersion(t *testing.T) {
	sw := do(newTest(t, "v0.2.0"), "GET", "/sw.js", nil).Body.String()
	if !strings.Contains(sw, "'goaltracker-v0.2.0'") {
		t.Fatal("cache name must carry the version")
	}
	dev := do(newTest(t, "dev"), "GET", "/sw.js", nil).Body.String()
	if !strings.Contains(dev, "'goaltracker-dev-1700000000'") {
		t.Fatal("dev builds must get a fresh cache name")
	}
}

// T12: without a token only static files and /api/health answer.
func TestOnlyKnownPathsAnswer(t *testing.T) {
	h := newTest(t, "dev")
	for _, p := range []string{"/", "/index.html", "/sw.js", "/manifest.webmanifest", "/icon-180.png", "/icon-192.png", "/icon-512.png", "/faq/einrichten-phone.webp", "/faq/einrichten-desktop.webp", "/api/health"} {
		if w := do(h, "GET", p, nil); w.Code != 200 {
			t.Errorf("GET %s: %d", p, w.Code)
		}
	}
	if ct := do(h, "GET", "/faq/eintragen-phone.webp", nil).Header().Get("Content-Type"); ct != "image/webp" {
		t.Errorf("FAQ picture: Content-Type %q", ct)
	}
	// ServeMux redirects unclean paths to their clean form, which then gives 404.
	if w := do(h, "GET", "/../go.mod", nil); w.Code != http.StatusTemporaryRedirect || w.Header().Get("Location") != "/go.mod" {
		t.Errorf("GET /../go.mod: %d %s", w.Code, w.Header().Get("Location"))
	}
	for _, p := range []string{"/embed.go", "/go.mod", "/api/", "/api/v1/store", "/api/health/x", "/web/index.html", "/.env", "/admin"} {
		if w := do(h, "GET", p, nil); w.Code != 404 {
			t.Errorf("GET %s: %d, want 404", p, w.Code)
		}
	}
	for _, m := range []string{"POST", "PUT", "DELETE"} {
		if w := do(h, m, "/", nil); w.Code != 405 {
			t.Errorf("%s /: %d, want 405", m, w.Code)
		}
	}
}

func TestSecurityHeadersEverywhere(t *testing.T) {
	h := newTest(t, "dev")
	csp := do(h, "GET", "/", nil).Header().Get("Content-Security-Policy")
	for _, p := range []string{"/", "/api/health", "/nope"} {
		w := do(h, "GET", p, nil)
		for k, want := range map[string]string{
			"Content-Security-Policy":   csp,
			"Strict-Transport-Security": "max-age=31536000",
			"X-Content-Type-Options":    "nosniff",
			"Referrer-Policy":           "no-referrer",
		} {
			if got := w.Header().Get(k); got != want {
				t.Errorf("%s: %s = %q", p, k, got)
			}
		}
	}
}

func TestETag(t *testing.T) {
	h := newTest(t, "dev")
	first := do(h, "GET", "/icon-192.png", nil)
	etag := first.Header().Get("ETag")
	if etag == "" || first.Header().Get("Content-Type") != "image/png" {
		t.Fatal("missing ETag or content type")
	}
	if w := do(h, "GET", "/icon-192.png", map[string]string{"If-None-Match": etag}); w.Code != 304 || w.Body.Len() != 0 {
		t.Fatalf("revalidation: %d", w.Code)
	}
}

// T7: the header allows exactly the inline script that is served, nothing injected next to it.
func TestScriptHashInCSP(t *testing.T) {
	w := do(newTest(t, "v9.9.9"), "GET", "/", nil)
	csp, body := w.Header().Get("Content-Security-Policy"), w.Body.Bytes()
	i := bytes.Index(body, []byte("<script>")) + len("<script>")
	j := bytes.Index(body, []byte("</script>"))
	sum := sha256.Sum256(body[i:j])
	want := "script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "' 'self';"
	if !strings.Contains(csp, want) {
		t.Fatalf("CSP %q lacks %q", csp, want)
	}
	if strings.Contains(strings.SplitN(strings.SplitN(csp, "script-src", 2)[1], ";", 2)[0], "unsafe-inline") {
		t.Fatal("script-src still allows unsafe-inline")
	}
	two := fstest.MapFS{"index.html": {Data: []byte(indexSpot + "<script>a</script><script>b</script>")}, "sw.js": {Data: []byte(swSpot)}}
	if _, err := New(config.Config{Version: "dev"}, two, time.Now()); err == nil {
		t.Fatal("two inline scripts must be refused")
	}
}

func TestPlaceholderMustExist(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte("<html>")}, "sw.js": {Data: []byte(swSpot)}}
	if _, err := New(config.Config{Version: "dev"}, files, time.Now()); err == nil {
		t.Fatal("expected error when index.html lacks the version spot")
	}
}

func TestMissingIndex(t *testing.T) {
	if _, err := New(config.Config{Version: "dev"}, fstest.MapFS{"sw.js": {Data: []byte("x")}}, time.Now()); err == nil {
		t.Fatal("expected error without index.html")
	}
}
