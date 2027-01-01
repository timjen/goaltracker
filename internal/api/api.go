// Package api serves /api/v1/store: one encrypted blob per token.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/timjen/goaltracker/internal/store"
	"github.com/timjen/goaltracker/internal/tokens"
)

// Limits for abuse protection.
const (
	FailuresPerMinute = 10 // wrong tokens per IP before 429
	WritesPerMinute   = 60 // PUT and DELETE per token
	blobVersion       = 0x01
	minBlob           = 1 + 12 + 16 // version, IV, GCM tag
)

// Tokens is what the API needs from the token list.
type Tokens interface{ Valid(hash string) bool }

// API holds the dependencies of the store endpoints.
type API struct {
	Store   *store.Store
	Tokens  Tokens
	Origin  string // allowed origin for changes; empty on a laptop
	MaxBlob int64
	Log     *slog.Logger

	failures *window
	writes   *window
}

// New creates the API.
func New(s *store.Store, t Tokens, origin string, maxBlob int64, log *slog.Logger) *API {
	return &API{Store: s, Tokens: t, Origin: origin, MaxBlob: maxBlob, Log: log,
		failures: newWindow(FailuresPerMinute, time.Minute), writes: newWindow(WritesPerMinute, time.Minute)}
}

// Register adds the routes to mux.
func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/store", a.get)
	mux.HandleFunc("PUT /api/v1/store", a.put)
	mux.HandleFunc("DELETE /api/v1/store", a.del)
}

// Sweep runs until ctx ends and keeps the rate limit maps small.
func (a *API) Sweep(ctx context.Context) {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			a.failures.Sweep()
			a.writes.Sweep()
		}
	}
}

// clientIP takes the last X-Forwarded-For entry: Traefik appends the real peer, and only
// Traefik reaches the app, so earlier entries may be forged by the client.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// auth returns the token hash, or writes an error and returns "".
// A valid token always passes. Only wrong tokens count against the IP, and only they get 429:
// on puma all IPv6 clients share one X-Forwarded-For address (the gateway of the Docker
// network), so failures of others must never lock out someone with a valid token.
func (a *API) auth(w http.ResponseWriter, r *http.Request) string {
	h, ok := "", false
	if v, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); found {
		h, ok = tokens.HashOfBearer(strings.TrimSpace(v))
	}
	if ok && a.Tokens.Valid(h) {
		return h
	}
	ip := clientIP(r)
	if a.failures.Full(ip) {
		w.Header().Set("Retry-After", "60")
		fail(w, http.StatusTooManyRequests, "too many failed attempts")
		return ""
	}
	a.failures.Add(ip)
	w.Header().Set("WWW-Authenticate", `Bearer realm="goaltracker"`)
	fail(w, http.StatusUnauthorized, "valid token required")
	return ""
}

// sameOrigin checks Origin on changes. On a laptop the origin must match the request host.
func (a *API) sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return false
	}
	if a.Origin != "" {
		return o == a.Origin
	}
	return o == "http://"+r.Host || o == "https://"+r.Host
}

func (a *API) get(w http.ResponseWriter, r *http.Request) {
	h := a.auth(w, r)
	if h == "" {
		return
	}
	rev, data, found, err := a.Store.Get(r.Context(), h)
	if err != nil {
		a.internal(w, "get", err)
		return
	}
	if !found {
		fail(w, http.StatusNotFound, "nothing stored")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("ETag", etag(rev))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (a *API) change(w http.ResponseWriter, r *http.Request) string {
	if !a.sameOrigin(r) {
		fail(w, http.StatusForbidden, "origin not allowed")
		return ""
	}
	h := a.auth(w, r)
	if h == "" {
		return ""
	}
	if a.writes.Full(h) {
		w.Header().Set("Retry-After", "60")
		fail(w, http.StatusTooManyRequests, "too many changes")
		return ""
	}
	a.writes.Add(h)
	return h
}

func (a *API) put(w http.ResponseWriter, r *http.Request) {
	h := a.change(w, r)
	if h == "" {
		return
	}
	var want int64
	switch im, inm := r.Header.Get("If-Match"), r.Header.Get("If-None-Match"); {
	case inm == "*" && im == "":
		want = 0
	case im != "" && inm == "":
		n, ok := parseETag(im)
		if !ok {
			fail(w, http.StatusBadRequest, "If-Match must be a revision")
			return
		}
		want = n
	default:
		fail(w, http.StatusPreconditionRequired, "send If-Match or If-None-Match: *")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, a.MaxBlob))
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		fail(w, http.StatusRequestEntityTooLarge, "blob too large")
		return
	case err != nil:
		fail(w, http.StatusBadRequest, "could not read body")
		return
	case len(body) < minBlob || body[0] != blobVersion:
		fail(w, http.StatusBadRequest, "not an encrypted goaltracker blob")
		return
	}
	rev, err := a.Store.Put(r.Context(), h, want, body)
	if errors.Is(err, store.ErrConflict) {
		if rev > 0 {
			w.Header().Set("ETag", etag(rev))
		}
		fail(w, http.StatusPreconditionFailed, "revision changed, fetch and merge first")
		return
	}
	if err != nil {
		a.internal(w, "put", err)
		return
	}
	w.Header().Set("ETag", etag(rev))
	writeJSON(w, http.StatusOK, map[string]int64{"rev": rev})
}

func (a *API) del(w http.ResponseWriter, r *http.Request) {
	h := a.change(w, r)
	if h == "" {
		return
	}
	if err := a.Store.Delete(r.Context(), h); err != nil {
		a.internal(w, "delete", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// internal logs the error without any token data.
func (a *API) internal(w http.ResponseWriter, op string, err error) {
	a.Log.Error("store "+op+" failed", "error", err.Error())
	fail(w, http.StatusInternalServerError, "internal error")
}

func etag(rev int64) string { return `"` + strconv.FormatInt(rev, 10) + `"` }

func parseETag(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if len(s) < 3 || s[0] != '"' || s[len(s)-1] != '"' {
		return 0, false
	}
	n, err := strconv.ParseInt(s[1:len(s)-1], 10, 64)
	return n, err == nil && n > 0
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
