package main

import (
	"errors"
	"testing"
	"time"

	"kite/internal/shelf"
)

func TestFreshLabel(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	if got := freshLabel(shelf.Entry{Refreshing: true, Body: []byte("x")}, now); got != "Updating" {
		t.Fatal(got)
	}
	if got := freshLabel(shelf.Entry{Refreshing: true}, now); got != "Loading" {
		t.Fatal(got)
	}
	if got := freshLabel(shelf.Entry{Body: []byte("x"), Err: errors.New("down")}, now); got != "Offline · cached" {
		t.Fatal(got)
	}
	if got := freshLabel(shelf.Entry{Body: []byte("x"), FetchedAt: now.Add(-2 * time.Minute)}, now); got != "2m ago" {
		t.Fatal(got)
	}
}

func TestLooksLikeKey(t *testing.T) {
	for _, s := range []string{"PLAT-128", "plat-1", "BILL-20"} {
		if !looksLikeKey(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"", "platform", "PLAT-", "-1", "12-1"} {
		if looksLikeKey(s) {
			t.Fatal(s)
		}
	}
}

func TestListPath(t *testing.T) {
	if listPath("/project/PLAT/PLAT-128") != "/project/PLAT" {
		t.Fatal(listPath("/project/PLAT/PLAT-128"))
	}
	if listPath("/work/PLAT-1") != "/work" || listPath("/sprint/42") != "/sprint/42" {
		t.Fatal(listPath("/work/PLAT-1"), listPath("/sprint/42"))
	}
}

func TestTextJQL(t *testing.T) {
	if got := textJQL(`say "hi"`); got != `text ~ "say \"hi\"" ORDER BY updated DESC` {
		t.Fatal(got)
	}
}
