// Package catalog is the issue index the command palette searches.
// It is filled from pages the shelf already fetched, so a search of what
// you have opened never waits on the network.
package catalog

import (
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

// Save persists items that changed. A nil save keeps them in memory only.
type Save func(items []Item) error

// Catalog is the in-memory index.
type Catalog struct {
	mu    sync.Mutex
	items map[string]Item
	save  Save
}

// New returns a catalog containing items.
func New(items []Item, save Save) *Catalog {
	c := &Catalog{items: map[string]Item{}, save: save}
	for _, it := range items {
		if it.Key != "" {
			c.items[it.Key] = it
		}
	}
	return c
}

// All returns every indexed issue, newest first.
func (c *Catalog) All() []Item {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Item, 0, len(c.items))
	for _, it := range c.items {
		out = append(out, it)
	}
	for i := 1; i < len(out); i++ {
		j := i
		for j > 0 && newer(out[j], out[j-1]) {
			out[j], out[j-1] = out[j-1], out[j]
			j--
		}
	}
	return out
}

func newer(a, b Item) bool {
	if !a.Updated.Equal(b.Updated) {
		return a.Updated.After(b.Updated)
	}
	return a.Key < b.Key
}

// Len reports how many issues are indexed.
func (c *Catalog) Len() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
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
		it := Item{
			Key: iss.Key, Summary: iss.Summary, Status: iss.Status, Category: iss.StatusCategory,
			Project: iss.ProjectKey, Type: iss.Type, Assignee: iss.Assignee, Updated: iss.Updated,
		}
		if c.items[iss.Key] == it {
			continue
		}
		c.items[iss.Key] = it
		changed = append(changed, it)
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
	c.mu.Lock()
	defer c.mu.Unlock()
	q := strings.TrimSpace(query)
	var all []scored
	for _, it := range c.items {
		s := 1
		if q != "" {
			s = score(it, q)
			if s == 0 {
				continue
			}
		}
		all = append(all, scored{it, s})
	}
	// Insertion sort: the index stays small (the issues this person has seen).
	for i := 1; i < len(all); i++ {
		j := i
		for j > 0 && less(all[j], all[j-1]) {
			all[j], all[j-1] = all[j-1], all[j]
			j--
		}
	}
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

func score(it Item, q string) int {
	ql := strings.ToLower(q)
	key := strings.ToLower(it.Key)
	sum := strings.ToLower(it.Summary)
	switch {
	case key == ql:
		return 1000
	case strings.HasPrefix(key, ql):
		return 800
	case strings.Contains(key, ql):
		return 700
	case strings.Contains(sum, ql):
		return 500
	case strings.Contains(strings.ToLower(it.Assignee), ql):
		return 400
	case Fuzzy(sum+" "+key, ql):
		return 200
	default:
		return 0
	}
}

// Fuzzy reports whether every letter of q appears in s, in order.
func Fuzzy(s, q string) bool {
	s, q = strings.ToLower(s), strings.ToLower(q)
	if q == "" {
		return true
	}
	i := 0
	for _, r := range s {
		if i < len(q) && byte(r) < 128 && byte(r) == q[i] {
			i++
		}
	}
	return i == len(q)
}
