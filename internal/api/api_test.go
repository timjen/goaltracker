package api

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/timjen/goaltracker/internal/store"
	"github.com/timjen/goaltracker/internal/tokens"
)

const (
	tokA   = "3f1e2d4c-5b6a-7980-a1b2-c3d4e5f60718"
	origin = "https://gt.example.org"
)

type env struct {
	h      http.Handler
	list   *tokens.List
	file   string
	db     string
	logs   *bytes.Buffer
	bearer string
}

func setup(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	e := &env{file: filepath.Join(dir, "tokens.txt"), db: filepath.Join(dir, "goaltracker.db"), logs: &bytes.Buffer{}}
	log := slog.New(slog.NewTextHandler(e.logs, nil))
	hash, _ := tokens.HashOfToken(tokA)
	if err := os.WriteFile(e.file, []byte(tokens.Line(hash, "Oma")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.list = tokens.NewList(e.file, "", log)
	st, err := store.Open(context.Background(), e.db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	a := New(st, e.list, origin, 4096, log)
	mux := http.NewServeMux()
	a.Register(mux)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	e.h = mux
	e.bearer, _ = tokens.Bearer(tokA)
	return e
}

type req struct {
	method, bearer, origin, ifMatch, ifNoneMatch, xff string
	body                                              []byte
}

func (e *env) do(r req) *httptest.ResponseRecorder {
	hr := httptest.NewRequest(r.method, "/api/v1/store", bytes.NewReader(r.body))
	hr.RemoteAddr = "172.20.0.2:40000" // Traefik
	if r.bearer != "" {
		hr.Header.Set("Authorization", "Bearer "+r.bearer)
	}
	for k, v := range map[string]string{"Origin": r.origin, "If-Match": r.ifMatch, "If-None-Match": r.ifNoneMatch, "X-Forwarded-For": r.xff} {
		if v != "" {
			hr.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, hr)
	return w
}

func blob(n int) []byte {
	b := bytes.Repeat([]byte{0xab}, n)
	b[0] = blobVersion
	return b
}

func TestRoundTrip(t *testing.T) {
	e := setup(t)
	if w := e.do(req{method: "GET", bearer: e.bearer}); w.Code != 404 {
		t.Fatalf("empty GET: %d", w.Code)
	}
	w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifNoneMatch: "*", body: blob(64)})
	if w.Code != 200 || w.Header().Get("ETag") != `"1"` {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	w = e.do(req{method: "GET", bearer: e.bearer})
	if w.Code != 200 || w.Header().Get("ETag") != `"1"` || !bytes.Equal(w.Body.Bytes(), blob(64)) {
		t.Fatalf("GET: %d", w.Code)
	}
	if w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifMatch: `"1"`, body: blob(80)}); w.Code != 200 || w.Header().Get("ETag") != `"2"` {
		t.Fatalf("update: %d", w.Code)
	}
	if w := e.do(req{method: "DELETE", bearer: e.bearer, origin: origin}); w.Code != 204 {
		t.Fatalf("delete: %d", w.Code)
	}
	if w := e.do(req{method: "GET", bearer: e.bearer}); w.Code != 404 {
		t.Fatalf("after delete: %d", w.Code)
	}
}

// T9: the second device writing on an old revision gets 412 and the current ETag.
func TestConflict(t *testing.T) {
	e := setup(t)
	e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifNoneMatch: "*", body: blob(40)})
	e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifMatch: `"1"`, body: blob(40)})
	w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifMatch: `"1"`, body: blob(40)})
	if w.Code != 412 || w.Header().Get("ETag") != `"2"` {
		t.Fatalf("stale write: %d %s", w.Code, w.Header().Get("ETag"))
	}
	if w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifNoneMatch: "*", body: blob(40)}); w.Code != 412 {
		t.Fatalf("create over existing: %d", w.Code)
	}
	if w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, body: blob(40)}); w.Code != 428 {
		t.Fatalf("no precondition: %d", w.Code)
	}
}

// A deleted state never hands out an old revision again.
func TestDeleteKeepsRevision(t *testing.T) {
	e := setup(t)
	e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifNoneMatch: "*", body: blob(40)})
	if w := e.do(req{method: "DELETE", bearer: e.bearer, origin: origin}); w.Code != 204 {
		t.Fatalf("delete: %d", w.Code)
	}
	if w := e.do(req{method: "GET", bearer: e.bearer}); w.Code != 404 || w.Header().Get("ETag") != "" {
		t.Fatalf("GET after delete: %d %q", w.Code, w.Header().Get("ETag"))
	}
	if w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifMatch: `"1"`, body: blob(40)}); w.Code != 412 || w.Header().Get("ETag") != "" {
		t.Fatalf("If-Match on deleted state: %d %q", w.Code, w.Header().Get("ETag"))
	}
	w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifNoneMatch: "*", body: blob(40)})
	if w.Code != 200 || w.Header().Get("ETag") == `"1"` {
		t.Fatalf("recreate: %d %s", w.Code, w.Header().Get("ETag"))
	}
	if w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifMatch: `"1"`, body: blob(40)}); w.Code != 412 {
		t.Fatalf("PUT with revision from before the delete: %d, want 412", w.Code)
	}
}

// T12: without a valid token no store route answers with data.
func TestEveryRouteNeedsToken(t *testing.T) {
	e := setup(t)
	other, _ := tokens.Bearer(tokens.New())
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		for _, b := range []string{"", "garbage", other} {
			w := e.do(req{method: m, bearer: b, origin: origin, ifNoneMatch: "*", body: blob(40)})
			if w.Code != 401 {
				t.Errorf("%s with bearer %q: %d, want 401", m, b, w.Code)
			}
		}
	}
	if w := e.do(req{method: "POST", bearer: e.bearer, origin: origin}); w.Code != 404 {
		t.Errorf("POST: %d", w.Code)
	}
}

// T1: after 10 wrong tokens per minute further wrong tokens from that IP get 429.
// A valid token from the same IP still works: on puma all IPv6 clients share one address.
func TestFailureLimit(t *testing.T) {
	e := setup(t)
	for i := 0; i < FailuresPerMinute; i++ {
		if w := e.do(req{method: "GET", bearer: "wrong", xff: "203.0.113.7"}); w.Code != 401 {
			t.Fatalf("attempt %d: %d", i, w.Code)
		}
	}
	if w := e.do(req{method: "GET", bearer: "wrong", xff: "203.0.113.7"}); w.Code != 429 {
		t.Fatalf("wrong token after limit: %d", w.Code)
	}
	if w := e.do(req{method: "GET", bearer: e.bearer, xff: "203.0.113.7"}); w.Code != 404 {
		t.Fatalf("valid token from the same IP after limit: %d, want 404", w.Code)
	}
	if w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifNoneMatch: "*", body: blob(40), xff: "203.0.113.7"}); w.Code != 200 {
		t.Fatalf("valid write from the same IP after limit: %d", w.Code)
	}
	if w := e.do(req{method: "GET", bearer: "wrong", xff: "203.0.113.8"}); w.Code != 401 {
		t.Fatalf("other IP must not be blocked: %d", w.Code)
	}
}

// T11: entries a client puts in front of X-Forwarded-For do not change its key.
func TestForgedForwardedFor(t *testing.T) {
	e := setup(t)
	for i := 0; i < FailuresPerMinute; i++ {
		e.do(req{method: "GET", bearer: "wrong", xff: "10.0.0." + strconv.Itoa(i+1) + ", 203.0.113.9"})
	}
	if w := e.do(req{method: "GET", bearer: "wrong", xff: "198.51.100.1, 203.0.113.9"}); w.Code != 429 {
		t.Fatalf("forged prefix escaped the limit: %d", w.Code)
	}
}

func TestWriteLimit(t *testing.T) {
	e := setup(t)
	e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifNoneMatch: "*", body: blob(40)})
	for i := 1; i < WritesPerMinute; i++ {
		e.do(req{method: "DELETE", bearer: e.bearer, origin: origin})
	}
	if w := e.do(req{method: "DELETE", bearer: e.bearer, origin: origin}); w.Code != 429 {
		t.Fatalf("write %d: %d", WritesPerMinute+1, w.Code)
	}
}

// T5: uploads above the limit are refused; so is anything that is not a blob.
func TestSizeAndFormat(t *testing.T) {
	e := setup(t)
	if w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifNoneMatch: "*", body: blob(4097)}); w.Code != 413 {
		t.Fatalf("too large: %d", w.Code)
	}
	if w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifNoneMatch: "*", body: blob(4096)}); w.Code != 200 {
		t.Fatalf("at limit: %d", w.Code)
	}
	plain := []byte(`{"boards":{"2027":{"title":"Mein 2027 mit genug Text"}}}`)
	if w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifMatch: `"1"`, body: plain}); w.Code != 400 {
		t.Fatalf("plaintext JSON: %d", w.Code)
	}
	if w := e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifMatch: `"1"`, body: blob(10)}); w.Code != 400 {
		t.Fatalf("too short: %d", w.Code)
	}
}

// T6: changes from another origin, or without Origin, are refused.
func TestOrigin(t *testing.T) {
	e := setup(t)
	for _, o := range []string{"", "https://evil.example", "http://gt.example.org", "https://gt.example.org.evil.example"} {
		for _, m := range []string{"PUT", "DELETE"} {
			if w := e.do(req{method: m, bearer: e.bearer, origin: o, ifNoneMatch: "*", body: blob(40)}); w.Code != 403 {
				t.Errorf("%s from %q: %d", m, o, w.Code)
			}
		}
	}
}

func TestLaptopOrigin(t *testing.T) {
	e := setup(t)
	a := New(nil, e.list, "", 4096, slog.Default())
	r := httptest.NewRequest("PUT", "/api/v1/store", nil)
	r.Host = "127.0.0.1:8080"
	r.Header.Set("Origin", "http://127.0.0.1:8080")
	if !a.sameOrigin(r) {
		t.Fatal("own origin refused on laptop")
	}
	r.Header.Set("Origin", "http://localhost:9999")
	if a.sameOrigin(r) {
		t.Fatal("foreign origin accepted on laptop")
	}
}

// T13 at the API: a token removed by replacing the file is refused after the reload.
func TestRevokedByReplace(t *testing.T) {
	e := setup(t)
	if w := e.do(req{method: "GET", bearer: e.bearer}); w.Code != 404 {
		t.Fatalf("before: %d", w.Code)
	}
	tmp := e.file + ".new"
	_ = os.WriteFile(tmp, []byte("# empty\n"), 0o600)
	_ = os.Rename(tmp, e.file)
	if e.list.Changed() {
		e.list.Reload()
	}
	if w := e.do(req{method: "GET", bearer: e.bearer}); w.Code != 401 {
		t.Fatalf("revoked token: %d", w.Code)
	}
}

// T2 and T3: neither logs nor the database contain the token, the bearer or the label.
func TestNoSecretsInLogsOrDatabase(t *testing.T) {
	e := setup(t)
	e.do(req{method: "GET", bearer: "wrong"})
	e.do(req{method: "PUT", bearer: e.bearer, origin: origin, ifNoneMatch: "*", body: blob(64)})
	e.do(req{method: "GET", bearer: e.bearer})
	hash, _ := tokens.HashOfToken(tokA)
	for _, secret := range []string{tokA, e.bearer, hash} {
		if strings.Contains(e.logs.String(), secret) {
			t.Fatalf("log contains %q", secret)
		}
	}
	raw, _ := os.ReadFile(e.db)
	wal, _ := os.ReadFile(e.db + "-wal")
	all := append(raw, wal...)
	for _, secret := range []string{tokA, e.bearer, "Oma"} {
		if bytes.Contains(all, []byte(secret)) {
			t.Fatalf("database contains %q", secret)
		}
	}
}

// An empty token list (fresh server) rejects every data access.
func TestEmptyListRejectsAll(t *testing.T) {
	e := setup(t)
	_ = os.WriteFile(e.file, nil, 0o600)
	e.list.Reload()
	if snap, ok := e.list.Snapshot(); !ok || len(snap) != 0 {
		t.Fatal("empty file must load as an empty list")
	}
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		if w := e.do(req{method: m, bearer: e.bearer, origin: origin, ifNoneMatch: "*", body: blob(40)}); w.Code != 401 {
			t.Errorf("%s with empty list: %d", m, w.Code)
		}
	}
}
