// Package catalog is the issue index the command palette searches.
// It is filled from pages the shelf already fetched, so a search of what
// you have opened never waits on the network.
package catalog

import (
	"slices"
	"strings"
	"sync"
	"time"

	"kite/internal/jira"
)

// Item is one issue, as much of it as a palette row needs.
type Item struct {
	Key      string
	Summary  string
	Status   string
	Category string
	Project  string
	Type     string
	Assignee string
	Updated  time.Time
}

type indexed struct {
	item         Item
	keyLow       string
	sumLow       string
	assigneeLow  string
	keyMask      uint64
	sumMask      uint64
	assigneeMask uint64
	allMask      uint64
}

func charBit(c byte) uint64 {
	switch {
	case c >= 'a' && c <= 'z':
		return 1 << uint(c-'a')
	case c >= '0' && c <= '9':
		return 1 << uint(26+c-'0')
	case c == '-':
		return 1 << 36
	case c == '_':
		return 1 << 37
	case c == ' ':
		return 1 << 38
	case c == '.':
		return 1 << 39
	case c == '/':
		return 1 << 40
	default:
		return 0
	}
}

func stringMask(s string) uint64 {
	var m uint64
	for i := 0; i < len(s); i++ {
		m |= charBit(s[i])
	}
	return m
}

func makeIndexed(it Item) indexed {
	kl := strings.ToLower(it.Key)
	sl := strings.ToLower(it.Summary)
	al := strings.ToLower(it.Assignee)
	km := stringMask(kl)
	sm := stringMask(sl)
	am := stringMask(al)
	return indexed{
		item:         it,
		keyLow:       kl,
		sumLow:       sl,
		assigneeLow:  al,
		keyMask:      km,
		sumMask:      sm,
		assigneeMask: am,
		allMask:      km | sm | am | charBit(' '),
	}
}

// Save persists items that changed. A nil save keeps them in memory only.
type Save func(items []Item) error

// Catalog is the in-memory index.
type Catalog struct {
	mu      sync.RWMutex
	byKey   map[string]int
	entries []indexed // kept newest-first when !dirty
	sorted  []Item    // materialized view of entries, kept newest-first when !dirty
	dirty   bool
	version uint64
	save    Save
}

// New returns a catalog containing items.
func New(items []Item, save Save) *Catalog {
	c := &Catalog{
		byKey:   make(map[string]int, len(items)),
		entries: make([]indexed, 0, len(items)),
		save:    save,
	}
	for _, it := range items {
		if it.Key == "" {
			continue
		}
		if idx, ok := c.byKey[it.Key]; ok {
			c.entries[idx] = makeIndexed(it)
		} else {
			c.byKey[it.Key] = len(c.entries)
			c.entries = append(c.entries, makeIndexed(it))
		}
	}
	if len(c.entries) > 0 {
		c.dirty = true
	}
	return c
}

// Version increments each time Upsert changes the catalog.
func (c *Catalog) Version() uint64 {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	v := c.version
	c.mu.RUnlock()
	return v
}

// All returns every indexed issue, newest first. Callers must not mutate
// the returned slice.
func (c *Catalog) All() []Item {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	if !c.dirty {
		out := c.sorted
		c.mu.RUnlock()
		return out
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	c.ensureSortedLocked()
	return c.sorted
}

func (c *Catalog) ensureSortedLocked() {
	if !c.dirty {
		return
	}
	slices.SortFunc(c.entries, func(a, b indexed) int {
		return compareNewer(a.item, b.item)
	})
	out := make([]Item, len(c.entries))
	for i := range c.entries {
		c.byKey[c.entries[i].item.Key] = i
		out[i] = c.entries[i].item
	}
	c.sorted = out
	c.dirty = false
}

func compareNewer(a, b Item) int {
	if !a.Updated.Equal(b.Updated) {
		if a.Updated.After(b.Updated) {
			return -1
		}
		return 1
	}
	return strings.Compare(a.Key, b.Key)
}

// Get is the indexed issue with key, if there is one.
func (c *Catalog) Get(key string) (Item, bool) {
	if c == nil {
		return Item{}, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	i, ok := c.byKey[key]
	if !ok {
		return Item{}, false
	}
	return c.entries[i].item, true
}

// Len reports how many issues are indexed.
func (c *Catalog) Len() int {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	n := len(c.entries)
	c.mu.RUnlock()
	return n
}

// ItemOf is the index row of an issue.
func ItemOf(iss jira.Issue) Item {
	return Item{
		Key: iss.Key, Summary: iss.Summary, Status: iss.Status, Category: iss.StatusCategory,
		Project: iss.ProjectKey, Type: iss.Type, Assignee: iss.Assignee, Updated: iss.Updated,
	}
}

// Upsert merges issues into the index and saves the ones that changed.
func (c *Catalog) Upsert(issues []jira.Issue) {
	if c == nil || len(issues) == 0 {
		return
	}
	var changed []Item
	c.mu.Lock()
	for _, iss := range issues {
		if iss.Key == "" {
			continue
		}
		it := ItemOf(iss)
		if idx, ok := c.byKey[iss.Key]; ok {
			if c.entries[idx].item == it {
				continue
			}
			c.entries[idx] = makeIndexed(it)
		} else {
			c.byKey[iss.Key] = len(c.entries)
			c.entries = append(c.entries, makeIndexed(it))
		}
		changed = append(changed, it)
	}
	if len(changed) > 0 {
		c.dirty = true
		c.version++
	}
	save := c.save
	c.mu.Unlock()

	if save != nil && len(changed) > 0 {
		_ = save(changed)
	}
}

type scored struct {
	it    Item
	score int
}

// Search returns the best matches, highest score first. An empty query
// returns the most recently updated issues.
func (c *Catalog) Search(query string, limit int) []Item {
	if c == nil || limit <= 0 {
		return nil
	}
	q := strings.TrimSpace(query)
	if q == "" {
		all := c.All()
		if len(all) > limit {
			all = all[:limit]
		}
		out := make([]Item, len(all))
		copy(out, all)
		return out
	}

	ql := strings.ToLower(q)
	qmask := stringMask(ql)

	// Ensure entries are sorted newest-first so ties break in scan order
	// and lower-tier scoring can be skipped once the top-K buffer is full.
	c.mu.RLock()
	dirty := c.dirty
	c.mu.RUnlock()
	if dirty {
		c.mu.Lock()
		c.ensureSortedLocked()
		c.mu.Unlock()
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	if limit <= 32 {
		top := make([]scored, 0, limit)
		minScore := 0
		for i := range c.entries {
			e := &c.entries[i]
			if e.allMask&qmask != qmask {
				continue
			}
			s := scoreIndexedMin(e, ql, qmask, minScore)
			if s <= minScore {
				continue
			}
			cand := scored{it: e.item, score: s}
			if len(top) < limit {
				top = append(top, cand)
			} else {
				top[limit-1] = cand
			}
			for j := len(top) - 1; j > 0 && less(top[j], top[j-1]); j-- {
				top[j], top[j-1] = top[j-1], top[j]
			}
			if len(top) == limit {
				// Entries are scanned newest-first, so a later entry with the
				// same score can never beat top[limit-1].
				minScore = top[limit-1].score
				if minScore == 1000 {
					break
				}
			}
		}
		out := make([]Item, len(top))
		for i := range top {
			out[i] = top[i].it
		}
		return out
	}

	var all []scored
	for i := range c.entries {
		e := &c.entries[i]
		if e.allMask&qmask != qmask {
			continue
		}
		s := scoreIndexedMin(e, ql, qmask, 0)
		if s == 0 {
			continue
		}
		all = append(all, scored{e.item, s})
	}
	slices.SortFunc(all, func(a, b scored) int {
		if less(a, b) {
			return -1
		}
		if less(b, a) {
			return 1
		}
		return 0
	})
	if len(all) > limit {
		all = all[:limit]
	}
	out := make([]Item, len(all))
	for i := range all {
		out[i] = all[i].it
	}
	return out
}

func less(a, b scored) bool {
	if a.score != b.score {
		return a.score > b.score
	}
	if !a.it.Updated.Equal(b.it.Updated) {
		return a.it.Updated.After(b.it.Updated)
	}
	return a.it.Key < b.it.Key
}

func scoreIndexedMin(e *indexed, ql string, qmask uint64, minScore int) int {
	if e.keyMask&qmask == qmask {
		if e.keyLow == ql {
			return 1000
		}
		if minScore < 800 && strings.HasPrefix(e.keyLow, ql) {
			return 800
		}
		if minScore < 700 && strings.Contains(e.keyLow, ql) {
			return 700
		}
	}
	if minScore >= 500 {
		return 0
	}
	if e.sumMask&qmask == qmask && strings.Contains(e.sumLow, ql) {
		return 500
	}
	if minScore >= 400 {
		return 0
	}
	if e.assigneeMask&qmask == qmask && strings.Contains(e.assigneeLow, ql) {
		return 400
	}
	if minScore >= 200 {
		return 0
	}
	if fuzzyTwoLower(e.sumLow, e.keyLow, ql) {
		return 200
	}
	return 0
}

func fuzzyTwoLower(a, b, ql string) bool {
	if len(ql) == 0 {
		return true
	}
	i := 0
	target := ql[0]
	for j := 0; j < len(a); j++ {
		if a[j] == target && a[j] < 128 {
			i++
			if i == len(ql) {
				return true
			}
			target = ql[i]
		}
	}
	if target == ' ' {
		i++
		if i == len(ql) {
			return true
		}
		target = ql[i]
	}
	for j := 0; j < len(b); j++ {
		if b[j] == target && b[j] < 128 {
			i++
			if i == len(ql) {
				return true
			}
			target = ql[i]
		}
	}
	return false
}

// Fuzzy reports whether every letter of q appears in s, in order.
func Fuzzy(s, q string) bool {
	if q == "" {
		return true
	}
	i := 0
	for j := 0; j < len(s); j++ {
		c := s[j]
		if c >= 128 {
			continue
		}
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		qc := q[i]
		if qc >= 'A' && qc <= 'Z' {
			qc += 'a' - 'A'
		}
		if c == qc {
			i++
			if i == len(q) {
				return true
			}
		}
	}
	return i == len(q)
}
