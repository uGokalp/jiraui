package shelf

import (
	"sync"
	"time"
)

// Mem is a shelf store that keeps entries in memory. Tests use it, and
// the app uses it when the database cannot be opened.
type Mem struct {
	mu sync.Mutex
	m  map[string]memRec
}

type memRec struct {
	body    []byte
	etag    string
	fetched time.Time
}

// NewMem returns an empty memory store.
func NewMem() *Mem { return &Mem{m: map[string]memRec{}} }

// Load returns a saved entry.
func (m *Mem) Load(key string) (body []byte, fetched time.Time, etag string, ok bool, err error) {
	if m == nil {
		return nil, time.Time{}, "", false, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.m[key]
	if !ok {
		return nil, time.Time{}, "", false, nil
	}
	return append([]byte(nil), r.body...), r.fetched, r.etag, true, nil
}

// Save writes an entry.
func (m *Mem) Save(key string, body []byte, fetched time.Time, etag string) error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.m == nil {
		m.m = map[string]memRec{}
	}
	m.m[key] = memRec{body: append([]byte(nil), body...), etag: etag, fetched: fetched}
	return nil
}
