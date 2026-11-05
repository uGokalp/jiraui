package catalog

import (
	"testing"
	"time"

	"kite/internal/jira"
)

func TestSearchRanksKeyAboveSummary(t *testing.T) {
	c := New(nil, nil)
	c.Upsert([]jira.Issue{
		{Key: "PLAT-12", Summary: "Export the ledger", Updated: time.Unix(10, 0)},
		{Key: "BILL-2", Summary: "PLAT follow-up", Updated: time.Unix(20, 0)},
		{Key: "PLAT-9", Summary: "Avatar initials", Updated: time.Unix(5, 0)},
	})
	got := c.Search("plat-1", 5)
	if len(got) == 0 || got[0].Key != "PLAT-12" {
		t.Fatalf("%v", got)
	}
	fuzzy := c.Search("ldgr", 5)
	if len(fuzzy) != 1 || fuzzy[0].Key != "PLAT-12" {
		t.Fatalf("fuzzy %v", fuzzy)
	}
	recent := c.Search("", 2)
	if len(recent) != 2 || recent[0].Key != "BILL-2" {
		t.Fatalf("recent %v", recent)
	}
}

func TestUpsertSkipsUnchanged(t *testing.T) {
	n := 0
	c := New(nil, func(items []Item) error {
		n += len(items)
		return nil
	})
	iss := []jira.Issue{{Key: "PLAT-1", Summary: "A", Updated: time.Unix(1, 0)}}
	c.Upsert(iss)
	c.Upsert(iss)
	if n != 1 {
		t.Fatalf("saves %d", n)
	}
	if c.Len() != 1 {
		t.Fatal(c.Len())
	}
}
