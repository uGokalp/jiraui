package jira

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseIssueAndSearch(t *testing.T) {
	const body = `{
	  "startAt": 0, "maxResults": 15, "total": 1,
	  "issues": [{
	    "id": "10001", "key": "PLAT-128",
	    "fields": {
	      "summary": "Pay invoice export stalls",
	      "description": "the ledger export\n\nsecond paragraph",
	      "issuetype": {"name": "Story"},
	      "status": {"name": "In Progress", "statusCategory": {"key": "indeterminate"}},
	      "priority": {"name": "High"},
	      "assignee": {"name": "mchen", "displayName": "Mira Chen"},
	      "reporter": {"displayName": "Owen Blake"},
	      "project": {"key": "PLAT", "name": "Platform Core"},
	      "labels": ["export"],
	      "updated": "2026-11-04T15:04:05.000+0000",
	      "created": "2026-10-01T09:00:00.000+0000",
	      "comment": {"total": 1, "comments": [{"id": "9", "body": "hi", "created": "2026-11-04T12:00:00.000+0000", "author": {"displayName": "Owen Blake"}}]}
	    }
	  }]
	}`
	page, err := parsePage([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Issues[0].Key != "PLAT-128" || page.Issues[0].Assignee != "mchen" {
		t.Fatalf("%+v", page.Issues[0])
	}
	if page.Issues[0].StatusCategory != "indeterminate" || page.Issues[0].Comments[0].Author != "Owen Blake" {
		t.Fatalf("%+v", page.Issues[0])
	}
	if !strings.Contains(page.Issues[0].Description, "the ledger export") || page.Issues[0].Updated.IsZero() {
		t.Fatal(page.Issues[0].Description, page.Issues[0].Updated)
	}
}

func TestParseADFDescription(t *testing.T) {
	raw := []byte(`{"id":"1","key":"A-1","fields":{"summary":"s","description":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"hello from adf"}]}]},"status":{"name":"To Do","statusCategory":{"key":"new"}},"issuetype":{"name":"Task"},"project":{"key":"A"}}}`)
	iss, err := parseIssue(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(iss.Description, "hello from adf") {
		t.Fatal(iss.Description)
	}
}

func TestClientAuthAndNotModified(t *testing.T) {
	var gotAuth, gotETag string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotETag = r.Header.Get("If-None-Match")
		if gotETag == `"abc"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"abc"`)
		_, _ = w.Write([]byte(`{"name":"mchen","displayName":"Mira Chen"}`))
	}))
	defer srv.Close()
	c, err := New(srv.URL, "bearer", "", "secret-token", "")
	if err != nil {
		t.Fatal(err)
	}
	u, _, notMod, err := c.Myself(context.Background(), "")
	if err != nil || notMod || u.Display != "Mira Chen" {
		t.Fatalf("%+v notMod %v err %v", u, notMod, err)
	}
	if gotAuth != "Bearer secret-token" {
		t.Fatal(gotAuth)
	}
	_, etag, notMod, err := c.Myself(context.Background(), `"abc"`)
	if err != nil || !notMod || etag != `"abc"` || gotETag != `"abc"` {
		t.Fatalf("etag %q notMod %v err %v header %q", etag, notMod, err, gotETag)
	}
}

func TestClientBasicAndUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		if user != "mira" || pass != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"errorMessages":["bad token"]}`))
			return
		}
		_, _ = w.Write([]byte(`{"serverTitle":"Corp","version":"9.4.0","deploymentType":"Server","baseUrl":"https://jira.corp"}`))
	}))
	defer srv.Close()
	c, err := New(srv.URL, "basic", "mira", "nope", "")
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = c.Server(context.Background(), "")
	if !errors.Is(err, ErrUnauthorized) || !strings.Contains(err.Error(), "bad token") {
		t.Fatal(err)
	}
	c.Secret = "pw"
	s, _, _, err := c.Server(context.Background(), "")
	if err != nil || s.Title != "Corp" || s.Version != "9.4.0" {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestBaseURLDropsBrowseAndBasicIsCaseInsensitive(t *testing.T) {
	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/rest/api/2/myself" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"errorMessages":["nope"]}`))
			return
		}
		user, pass, _ := r.BasicAuth()
		if user != "mira" || pass != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"name":"mira","displayName":"Mira"}`))
	}))
	defer srv.Close()
	c, err := New(srv.URL+"/browse/PLAT-1", "Basic", "mira", "pw", "")
	if err != nil {
		t.Fatal(err)
	}
	u, _, _, err := c.Myself(context.Background(), "")
	if err != nil || u.Display != "Mira" || gotPath != "/rest/api/2/myself" {
		t.Fatalf("user %+v path %s auth %s err %v", u, gotPath, gotAuth, err)
	}
	_, _, _, err = c.Issue(context.Background(), "..", "")
	if !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	_, _, _, err = c.Projects(context.Background(), "")
	if err == nil || errors.Is(err, ErrUnauthorized) {
		t.Fatal(err)
	}
}

func TestHTMLIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html>sign in</html>"))
	}))
	defer srv.Close()
	c, err := New(srv.URL, "bearer", "", "t", "")
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = c.Myself(context.Background(), "")
	if !errors.Is(err, HTMLError) {
		t.Fatal(err)
	}
}

func TestSampleSearchPaginationAndSprint(t *testing.T) {
	c := SampleClient()
	ctx := context.Background()
	page, etag, notMod, err := c.Search(ctx, "project = PLAT ORDER BY updated DESC", 15, 15, "")
	if err != nil || notMod {
		t.Fatal(err, notMod)
	}
	if page.Start != 15 || page.Total < 20 || len(page.Issues) == 0 {
		t.Fatalf("%+v", page)
	}
	if page.Issues[0].Key != "PLAT-159" {
		t.Fatalf("page 2 starts at %s", page.Issues[0].Key)
	}
	_, _, notMod, err = c.Search(ctx, "project = PLAT ORDER BY updated DESC", 15, 15, etag)
	if err != nil || !notMod {
		t.Fatal(err, notMod)
	}
	work, _, _, err := c.Search(ctx, "assignee = currentUser() AND resolution = Unresolved ORDER BY updated DESC", 0, 20, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(work.Issues) == 0 || work.Issues[0].Key != "PLAT-128" || work.Issues[0].Assignee != "mchen" {
		t.Fatalf("%+v", work.Issues)
	}
	for _, iss := range work.Issues {
		if iss.StatusCategory == "done" || iss.Assignee != "mchen" {
			t.Fatalf("work filter %s", iss.Key)
		}
	}
	sprints, _, _, err := c.Sprints(ctx, 7, "")
	if err != nil || len(sprints) < 2 || sprints[0].Name != "Platform 42" || sprints[0].State != "active" {
		t.Fatalf("%v %v", sprints, err)
	}
	board, _, _, err := c.SprintIssues(ctx, 42, 0, 50, "")
	if err != nil || board.Total < 5 {
		t.Fatal(err, board.Total)
	}
	if got := matchJQL(`text ~ "order by priority" AND project = BILL`); len(got) != 0 && got[0].ProjectKey == "PLAT" {
		t.Fatal("quoted order by cut the query")
	}
	if got := matchJQL(`project != PLAT`); len(got) == 0 || got[0].ProjectKey == "PLAT" {
		for _, iss := range got {
			if iss.ProjectKey == "PLAT" {
				t.Fatal("project != PLAT returned PLAT")
			}
		}
	}
	if got := matchJQL(`text ~ "say \"hi\""`); len(got) != 0 {
		t.Fatal(got)
	}
	iss, _, _, err := c.Issue(ctx, "plat-128", "")
	if err != nil || !strings.Contains(strings.ToLower(iss.Description), "ledger export") || len(iss.Comments) != 2 {
		t.Fatalf("%v %v", iss, err)
	}
}

func TestParseTimeFormats(t *testing.T) {
	cases := []struct {
		in   string
		zero bool
		year int
	}{
		{"2026-11-04T15:04:05.000+0000", false, 2026},
		{"2026-11-04T15:04:05.123-0700", false, 2026},
		{"2026-11-04T15:04:05Z", false, 2026},
		{"2026-11-04T15:04:05.123456789+05:30", false, 2026},
		{"2026-11-04", false, 2026},
		{"", true, 0},
		{"not-a-time", true, 0},
	}
	for _, tc := range cases {
		got := parseTime(tc.in)
		if tc.zero != got.IsZero() || (!tc.zero && got.Year() != tc.year) {
			t.Fatalf("parseTime(%q) = %v", tc.in, got)
		}
	}
}
