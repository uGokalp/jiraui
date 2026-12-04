package local

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"kite/internal/catalog"
	"kite/internal/shelf"
)

func TestRoundTrip(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "kite.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	when := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	if err := db.Save("issue:PLAT-1", []byte("body"), when, "e"); err != nil {
		t.Fatal(err)
	}
	body, fetched, etag, ok, err := db.Load("issue:PLAT-1")
	if err != nil || !ok || string(body) != "body" || etag != "e" || !fetched.Equal(when) {
		t.Fatalf("%q %v %q ok %v err %v", body, fetched, etag, ok, err)
	}
	_, _, _, ok, err = db.Load("missing")
	if err != nil || ok {
		t.Fatalf("missing ok %v err %v", ok, err)
	}
	if err := db.SaveIssues([]catalog.Item{{
		Key: "PLAT-1", Summary: "Hello", Status: "To Do", Category: "new",
		Project: "PLAT", Type: "Story", Assignee: "Mira", Updated: when,
	}}); err != nil {
		t.Fatal(err)
	}
	items, err := db.Issues()
	if err != nil || len(items) != 1 || items[0].Summary != "Hello" || !items[0].Updated.Equal(when) {
		t.Fatalf("%v %v", items, err)
	}
}

func TestSaveBatchAndLoadAll(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "batch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	when := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	entries := make([]shelf.StoredEntry, 150)
	issues := make([]catalog.Item, 150)
	for i := range entries {
		k := fmt.Sprintf("PLAT-%d", i+1)
		entries[i] = shelf.StoredEntry{
			Key:     "issue:" + k,
			Body:    []byte(`{"key":"` + k + `"}`),
			ETag:    fmt.Sprintf("e%d", i),
			Fetched: when.Add(time.Duration(i) * time.Second),
		}
		issues[i] = catalog.Item{
			Key: k, Summary: "Issue " + k, Status: "To Do", Category: "new",
			Project: "PLAT", Type: "Task", Assignee: "mchen", Updated: when,
		}
	}
	if err := db.SaveBatch(entries); err != nil {
		t.Fatal(err)
	}
	loaded, complete, err := db.LoadAll(200)
	if err != nil || !complete || len(loaded) != 150 {
		t.Fatalf("loaded %d complete %v err %v", len(loaded), complete, err)
	}
	partial, complete, err := db.LoadAll(50)
	if err != nil || complete || len(partial) != 50 {
		t.Fatalf("partial %d complete %v err %v", len(partial), complete, err)
	}

	if err := db.SaveIssues(issues); err != nil {
		t.Fatal(err)
	}
	gotIssues, err := db.Issues()
	if err != nil || len(gotIssues) != 150 {
		t.Fatalf("issues %d err %v", len(gotIssues), err)
	}
}
