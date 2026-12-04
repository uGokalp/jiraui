package shelf

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReadReturnsStaleWhileRefreshRuns(t *testing.T) {
	mem := NewMem()
	past := time.Now().Add(-time.Hour)
	if err := mem.Save("issue:1", []byte("old"), past, "e1"); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	s := New(mem, Options{Lanes: 4})
	t.Cleanup(s.Close)

	got := s.Read(context.Background(), "issue:1", time.Minute, false, true, func(ctx context.Context, etag string) (Result, error) {
		if etag != "e1" {
			t.Errorf("etag %q", etag)
		}
		close(started)
		<-release
		return Result{Body: []byte("new"), ETag: "e2"}, nil
	})
	if string(got.Body) != "old" || !got.Refreshing {
		t.Fatalf("body %q refreshing %v", got.Body, got.Refreshing)
	}
	<-started
	release <- struct{}{}
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	got = s.Peek("issue:1")
	if string(got.Body) != "new" || got.ETag != "e2" || got.Rev != 2 {
		t.Fatalf("%+v", got)
	}
	body, fetched, etag, ok, err := mem.Load("issue:1")
	if err != nil || !ok || string(body) != "new" || etag != "e2" || fetched.IsZero() {
		t.Fatalf("stored %q %q ok %v err %v", body, etag, ok, err)
	}
}

func TestFreshReadDoesNotFetch(t *testing.T) {
	mem := NewMem()
	_ = mem.Save("k", []byte("v"), time.Now(), "e")
	s := New(mem, Options{Lanes: 2})
	t.Cleanup(s.Close)
	n := 0
	got := s.Read(context.Background(), "k", time.Minute, false, true, func(context.Context, string) (Result, error) {
		n++
		return Result{Body: []byte("x")}, nil
	})
	if n != 0 || string(got.Body) != "v" || !got.Fresh {
		t.Fatalf("fetches %d body %q fresh %v", n, got.Body, got.Fresh)
	}
}

func TestSingleflight(t *testing.T) {
	s := New(NewMem(), Options{Lanes: 4})
	t.Cleanup(s.Close)
	var n atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	fetch := func(context.Context, string) (Result, error) {
		n.Add(1)
		once.Do(func() { close(started) })
		<-release
		return Result{Body: []byte("v"), ETag: "e"}, nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Read(context.Background(), "same", time.Second, false, true, fetch)
		}()
	}
	<-started
	time.Sleep(20 * time.Millisecond)
	if got := n.Load(); got != 1 {
		t.Fatalf("fetches %d, want 1", got)
	}
	close(release)
	wg.Wait()
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if string(s.Peek("same").Body) != "v" {
		t.Fatal(s.Peek("same"))
	}
}

func TestBackgroundLeavesALaneFree(t *testing.T) {
	s := New(NewMem(), Options{Lanes: 4})
	t.Cleanup(s.Close)
	var current atomic.Int32
	var max atomic.Int32
	release := make(chan struct{})
	entered := make(chan struct{}, 8)
	fetch := func(context.Context, string) (Result, error) {
		n := current.Add(1)
		for {
			old := max.Load()
			if n <= old || max.CompareAndSwap(old, n) {
				break
			}
		}
		entered <- struct{}{}
		<-release
		current.Add(-1)
		return Result{Body: []byte("x")}, nil
	}
	for i := 0; i < 6; i++ {
		s.Read(context.Background(), string(rune('a'+i)), 0, true, false, fetch)
	}
	waitN(t, entered, 3)
	s.Read(context.Background(), "click", 0, true, true, fetch)
	waitN(t, entered, 1)
	if got := max.Load(); got != 4 {
		t.Fatalf("peak %d, want 4 (3 background + the click)", got)
	}
	close(release)
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func waitN(t *testing.T, ch <-chan struct{}, n int) {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for i := 0; i < n; i++ {
		select {
		case <-ch:
		case <-timeout:
			t.Fatalf("timed out after %d of %d", i, n)
		}
	}
}

func TestNotModifiedKeepsBody(t *testing.T) {
	mem := NewMem()
	_ = mem.Save("k", []byte("same"), time.Now().Add(-time.Hour), "e")
	s := New(mem, Options{Lanes: 2})
	t.Cleanup(s.Close)
	s.Read(context.Background(), "k", time.Millisecond, false, true, func(context.Context, string) (Result, error) {
		return Result{NotModified: true, ETag: "e"}, nil
	})
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := s.Peek("k")
	if string(got.Body) != "same" || got.Rev != 1 || got.FetchedAt.IsZero() {
		t.Fatalf("%+v", got)
	}
}

func TestErrorKeepsBodyAndBacksOff(t *testing.T) {
	mem := NewMem()
	_ = mem.Save("k", []byte("kept"), time.Now().Add(-time.Hour), "")
	now := time.Now()
	s := New(mem, Options{Lanes: 2, Backoff: time.Minute, Now: func() time.Time { return now }})
	t.Cleanup(s.Close)
	n := 0
	fetch := func(context.Context, string) (Result, error) {
		n++
		return Result{}, errors.New("down")
	}
	s.Read(context.Background(), "k", time.Second, false, true, fetch)
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n != 1 || string(s.Peek("k").Body) != "kept" || s.Peek("k").Err == nil {
		t.Fatalf("n %d peek %+v", n, s.Peek("k"))
	}
	s.Read(context.Background(), "k", time.Second, false, true, fetch)
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("backoff fetched again: %d", n)
	}
	now = now.Add(2 * time.Minute)
	s.Read(context.Background(), "k", time.Second, false, true, fetch)
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("after backoff %d", n)
	}
}

func TestSeedDoesNotClobber(t *testing.T) {
	s := New(NewMem(), Options{Lanes: 1})
	t.Cleanup(s.Close)
	s.Seed("issue:A", []byte("list"))
	if string(s.Peek("issue:A").Body) != "list" || !s.Peek("issue:A").FetchedAt.IsZero() {
		t.Fatal(s.Peek("issue:A"))
	}
	s.Read(context.Background(), "issue:A", time.Minute, true, true, func(context.Context, string) (Result, error) {
		return Result{Body: []byte("detail"), ETag: "d"}, nil
	})
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.Seed("issue:A", []byte("list-again"))
	if string(s.Peek("issue:A").Body) != "detail" {
		t.Fatal(s.Peek("issue:A"))
	}
}

type holdStore struct {
	Mem
	mu      sync.Mutex
	entered chan struct{}
	hold    chan struct{}
	once    bool
}

func (s *holdStore) Save(key string, body []byte, fetched time.Time, etag string) error {
	s.mu.Lock()
	first := !s.once
	if first {
		s.once = true
	}
	s.mu.Unlock()
	if first {
		s.entered <- struct{}{}
		<-s.hold
	}
	return s.Mem.Save(key, body, fetched, etag)
}

func TestSeedSaveCannotClobberNewerDetail(t *testing.T) {
	st := &holdStore{Mem: *NewMem(), entered: make(chan struct{}), hold: make(chan struct{})}
	s := New(&st.Mem, Options{Lanes: 2})
	// Use the hold store as the shelf store.
	s.store = st
	t.Cleanup(s.Close)
	done := make(chan struct{})
	go func() {
		s.Seed("issue:1", []byte("list"))
		close(done)
	}()
	<-st.entered
	s.Read(context.Background(), "issue:1", 0, true, true, func(context.Context, string) (Result, error) {
		return Result{Body: []byte("detail"), ETag: "det"}, nil
	})
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	close(st.hold)
	<-done
	body, fetched, etag, ok, err := st.Load("issue:1")
	if err != nil || !ok || string(body) != "detail" || etag != "det" || fetched.IsZero() {
		t.Fatalf("disk %q etag %q fetched zero %v ok %v err %v", body, etag, fetched.IsZero(), ok, err)
	}
}

func TestForceRetriesAfterInFlightError(t *testing.T) {
	s := New(NewMem(), Options{Lanes: 2, Backoff: time.Minute})
	t.Cleanup(s.Close)
	started := make(chan struct{})
	release := make(chan struct{})
	var n atomic.Int32
	fetch := func(context.Context, string) (Result, error) {
		if n.Add(1) == 1 {
			close(started)
			<-release
			return Result{}, errors.New("down")
		}
		return Result{Body: []byte("ok"), ETag: "e"}, nil
	}
	s.Read(context.Background(), "k", 0, false, false, fetch)
	<-started
	s.Read(context.Background(), "k", 0, true, true, fetch)
	close(release)
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n.Load() < 2 || string(s.Peek("k").Body) != "ok" {
		t.Fatalf("fetches %d body %q", n.Load(), s.Peek("k").Body)
	}
}

func TestEmptyETagClearsValidator(t *testing.T) {
	mem := NewMem()
	_ = mem.Save("k", []byte("old"), time.Now().Add(-time.Hour), "e1")
	s := New(mem, Options{Lanes: 1})
	t.Cleanup(s.Close)
	s.Read(context.Background(), "k", 0, true, true, func(context.Context, string) (Result, error) {
		return Result{Body: []byte("new"), ETag: ""}, nil
	})
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, _, etag, _, _ := mem.Load("k")
	if etag != "" || string(s.Peek("k").Body) != "new" {
		t.Fatalf("etag %q body %q", etag, s.Peek("k").Body)
	}
}

func TestEmptyBodyDoesNotHideStoredIssue(t *testing.T) {
	mem := NewMem()
	_ = mem.Save("k", []byte("kept"), time.Now().Add(-time.Hour), "e")
	s := New(mem, Options{Lanes: 1})
	t.Cleanup(s.Close)
	s.Read(context.Background(), "k", 0, true, true, func(context.Context, string) (Result, error) {
		return Result{Body: nil, ETag: "e2"}, nil
	})
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	body, _, _, _, _ := mem.Load("k")
	if string(s.Peek("k").Body) != "kept" || string(body) != "kept" {
		t.Fatalf("mem %q disk %q", s.Peek("k").Body, body)
	}
}

func TestReloadFromStore(t *testing.T) {
	mem := NewMem()
	first := New(mem, Options{Lanes: 2})
	first.Read(context.Background(), "k", 0, true, true, func(context.Context, string) (Result, error) {
		return Result{Body: []byte("saved"), ETag: "e"}, nil
	})
	if err := first.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	first.Close()
	second := New(mem, Options{Lanes: 2})
	t.Cleanup(second.Close)
	got := second.Peek("k")
	if string(got.Body) != "saved" || got.ETag != "e" {
		t.Fatalf("%+v", got)
	}
}

type batchPreloadMem struct {
	Mem
	batchCalls atomic.Int32
	loadCalls  atomic.Int32
}

func (m *batchPreloadMem) Load(key string) ([]byte, time.Time, string, bool, error) {
	m.loadCalls.Add(1)
	return m.Mem.Load(key)
}

func (m *batchPreloadMem) SaveBatch(entries []StoredEntry) error {
	m.batchCalls.Add(1)
	for _, it := range entries {
		if err := m.Mem.Save(it.Key, it.Body, it.Fetched, it.ETag); err != nil {
			return err
		}
	}
	return nil
}

func (m *batchPreloadMem) LoadAll(limit int) ([]StoredEntry, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]StoredEntry, 0, len(m.m))
	for k, r := range m.m {
		out = append(out, StoredEntry{
			Key:     k,
			Body:    append([]byte(nil), r.body...),
			Fetched: r.fetched,
			ETag:    r.etag,
		})
	}
	return out, true, nil
}

func TestSeedBatchAndPreload(t *testing.T) {
	st := &batchPreloadMem{Mem: *NewMem()}
	s := New(st, Options{Lanes: 2})
	t.Cleanup(s.Close)

	s.SeedBatch([]StoredEntry{
		{Key: "issue:A", Body: []byte("a")},
		{Key: "issue:B", Body: []byte("b")},
	})
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st.batchCalls.Load() != 1 {
		t.Fatalf("batchCalls %d, want 1", st.batchCalls.Load())
	}
	if !s.Has("issue:A") || !s.Has("issue:B") || s.Has("issue:MISSING") {
		t.Fatal("Has mismatch")
	}

	// Preload on a fresh Shelf should avoid any per-key Load calls.
	st.loadCalls.Store(0)
	s2 := New(st, Options{Lanes: 2})
	t.Cleanup(s2.Close)
	if string(s2.Peek("issue:A").Body) != "a" || len(s2.Peek("issue:NOPE").Body) != 0 {
		t.Fatal("preload peek mismatch")
	}
	if st.loadCalls.Load() != 0 {
		t.Fatalf("loadCalls %d, want 0 after complete preload", st.loadCalls.Load())
	}
}

func TestFastReadAndPrefetch(t *testing.T) {
	s := New(NewMem(), Options{Lanes: 2})
	t.Cleanup(s.Close)
	if _, ok := s.FastRead("k", time.Minute); ok {
		t.Fatal("expected miss on empty shelf")
	}
	var hits atomic.Int32
	fetch := func(context.Context, string) (Result, error) {
		hits.Add(1)
		return Result{Body: []byte("v"), ETag: "e"}, nil
	}
	s.Prefetch(context.Background(), "k", time.Minute, fetch)
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	e, ok := s.FastRead("k", time.Minute)
	if !ok || string(e.Body) != "v" || !e.Fresh {
		t.Fatalf("FastRead %+v ok %v", e, ok)
	}
	if s.NeedsPrefetch("k", time.Minute) {
		t.Fatal("fresh key should not need prefetch")
	}
	s.Prefetch(context.Background(), "k", time.Minute, fetch)
	if err := s.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d, want 1", hits.Load())
	}
}
