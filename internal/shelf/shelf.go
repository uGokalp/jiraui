// Package shelf is the local cache in front of a slow Jira site.
//
// A read returns whatever is already stored, then refreshes it when the
// copy is older than asked. Identical reads share one request. Background
// refreshes leave one lane free so the page on screen is not queued
// behind prefetch.
package shelf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const defaultBackoff = 6 * time.Second

// Store is where entries survive a restart. Load reports ok false when
// the key has never been saved.
type Store interface {
	Load(key string) (body []byte, fetched time.Time, etag string, ok bool, err error)
	Save(key string, body []byte, fetched time.Time, etag string) error
}

// Result is what a fetch brought back. NotModified keeps the stored body
// and only moves the clock, which is what a 304 from Jira means.
type Result struct {
	Body        []byte
	ETag        string
	NotModified bool
}

// Fetch loads one key. etag is the previous validator, empty when none.
type Fetch func(ctx context.Context, etag string) (Result, error)

// Entry is a stored response plus whether a refresh is in flight.
type Entry struct {
	Key        string
	Body       []byte
	ETag       string
	FetchedAt  time.Time
	Rev        int
	Fresh      bool
	Refreshing bool
	Err        error
}

// Options configure a shelf.
type Options struct {
	Lanes    int
	Backoff  time.Duration
	Now      func() time.Time
	OnUpdate func(key string, changed bool)
}

// Shelf caches fetch results.
type Shelf struct {
	store   Store
	now     func() time.Time
	backoff time.Duration
	onUp    func(string, bool)
	gate    *gate

	mu       sync.Mutex
	mem      map[string]*record
	inflight map[string]*flight
	again    map[string]bool
	closed   bool
	root     context.Context
	cancel   context.CancelFunc
}

type record struct {
	body    []byte
	etag    string
	fetched time.Time
	rev     int
	seq     int
	err     error
	tried   time.Time
}

type flight struct {
	done       chan struct{}
	foreground bool
}

// New returns a shelf. store may be nil, in which case nothing is kept
// past the process.
func New(store Store, opt Options) *Shelf {
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.Backoff <= 0 {
		opt.Backoff = defaultBackoff
	}
	if opt.Lanes < 1 {
		opt.Lanes = 4
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Shelf{
		store:    store,
		now:      opt.Now,
		backoff:  opt.Backoff,
		onUp:     opt.OnUpdate,
		gate:     newGate(opt.Lanes),
		mem:      map[string]*record{},
		inflight: map[string]*flight{},
		again:    map[string]bool{},
		root:     ctx,
		cancel:   cancel,
	}
}

// SetLanes changes how many requests may run at once. A lane already in
// use finishes; the new limit applies to the next ones.
func (s *Shelf) SetLanes(n int) { s.gate.set(n) }

// Close cancels refreshes still running. Saves already in flight finish
// and write the newest body, not a copy captured earlier.
func (s *Shelf) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.cancel()
}

// Read returns the stored body and starts a refresh when it is missing,
// older than freshFor, or force is set. It does not wait for the network.
func (s *Shelf) Read(ctx context.Context, key string, freshFor time.Duration, force, foreground bool, fetch Fetch) Entry {
	if ctx == nil {
		ctx = context.Background()
	}
	snap, ok := s.snapshot(key)
	now := s.now()
	e := entryOf(key, snap, ok, now, freshFor)

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, busy := s.inflight[key]; busy {
		if force {
			s.again[key] = true
		}
		e.Refreshing = true
		return e
	}
	live := s.mem[key]
	stale := force || live == nil || len(live.body) == 0 || live.fetched.IsZero() || now.Sub(live.fetched) >= freshFor
	if !stale {
		return entryOf(key, *live, true, now, freshFor)
	}
	if !force && live != nil && live.err != nil && now.Sub(live.tried) < s.backoff {
		return entryOf(key, *live, true, now, freshFor)
	}
	if s.root.Err() != nil || ctx.Err() != nil {
		return e
	}
	if live == nil {
		live = &record{}
		s.mem[key] = live
	}
	live.tried = now
	f := &flight{done: make(chan struct{}), foreground: foreground}
	s.inflight[key] = f
	etag := live.etag
	e = entryOf(key, *live, true, now, freshFor)
	e.Refreshing = true
	go s.run(ctx, key, etag, f, fetch)
	return e
}

// Peek returns whatever is stored and does not fetch.
func (s *Shelf) Peek(key string) Entry {
	snap, ok := s.snapshot(key)
	if !ok {
		return Entry{Key: key}
	}
	return entryOf(key, snap, true, s.now(), time.Hour)
}

// Seed stores body when the key has no body yet, with no fetch time, so
// the next read shows it and still refreshes. List rows use this to open
// an issue before its own request returns.
func (s *Shelf) Seed(key string, body []byte) {
	if len(body) == 0 {
		return
	}
	if snap, ok := s.snapshot(key); ok && len(snap.body) > 0 {
		return
	}
	s.mu.Lock()
	live := s.mem[key]
	if live != nil && len(live.body) > 0 {
		s.mu.Unlock()
		return
	}
	if live == nil {
		live = &record{}
		s.mem[key] = live
	}
	live.body = append([]byte(nil), body...)
	live.etag = ""
	live.fetched = time.Time{}
	live.err = nil
	if live.rev == 0 {
		live.rev = 1
	}
	live.seq++
	s.mu.Unlock()
	s.flush(key)
	s.notify(key, true)
}

// Settle waits until no refresh is running.
func (s *Shelf) Settle(ctx context.Context) error {
	for {
		s.mu.Lock()
		var ch <-chan struct{}
		for _, f := range s.inflight {
			ch = f.done
			break
		}
		s.mu.Unlock()
		if ch == nil {
			return nil
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s *Shelf) run(caller context.Context, key, etag string, f *flight, fetch Fetch) {
	ctx, cancel := context.WithTimeout(s.root, 50*time.Second)
	stop := context.AfterFunc(caller, cancel)
	defer stop()
	defer cancel()
	defer close(f.done)
	defer func() {
		if r := recover(); r != nil {
			s.finish(key, Result{}, fmt.Errorf("fetch panicked: %v", r))
			s.flush(key)
		}
	}()

	var err error
	if err = s.gate.acquire(ctx, f.foreground); err != nil {
		s.finish(key, Result{}, err)
		s.after(key, f, fetch, err, false)
		return
	}
	defer s.gate.release(f.foreground)
	res, err := fetch(ctx, etag)
	changed := s.finish(key, res, err)
	s.flush(key)
	s.after(key, f, fetch, err, changed)
}

func (s *Shelf) after(key string, f *flight, fetch Fetch, err error, changed bool) {
	s.mu.Lock()
	retry := s.again[key] && err != nil
	delete(s.again, key)
	closed := s.closed
	s.mu.Unlock()
	if !closed {
		s.notify(key, changed)
	}
	if retry && !closed {
		s.Read(context.Background(), key, 0, true, f.foreground, fetch)
	}
}

func (s *Shelf) notify(key string, changed bool) {
	s.mu.Lock()
	closed := s.closed
	fn := s.onUp
	s.mu.Unlock()
	if closed || fn == nil {
		return
	}
	fn(key, changed)
}

func (s *Shelf) finish(key string, res Result, err error) bool {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.inflight, key)
	rec := s.mem[key]
	if rec == nil {
		rec = &record{}
		s.mem[key] = rec
	}
	if err != nil {
		rec.err = err
		if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			rec.tried = now
		} else {
			rec.tried = time.Time{}
		}
		rec.seq++
		return false
	}
	if res.NotModified {
		if rec.fetched.IsZero() {
			rec.etag = ""
			rec.err = nil
			rec.seq++
			return true
		}
		rec.fetched = now
		rec.err = nil
		if res.ETag != "" {
			rec.etag = res.ETag
		}
		rec.seq++
		return false
	}
	if len(res.Body) == 0 && len(rec.body) > 0 {
		rec.fetched = now
		rec.err = nil
		rec.etag = res.ETag
		rec.seq++
		return false
	}
	same := bytes.Equal(rec.body, res.Body)
	if !same {
		rec.body = append([]byte(nil), res.Body...)
		rec.rev++
		if rec.rev == 0 {
			rec.rev = 1
		}
	}
	rec.etag = res.ETag
	rec.fetched = now
	rec.err = nil
	rec.seq++
	return !same
}

// flush writes the newest body for key. A save that was holding an older
// copy sees the sequence move and writes again, so it cannot be the last
// thing on disk.
func (s *Shelf) flush(key string) {
	for {
		s.mu.Lock()
		rec := s.mem[key]
		if rec == nil || len(rec.body) == 0 {
			s.mu.Unlock()
			return
		}
		body := append([]byte(nil), rec.body...)
		fetched, etag, seq := rec.fetched, rec.etag, rec.seq
		store := s.store
		s.mu.Unlock()
		if store != nil {
			_ = store.Save(key, body, fetched, etag)
		}
		s.mu.Lock()
		rec = s.mem[key]
		stale := rec != nil && rec.seq != seq
		s.mu.Unlock()
		if !stale {
			return
		}
	}
}

func (s *Shelf) snapshot(key string) (record, bool) {
	s.mu.Lock()
	if rec := s.mem[key]; rec != nil {
		cp := copyRec(rec)
		s.mu.Unlock()
		return cp, true
	}
	s.mu.Unlock()
	if s.store == nil {
		return record{}, false
	}
	body, fetched, etag, ok, err := s.store.Load(key)
	if err != nil || !ok {
		return record{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec := s.mem[key]; rec != nil {
		return copyRec(rec), true
	}
	rev := 0
	if len(body) > 0 {
		rev = 1
	}
	rec := &record{body: body, etag: etag, fetched: fetched, rev: rev}
	s.mem[key] = rec
	return copyRec(rec), true
}

func copyRec(rec *record) record {
	cp := *rec
	cp.body = append([]byte(nil), rec.body...)
	return cp
}

func entryOf(key string, rec record, ok bool, now time.Time, freshFor time.Duration) Entry {
	if !ok {
		return Entry{Key: key}
	}
	return Entry{
		Key:       key,
		Body:      append([]byte(nil), rec.body...),
		ETag:      rec.etag,
		FetchedAt: rec.fetched,
		Rev:       rec.rev,
		Err:       rec.err,
		Fresh:     len(rec.body) > 0 && !rec.fetched.IsZero() && now.Sub(rec.fetched) < freshFor && rec.err == nil,
	}
}
