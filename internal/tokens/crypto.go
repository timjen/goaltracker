// Package tokens handles access tokens: generating them, deriving keys and reading the token file.
//
// A token is 16 random bytes written like a UUID (8-4-4-4-12 hex). It never leaves the
// user's devices. Browser and server both derive from it with HKDF-SHA-256 (salt "goaltracker"):
//
//	info "auth-v1" -> 32 bytes, sent base64url-encoded as "Authorization: Bearer ..."
//	info "enc-v1"  -> AES-GCM-256 key, used only in the browser
//
// The token file holds sha256(authKey) in hex, so neither the file nor the database
// allows decrypting data or signing in.
package tokens

import (
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
)

const (
	salt     = "goaltracker"
	infoAuth = "auth-v1"
	authLen  = 32
)

// TestToken is the fixed token for laptops. Its hash is in secrets.local/tokens.txt.
// The app refuses to start when GOALTRACKER_HOST is set and this hash is in the token file.
const TestToken = "00000000-0000-4000-8000-000000000000"

var tokenRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ErrFormat means a token is not in the 8-4-4-4-12 hex form.
var ErrFormat = errors.New("token must look like xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx")

// New returns a fresh token with 128 random bits.
func New() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read never fails on supported platforms
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func parse(token string) ([]byte, error) {
	t := strings.ToLower(strings.TrimSpace(token))
	if !tokenRe.MatchString(t) {
		return nil, ErrFormat
	}
	return hex.DecodeString(strings.ReplaceAll(t, "-", ""))
}

// AuthKey derives the bearer secret from a token.
func AuthKey(token string) ([]byte, error) {
	raw, err := parse(token)
	if err != nil {
		return nil, err
	}
	return hkdf.Key(sha256.New, raw, []byte(salt), infoAuth, authLen)
}

// Bearer returns the value for the Authorization header.
func Bearer(token string) (string, error) {
	k, err := AuthKey(token)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(k), nil
}

// HashOfToken returns the line key for the token file.
func HashOfToken(token string) (string, error) {
	k, err := AuthKey(token)
	if err != nil {
		return "", err
	}
	return hashKey(k), nil
}

// HashOfBearer checks a bearer value and returns its hash for the lookup.
func HashOfBearer(b string) (string, bool) {
	k, err := base64.RawURLEncoding.DecodeString(b)
	if err != nil || len(k) != authLen {
		return "", false
	}
	return hashKey(k), true
}

func hashKey(k []byte) string {
	s := sha256.Sum256(k)
	return hex.EncodeToString(s[:])
}
