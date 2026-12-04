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

const (
	defaultBackoff = 6 * time.Second
	preloadLimit   = 2000
)

// Store is where entries survive a restart. Load reports ok false when
// the key has never been saved.
type Store interface {
	Load(key string) (body []byte, fetched time.Time, etag string, ok bool, err error)
	Save(key string, body []byte, fetched time.Time, etag string) error
}

// StoredEntry is one persisted cache record.
type StoredEntry struct {
	Key     string
	Body    []byte
	Fetched time.Time
	ETag    string
}

// BatchStore is an optional Store capability that saves multiple entries
// in a single transaction.
type BatchStore interface {
	SaveBatch(entries []StoredEntry) error
}

// PreloadStore is an optional Store capability that loads cached entries
// in one query at startup.
type PreloadStore interface {
	LoadAll(limit int) (entries []StoredEntry, complete bool, err error)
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
// Body is read-only; callers must not mutate it.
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

	mu        sync.RWMutex
	mem       map[string]*record
	missed    map[string]bool
	allLoaded bool
	inflight  map[string]*flight
	again     map[string]bool
	flushing  int
	flushDone chan struct{}
	closed    bool
	root      context.Context
	cancel    context.CancelFunc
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
	s := &Shelf{
		store:    store,
		now:      opt.Now,
		backoff:  opt.Backoff,
		onUp:     opt.OnUpdate,
		gate:     newGate(opt.Lanes),
		mem:      map[string]*record{},
		missed:   map[string]bool{},
		inflight: map[string]*flight{},
		again:    map[string]bool{},
		root:     ctx,
		cancel:   cancel,
	}
	if ps, ok := store.(PreloadStore); ok {
		if entries, complete, err := ps.LoadAll(preloadLimit); err == nil {
			for _, it := range entries {
				rev := 0
				if len(it.Body) > 0 {
					rev = 1
				}
				s.mem[it.Key] = &record{
					body:    it.Body,
					etag:    it.ETag,
					fetched: it.Fetched,
					rev:     rev,
				}
			}
			s.allLoaded = complete
		}
	}
	return s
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
	now := s.now()

	if !force {
		s.mu.RLock()
		if rec := s.mem[key]; rec != nil {
			if _, busy := s.inflight[key]; busy {
				e := entryOf(key, rec, now, freshFor)
				e.Refreshing = true
				s.mu.RUnlock()
				return e
			}
			fresh := len(rec.body) > 0 && !rec.fetched.IsZero() && now.Sub(rec.fetched) < freshFor
			inBackoff := rec.err != nil && now.Sub(rec.tried) < s.backoff
			if fresh || inBackoff {
				e := entryOf(key, rec, now, freshFor)
				s.mu.RUnlock()
				return e
			}
		}
		s.mu.RUnlock()
	}

	s.ensureLoaded(key)

	s.mu.Lock()
	defer s.mu.Unlock()
	live := s.mem[key]
	if _, busy := s.inflight[key]; busy {
		if force {
			s.again[key] = true
		}
		var e Entry
		if live != nil {
			e = entryOf(key, live, now, freshFor)
		} else {
			e = Entry{Key: key}
		}
		e.Refreshing = true
		return e
	}
	stale := force || live == nil || len(live.body) == 0 || live.fetched.IsZero() || now.Sub(live.fetched) >= freshFor
	if !stale {
		return entryOf(key, live, now, freshFor)
	}
	if !force && live != nil && live.err != nil && now.Sub(live.tried) < s.backoff {
		return entryOf(key, live, now, freshFor)
	}
	if s.root.Err() != nil || ctx.Err() != nil {
		if live != nil {
			return entryOf(key, live, now, freshFor)
		}
		return Entry{Key: key}
	}
	if live == nil {
		live = &record{}
		s.mem[key] = live
		delete(s.missed, key)
	}
	live.tried = now
	f := &flight{done: make(chan struct{}), foreground: foreground}
	s.inflight[key] = f
	etag := live.etag
	e := entryOf(key, live, now, freshFor)
	e.Refreshing = true
	go s.run(ctx, key, etag, f, fetch)
	return e
}

// FastRead returns the cached entry without allocating a fetch closure
// when the key is already fresh, in flight, or within its error backoff.
func (s *Shelf) FastRead(key string, freshFor time.Duration) (Entry, bool) {
	now := s.now()
	s.mu.RLock()
	rec := s.mem[key]
	if rec == nil {
		s.mu.RUnlock()
		return Entry{}, false
	}
	if _, busy := s.inflight[key]; busy {
		e := entryOf(key, rec, now, freshFor)
		e.Refreshing = true
		s.mu.RUnlock()
		return e, true
	}
	if (len(rec.body) > 0 && !rec.fetched.IsZero() && now.Sub(rec.fetched) < freshFor) ||
		(rec.err != nil && now.Sub(rec.tried) < s.backoff) {
		e := entryOf(key, rec, now, freshFor)
		s.mu.RUnlock()
		return e, true
	}
	s.mu.RUnlock()
	return Entry{}, false
}

// NeedsPrefetch reports whether key is missing or stale and not already in flight.
func (s *Shelf) NeedsPrefetch(key string, freshFor time.Duration) bool {
	now := s.now()
	s.mu.RLock()
	rec := s.mem[key]
	if rec != nil {
		if _, busy := s.inflight[key]; busy {
			s.mu.RUnlock()
			return false
		}
		if (len(rec.body) > 0 && !rec.fetched.IsZero() && now.Sub(rec.fetched) < freshFor) ||
			(rec.err != nil && now.Sub(rec.tried) < s.backoff) {
			s.mu.RUnlock()
			return false
		}
	}
	s.mu.RUnlock()
	return true
}

// Prefetch starts a background refresh for key only when it is missing or
// older than freshFor. Fresh or in-flight keys return immediately without
// taking a write lock.
func (s *Shelf) Prefetch(ctx context.Context, key string, freshFor time.Duration, fetch Fetch) {
	if !s.NeedsPrefetch(key, freshFor) {
		return
	}
	s.Read(ctx, key, freshFor, false, false, fetch)
}

// Peek returns whatever is stored and does not fetch.
func (s *Shelf) Peek(key string) Entry {
	s.mu.RLock()
	if rec := s.mem[key]; rec != nil {
		e := entryOf(key, rec, s.now(), time.Hour)
		s.mu.RUnlock()
		return e
	}
	if s.allLoaded || s.missed[key] {
		s.mu.RUnlock()
		return Entry{Key: key}
	}
	s.mu.RUnlock()

	s.ensureLoaded(key)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if rec := s.mem[key]; rec != nil {
		return entryOf(key, rec, s.now(), time.Hour)
	}
	return Entry{Key: key}
}

// Has reports whether key already has a non-empty cached body.
func (s *Shelf) Has(key string) bool {
	s.mu.RLock()
	if rec := s.mem[key]; rec != nil {
		ok := len(rec.body) > 0
		s.mu.RUnlock()
		return ok
	}
	if s.allLoaded || s.missed[key] {
		s.mu.RUnlock()
		return false
	}
	s.mu.RUnlock()

	s.ensureLoaded(key)
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.mem[key]
	return rec != nil && len(rec.body) > 0
}

// Seed stores body when the key has no body yet, with no fetch time, so
// the next read shows it and still refreshes. List rows use this to open
// an issue before its own request returns.
func (s *Shelf) Seed(key string, body []byte) {
	if len(body) == 0 {
		return
	}
	s.ensureLoaded(key)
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
	delete(s.missed, key)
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

// SeedBatch stores any entries whose keys do not yet have a body and
// flushes them to the backing store in one batched background write.
func (s *Shelf) SeedBatch(entries []StoredEntry) {
	if len(entries) == 0 {
		return
	}
	s.mu.RLock()
	needLoad := !s.allLoaded && s.store != nil
	var toCheck []StoredEntry
	for _, it := range entries {
		if it.Key == "" || len(it.Body) == 0 {
			continue
		}
		if rec := s.mem[it.Key]; rec != nil && len(rec.body) > 0 {
			continue
		}
		toCheck = append(toCheck, it)
	}
	s.mu.RUnlock()
	if len(toCheck) == 0 {
		return
	}
	if needLoad {
		for _, it := range toCheck {
			s.ensureLoaded(it.Key)
		}
	}

	s.mu.Lock()
	var keys []string
	for _, it := range toCheck {
		live := s.mem[it.Key]
		if live != nil && len(live.body) > 0 {
			continue
		}
		if live == nil {
			live = &record{}
			s.mem[it.Key] = live
		}
		delete(s.missed, it.Key)
		live.body = append([]byte(nil), it.Body...)
		live.etag = ""
		live.fetched = time.Time{}
		live.err = nil
		if live.rev == 0 {
			live.rev = 1
		}
		live.seq++
		keys = append(keys, it.Key)
	}
	if len(keys) == 0 {
		s.mu.Unlock()
		return
	}
	store := s.store
	if store == nil {
		s.mu.Unlock()
		return
	}
	if s.flushing == 0 {
		s.flushDone = make(chan struct{})
	}
	s.flushing++
	s.mu.Unlock()

	go func() {
		defer s.endFlush()
		s.flushBatch(keys)
	}()
}

func (s *Shelf) endFlush() {
	s.mu.Lock()
	s.flushing--
	if s.flushing == 0 && s.flushDone != nil {
		close(s.flushDone)
		s.flushDone = nil
	}
	s.mu.Unlock()
}

func (s *Shelf) flushBatch(keys []string) {
	type snapSeq struct {
		entry StoredEntry
		seq   int
	}
	s.mu.RLock()
	store := s.store
	if store == nil {
		s.mu.RUnlock()
		return
	}
	snaps := make([]snapSeq, 0, len(keys))
	batch := make([]StoredEntry, 0, len(keys))
	for _, key := range keys {
		rec := s.mem[key]
		if rec == nil || len(rec.body) == 0 {
			continue
		}
		se := StoredEntry{Key: key, Body: rec.body, Fetched: rec.fetched, ETag: rec.etag}
		snaps = append(snaps, snapSeq{entry: se, seq: rec.seq})
		batch = append(batch, se)
	}
	s.mu.RUnlock()
	if len(batch) == 0 {
		return
	}

	if bs, ok := store.(BatchStore); ok {
		_ = bs.SaveBatch(batch)
	} else {
		for _, se := range batch {
			_ = store.Save(se.Key, se.Body, se.Fetched, se.ETag)
		}
	}

	var staleKeys []string
	s.mu.RLock()
	for _, sn := range snaps {
		if rec := s.mem[sn.entry.Key]; rec != nil && rec.seq != sn.seq {
			staleKeys = append(staleKeys, sn.entry.Key)
		}
	}
	s.mu.RUnlock()
	for _, key := range staleKeys {
		s.flush(key)
	}
}

// Settle waits until no refresh or background save is running.
func (s *Shelf) Settle(ctx context.Context) error {
	for {
		s.mu.RLock()
		var ch <-chan struct{}
		for _, f := range s.inflight {
			ch = f.done
			break
		}
		if ch == nil && s.flushing > 0 {
			ch = s.flushDone
		}
		s.mu.RUnlock()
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
	s.mu.RLock()
	closed := s.closed
	fn := s.onUp
	s.mu.RUnlock()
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
	delete(s.missed, key)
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
		s.mu.RLock()
		rec := s.mem[key]
		if rec == nil || len(rec.body) == 0 {
			s.mu.RUnlock()
			return
		}
		body := rec.body
		fetched, etag, seq := rec.fetched, rec.etag, rec.seq
		store := s.store
		s.mu.RUnlock()
		if store != nil {
			_ = store.Save(key, body, fetched, etag)
		}
		s.mu.RLock()
		rec = s.mem[key]
		stale := rec != nil && rec.seq != seq
		s.mu.RUnlock()
		if !stale {
			return
		}
	}
}

func (s *Shelf) ensureLoaded(key string) {
	s.mu.RLock()
	if s.mem[key] != nil || s.allLoaded || s.missed[key] || s.store == nil {
		s.mu.RUnlock()
		return
	}
	store := s.store
	s.mu.RUnlock()

	body, fetched, etag, ok, err := store.Load(key)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mem[key] != nil {
		return
	}
	if !ok {
		s.missed[key] = true
		return
	}
	rev := 0
	if len(body) > 0 {
		rev = 1
	}
	s.mem[key] = &record{body: body, etag: etag, fetched: fetched, rev: rev}
	delete(s.missed, key)
}

func entryOf(key string, rec *record, now time.Time, freshFor time.Duration) Entry {
	return Entry{
		Key:       key,
		Body:      rec.body,
		ETag:      rec.etag,
		FetchedAt: rec.fetched,
		Rev:       rec.rev,
		Err:       rec.err,
		Fresh:     len(rec.body) > 0 && !rec.fetched.IsZero() && now.Sub(rec.fetched) < freshFor && rec.err == nil,
	}
}
