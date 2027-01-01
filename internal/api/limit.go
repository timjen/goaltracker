package api

import (
	"sync"
	"time"
)

// window counts events per key within a sliding minute.
type window struct {
	mu     sync.Mutex
	limit  int
	period time.Duration
	hits   map[string][]time.Time
	now    func() time.Time
}

func newWindow(limit int, period time.Duration) *window {
	return &window{limit: limit, period: period, hits: map[string][]time.Time{}, now: time.Now}
}

func (w *window) recent(key string) []time.Time {
	cut := w.now().Add(-w.period)
	h := w.hits[key]
	i := 0
	for i < len(h) && !h[i].After(cut) {
		i++
	}
	h = h[i:]
	if len(h) == 0 {
		delete(w.hits, key)
	} else {
		w.hits[key] = h
	}
	return h
}

// Full reports whether key reached the limit.
func (w *window) Full(key string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.recent(key)) >= w.limit
}

// Add records one event for key.
func (w *window) Add(key string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.hits[key] = append(w.recent(key), w.now())
}

// Sweep drops old entries so the map cannot grow without bound.
func (w *window) Sweep() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for k := range w.hits {
		w.recent(k)
	}
}
