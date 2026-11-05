package main

import (
	"testing"
	"time"

	"kite/internal/catalog"
	"kite/internal/jira"
)

func TestIndexMatch(t *testing.T) {
	work := "assignee = currentUser() AND resolution = Unresolved ORDER BY updated DESC"
	if !indexUnderstands(work) {
		t.Fatal("work query")
	}
	it := catalog.Item{Key: "PLAT-1", Summary: "Pay invoice", Category: "indeterminate", Assignee: "mchen", Project: "PLAT"}
	if !indexMatch(it, work, "mchen") {
		t.Fatal("should match Mira")
	}
	if indexMatch(it, work, "soko") {
		t.Fatal("other assignee")
	}
	done := it
	done.Category = "done"
	if indexMatch(done, work, "mchen") {
		t.Fatal("done is resolved")
	}
	proj := "project = PLAT ORDER BY updated DESC"
	if !indexMatch(it, proj, "") {
		t.Fatal("project")
	}
	if indexMatch(catalog.Item{Project: "BILL", Key: "BILL-1"}, proj, "") {
		t.Fatal("other project")
	}
	if indexUnderstands(`issuetype = Bug AND resolution = Unresolved`) {
		t.Fatal("type filters stay on the server")
	}
	text := `text ~ "invoice" ORDER BY updated DESC`
	if !indexMatch(it, text, "") {
		t.Fatal("text")
	}
	if indexMatch(it, `text ~ "zeta"`, "") {
		t.Fatal("text miss")
	}
}

func TestIssuesFromIndexWhileEmptyPage(t *testing.T) {
	a := newApp(t.TempDir())
	a.sample = true
	a.cat = catalog.New(nil, nil)
	a.cat.Upsert([]jira.Issue{{
		Key: "PLAT-9", Summary: "Indexed before the network", Status: "To Do", StatusCategory: "new",
		Assignee: "mchen", ProjectKey: "PLAT", Updated: time.Unix(10, 0),
	}})
	got := a.issuesFromIndex("assignee = currentUser() AND resolution = Unresolved ORDER BY updated DESC")
	if len(got) != 1 || got[0].Summary != "Indexed before the network" {
		t.Fatalf("%v", got)
	}
}

func TestStatusGroupsOrder(t *testing.T) {
	in := []jira.Issue{
		{Key: "A", Status: "Done", StatusCategory: "done"},
		{Key: "B", Status: "To Do", StatusCategory: "new"},
		{Key: "C", Status: "In Progress", StatusCategory: "indeterminate"},
	}
	g := statusGroups(in)
	if len(g) != 3 || g[0].name != "In Progress" || g[1].name != "To Do" || g[2].name != "Done" {
		t.Fatalf("%+v", g)
	}
}
