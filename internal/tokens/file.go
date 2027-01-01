package tokens

import (
	"bufio"
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

// A line is "<sha256 hex>  <name>  # <note>". Name and note are free text for the operator;
// the app ignores them and never logs them.
var lineRe = regexp.MustCompile(`^([0-9a-f]{64})(?:\s+(.*))?$`)

// List holds the valid token hashes. It reloads the file when it changes.
type List struct {
	path   string
	forbid string // hash that must not be accepted, see TestToken
	log    *slog.Logger

	mu     sync.RWMutex
	hashes map[string]string // hash -> label
	loaded bool              // the last read succeeded
	stamp  fileStamp
}

type fileStamp struct {
	mtime time.Time
	size  int64
	ino   uint64
	ok    bool
}

// NewList reads path once. forbid, if not empty, is a hash that is skipped with an error.
func NewList(path, forbid string, log *slog.Logger) *List {
	l := &List{path: path, forbid: forbid, log: log, hashes: map[string]string{}}
	l.Reload()
	return l
}

func stampOf(path string) fileStamp {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	s := fileStamp{mtime: fi.ModTime(), size: fi.Size(), ok: true}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		s.ino = st.Ino
	}
	return s
}

// Changed reports whether mtime, size or inode differ from the last read. Editors often
// replace the file, so the inode matters; the directory is mounted for the same reason.
func (l *List) Changed() bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return stampOf(l.path) != l.stamp
}

// Reload reads the file. On error the old list stays and Loaded reports false.
func (l *List) Reload() {
	st := stampOf(l.path)
	b, err := os.ReadFile(l.path)
	if err != nil {
		l.mu.Lock()
		l.loaded, l.stamp = false, st
		l.mu.Unlock()
		l.log.Warn("token file not readable, keeping previous list", "path", l.path, "error", err.Error())
		return
	}
	next := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m := lineRe.FindStringSubmatch(line)
		if m == nil {
			l.log.Error("token file: invalid line, skipped", "line", n)
			continue
		}
		if l.forbid != "" && m[1] == l.forbid {
			l.log.Error("token file: test token on a server, skipped", "line", n)
			continue
		}
		next[m[1]] = m[2]
	}
	l.mu.Lock()
	l.hashes, l.loaded, l.stamp = next, true, st
	l.mu.Unlock()
	l.log.Info("token file loaded", "tokens", len(next))
}

// Watch reloads the file whenever it changed, checking every interval until stop closes.
func (l *List) Watch(interval time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			if l.Changed() {
				l.Reload()
			}
		}
	}
}

// Valid reports whether hash belongs to a listed token.
func (l *List) Valid(hash string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	_, ok := l.hashes[hash]
	return ok
}

// Snapshot returns the current hashes and whether the last read succeeded.
func (l *List) Snapshot() (map[string]bool, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make(map[string]bool, len(l.hashes))
	for h := range l.hashes {
		out[h] = true
	}
	return out, l.loaded
}

// ContainsHash reports whether the file at path lists hash, even if it is the forbidden one.
func ContainsHash(path, hash string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if m := lineRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil && m[1] == hash {
			return true, nil
		}
	}
	return false, nil
}

// Line formats an entry for the token file.
func Line(hash, label string) string { return fmt.Sprintf("%s  %s", hash, label) }
