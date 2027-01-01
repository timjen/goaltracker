package main

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/timjen/goaltracker/internal/config"
	"github.com/timjen/goaltracker/internal/tokens"
)

// T10: the laptop test token must never work on a server.
func TestServerRefusesTestToken(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "tokens.txt")
	h, _ := tokens.HashOfToken(tokens.TestToken)
	_ = os.WriteFile(file, []byte(tokens.Line(h, "test")+"\n"), 0o600)
	cfg := config.Config{Host: "gt.example.org", Port: 0, Version: "dev", DBPath: filepath.Join(dir, "db"), TokensFile: file, MaxBlob: 4096, PurgeDays: 30}
	err := serve(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil || !strings.Contains(err.Error(), "test token") {
		t.Fatalf("expected refusal, got %v", err)
	}
	if _, err := os.Stat(cfg.DBPath); err == nil {
		t.Fatal("refusal must happen before the database is touched")
	}
}

// The shipped laptop file holds exactly the test token.
func TestLocalTokenFile(t *testing.T) {
	h, _ := tokens.HashOfToken(tokens.TestToken)
	found, err := tokens.ContainsHash("../../secrets.local/tokens.txt", h)
	if err != nil || !found {
		t.Fatalf("secrets.local/tokens.txt must list the test token: %v", err)
	}
}

func TestTokenNew(t *testing.T) {
	var out bytes.Buffer
	if err := tokenCmd(config.Config{Host: "gt.example.org"}, []string{"new", "Oma"}, &out); err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`https://gt\.example\.org/#sync=([0-9a-f-]{36})\n`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("no link in %q", out.String())
	}
	h, _ := tokens.HashOfToken(m[1])
	if !strings.Contains(out.String(), "\n"+h+"  Oma\n") {
		t.Fatal("line for tokens.txt missing or wrong")
	}
	out.Reset()
	if err := tokenCmd(config.Config{}, []string{"new", "Oma", "iPhone und Laptop, seit Januar"}, &out); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`\n[0-9a-f]{64}  Oma  # iPhone und Laptop, seit Januar\n`).MatchString(out.String()) {
		t.Fatalf("note missing in %q", out.String())
	}
	for _, bad := range [][]string{{}, {"old"}, {"new", "a\nb"}, {"new", strings.Repeat("x", 61)}, {"new", "a#b"}, {"new", "a", "b\nc"}, {"new", "a", strings.Repeat("x", 201)}, {"new", "a", "b", "c"}} {
		if err := tokenCmd(config.Config{}, bad, io.Discard); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
