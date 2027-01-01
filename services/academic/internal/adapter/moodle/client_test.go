package moodle

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type memCache struct {
	mu    sync.Mutex
	items map[string][]byte
	locks map[string]bool
}

func newMemCache() *memCache {
	return &memCache{items: make(map[string][]byte), locks: make(map[string]bool)}
}

func (m *memCache) GetBytes(_ context.Context, key string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.items[key]
	if !ok {
		return nil, false, nil
	}
	cp := make([]byte, len(v))
	copy(cp, v)
	return cp, true, nil
}
func (m *memCache) SetBytes(_ context.Context, key string, value []byte, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]byte, len(value))
	copy(cp, value)
	m.items[key] = cp
	return nil
}
func (m *memCache) AcquireLock(_ context.Context, key string, _ time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.locks[key] {
		return false, nil
	}
	m.locks[key] = true
	return true, nil
}
func (m *memCache) ReleaseLock(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.locks, key)
	return nil
}

func TestAcademicMoodleSWR(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"grades":[90]}`))
	}))
	defer srv.Close()

	cache := newMemCache()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	c := New(Config{APIURL: srv.URL, APIToken: "tok", Timeout: 2 * time.Second, FreshTTL: 5 * time.Minute, StaleTTL: 15 * time.Minute}, cache, log)

	res1, err := c.GetGrades(context.Background())
	if err != nil || res1.CacheStatus != "miss" || calls.Load() != 1 {
		t.Fatalf("expected miss/1, got err=%v status=%s calls=%d", err, res1.CacheStatus, calls.Load())
	}
	res2, err := c.GetGrades(context.Background())
	if err != nil || res2.CacheStatus != "hit" || calls.Load() != 1 {
		t.Fatalf("expected hit/1, got err=%v status=%s calls=%d", err, res2.CacheStatus, calls.Load())
	}

	stale, _ := json.Marshal(cachedEnvelope{Payload: json.RawMessage(`{"grades":[85]}`), FetchedAt: time.Now().Add(-10 * time.Minute).Unix()})
	_ = cache.SetBytes(context.Background(), "academic:moodle:grades", stale, 15*time.Minute)

	res3, err := c.GetGrades(context.Background())
	if err != nil || res3.CacheStatus != "stale" {
		t.Fatalf("expected stale, got err=%v status=%s", err, res3.CacheStatus)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && calls.Load() < 2 {
		time.Sleep(15 * time.Millisecond)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected background refresh call=2, got %d", calls.Load())
	}
}
