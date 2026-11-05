package local

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"kite/internal/catalog"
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
