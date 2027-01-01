package tokens

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// The same vectors are used by the browser tests, so both sides derive identical keys.
func TestVectors(t *testing.T) {
	b, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vs []struct {
		Token, Bearer, Hash string
		EncKey              string `json:"enc_key"`
		Plain, Blob         string
	}
	if err := json.Unmarshal(b, &vs); err != nil || len(vs) < 3 {
		t.Fatal("bad vectors file")
	}
	for _, v := range vs {
		br, err := Bearer(v.Token)
		if err != nil || br != v.Bearer {
			t.Errorf("%s: bearer %q", v.Token, br)
		}
		h, _ := HashOfToken(v.Token)
		hb, ok := HashOfBearer(v.Bearer)
		if h != v.Hash || !ok || hb != v.Hash {
			t.Errorf("%s: hash mismatch", v.Token)
		}
		// The encryption key stays in the browser; this checks the vector the browser tests use.
		raw, _ := parse(v.Token)
		k, _ := hkdf.Key(sha256.New, raw, []byte(salt), "enc-v1", 32)
		if hex.EncodeToString(k) != v.EncKey {
			t.Errorf("%s: enc key", v.Token)
		}
		blob, _ := base64.StdEncoding.DecodeString(v.Blob)
		blk, _ := aes.NewCipher(k)
		gcm, _ := cipher.NewGCM(blk)
		if len(blob) < 29 || blob[0] != 1 {
			t.Fatalf("%s: blob format", v.Token)
		}
		pt, err := gcm.Open(nil, blob[1:13], blob[13:], []byte("goaltracker-v1"))
		if err != nil || !bytes.Equal(pt, []byte(v.Plain)) {
			t.Errorf("%s: blob does not open: %v", v.Token, err)
		}
	}
}

// T1: tokens carry 128 random bits and look like a UUID.
func TestNewToken(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		tok := New()
		if !re.MatchString(tok) || seen[tok] {
			t.Fatalf("bad or repeated token %q", tok)
		}
		seen[tok] = true
	}
}

func TestRejectsMalformed(t *testing.T) {
	for _, s := range []string{"", "abc", "00000000000040008000000000000000", "0000000g-0000-4000-8000-000000000000"} {
		if _, err := AuthKey(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
	for _, s := range []string{"", "!!", "c2hvcnQ"} {
		if _, ok := HashOfBearer(s); ok {
			t.Errorf("bearer %q accepted", s)
		}
	}
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestParseFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "tokens.txt")
	a, _ := HashOfToken("3f1e2d4c-5b6a-7980-a1b2-c3d4e5f60718")
	test, _ := HashOfToken(TestToken)
	write(t, p, "# comment\n\n"+Line(a, "Oma  # iPhone, seit Januar")+"\nnot a hash\n"+strings.ToUpper(a)+"\n"+test+"\n")
	l := NewList(p, test, quiet)
	if !l.Valid(a) {
		t.Fatal("listed hash not valid")
	}
	if l.Valid(test) {
		t.Fatal("forbidden test hash accepted")
	}
	if snap, ok := l.Snapshot(); !ok || len(snap) != 1 {
		t.Fatalf("snapshot %v %v", snap, ok)
	}
	if found, _ := ContainsHash(p, test); !found {
		t.Fatal("ContainsHash misses the test hash")
	}
}

// T13: an editor replaces the file (new inode). The removed token must stop working.
func TestReloadAfterReplace(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "tokens.txt")
	a, _ := HashOfToken("3f1e2d4c-5b6a-7980-a1b2-c3d4e5f60718")
	b, _ := HashOfToken(New())
	write(t, p, Line(a, "Oma")+"\n"+Line(b, "Opa")+"\n")
	l := NewList(p, "", quiet)
	if !l.Valid(a) || !l.Valid(b) {
		t.Fatal("initial load")
	}
	tmp := filepath.Join(dir, ".tokens.txt.swp")
	write(t, tmp, Line(b, "Opa")+"\n")
	if err := os.Rename(tmp, p); err != nil {
		t.Fatal(err)
	}
	if !l.Changed() {
		t.Fatal("replacement not detected")
	}
	l.Reload()
	if l.Valid(a) || !l.Valid(b) {
		t.Fatal("revoked token still valid after replace")
	}
}

func TestMissingFileKeepsList(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "tokens.txt")
	a, _ := HashOfToken(New())
	write(t, p, a+"\n")
	l := NewList(p, "", quiet)
	_ = os.Remove(p)
	l.Reload()
	if _, ok := l.Snapshot(); ok || !l.Valid(a) {
		t.Fatal("a failed read must keep the old list and report not loaded")
	}
}
