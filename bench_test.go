package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"kite/internal/catalog"
	"kite/internal/jira"
	"kite/internal/local"
	"kite/internal/shelf"
)

func benchApp(b *testing.B) (*App, *ui.Tester) {
	b.Helper()
	a := newApp(b.TempDir())
	a.useSample()
	a.addTab("/work")
	tt := ui.NewTester(a.view, 1280, 800)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.shelf.Settle(ctx); err != nil {
		b.Fatal(err)
	}
	tt.Frame()
	b.Cleanup(func() {
		a.cancel()
		if a.shelf != nil {
			a.shelf.Close()
		}
		if a.db != nil {
			_ = a.db.Close()
		}
	})
	return a, tt
}

func makeSyntheticIssues(n int) []jira.Issue {
	base := time.Date(2026, 11, 4, 15, 0, 0, 0, time.UTC)
	statuses := []struct{ name, cat string }{
		{"To Do", "new"},
		{"In Progress", "indeterminate"},
		{"In Review", "indeterminate"},
		{"Done", "done"},
	}
	projects := []string{"PLAT", "BILL", "CORE", "DATA", "AUTH"}
	assignees := []string{"mchen", "soko", "oblake", "pshah", "jade"}
	out := make([]jira.Issue, n)
	for i := 0; i < n; i++ {
		st := statuses[i%len(statuses)]
		proj := projects[i%len(projects)]
		who := assignees[i%len(assignees)]
		out[i] = jira.Issue{
			ID:             fmt.Sprintf("%d", 10000+i),
			Key:            fmt.Sprintf("%s-%d", proj, 100+i),
			Summary:        fmt.Sprintf("Export ledger batch %d stalls under high load with retries", i),
			Description:    "First paragraph describing the ledger export issue in detail.\n\nSecond paragraph with proxy timeout diagnostics and recovery steps.",
			Type:           "Story",
			Status:         st.name,
			StatusCategory: st.cat,
			Priority:       "High",
			Assignee:       who,
			AssigneeName:   "User " + who,
			Reporter:       "Owen Blake",
			ProjectKey:     proj,
			ProjectName:    proj + " Project",
			Labels:         []string{"perf", "export"},
			Created:        base.Add(-time.Duration(i+40) * time.Hour),
			Updated:        base.Add(-time.Duration(i) * time.Minute),
			Comments: []jira.Comment{
				{ID: "1", Author: "Owen Blake", Body: "Reproduced on staging ledger.", Created: base.Add(-2 * time.Hour)},
				{ID: "2", Author: "Mira Chen", Body: "Patch ready for review.", Created: base.Add(-30 * time.Minute)},
			},
			CommentTotal: 2,
		}
	}
	return out
}

func BenchmarkFrameWorkList(b *testing.B) {
	_, tt := benchApp(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}

func BenchmarkFrameSprintBoard(b *testing.B) {
	a, tt := benchApp(b)
	a.tab().Router.Push("/sprint/42")
	tt.Frame()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = a.shelf.Settle(ctx)
	cancel()
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}

func BenchmarkFrameIssueDetail(b *testing.B) {
	a, tt := benchApp(b)
	a.openIssue("PLAT-128", false)
	tt.Frame()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = a.shelf.Settle(ctx)
	cancel()
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}

// BenchmarkChange* measure a frame after the app changed, which runs
// every binding that reads it again.
func BenchmarkChangeWorkList(b *testing.B) {
	a, tt := benchApp(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.changed()
		tt.Frame()
	}
}

func BenchmarkChangeIssueDetail(b *testing.B) {
	a, tt := benchApp(b)
	a.openIssue("PLAT-128", false)
	tt.Frame()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = a.shelf.Settle(ctx)
	cancel()
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.changed()
		tt.Frame()
	}
}

func BenchmarkFramePalette2000(b *testing.B) {
	a, tt := benchApp(b)
	a.cat = catalog.New(nil, nil)
	a.cat.Upsert(makeSyntheticIssues(2000))
	a.openPalette()
	a.paletteQuery.Set("ledger")
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}

func BenchmarkAppDataWorkList(b *testing.B) {
	a, _ := benchApp(b)
	jql := "assignee = currentUser() AND resolution = Unresolved ORDER BY updated DESC"
	_, _ = a.loadSearch(jql, 1, true, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = a.projects(false)
		_, _ = a.boards(false)
		_, _ = a.sprints(7, false)
		_, _ = a.sprints(8, false)
		_, _ = a.filters(false)
		p, _ := a.loadSearch(jql, 1, true, false)
		_ = statusGroups(p.Issues)
	}
}

func BenchmarkAppDataSprint200(b *testing.B) {
	a, _ := benchApp(b)
	issues := makeSyntheticIssues(200)
	page := jira.Page{Start: 0, Limit: 200, Total: 200, Issues: issues}
	raw, _ := json.Marshal(page)
	a.shelf.Read(context.Background(), "sprint:999:issues", time.Hour, true, true, func(context.Context, string) (shelf.Result, error) {
		return shelf.Result{Body: raw}, nil
	})
	_ = a.shelf.Settle(context.Background())
	_, _ = a.loadSprint(999, 1, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = a.boards(false)
		for _, id := range a.knownBoards() {
			_, _ = a.sprints(id, false)
		}
		_, _ = a.sprintMeta(42)
		p, _ := a.loadSprint(999, 1, false)
		_ = groupIssues(p.Issues)
	}
}

func BenchmarkTakeSeed100SQLite(b *testing.B) {
	issues := makeSyntheticIssues(100)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		dir := b.TempDir()
		db, err := local.Open(context.Background(), filepath.Join(dir, "bench.db"))
		if err != nil {
			b.Fatal(err)
		}
		a := newApp(dir)
		a.db = db
		a.cat = catalog.New(nil, db.SaveIssues)
		a.shelf = shelf.New(db, shelf.Options{Lanes: 4})
		b.StartTimer()

		a.take("sprint:1:issues", shelf.Entry{Key: "sprint:1:issues", Rev: 1}, issues)
		_ = a.shelf.Settle(context.Background())

		b.StopTimer()
		a.shelf.Close()
		_ = db.Close()
	}
}

func BenchmarkCatalogSearch2000(b *testing.B) {
	c := catalog.New(nil, nil)
	c.Upsert(makeSyntheticIssues(2000))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = c.Search("ldgr", 8)
	}
}

func BenchmarkIssuesFromIndex2000(b *testing.B) {
	a := newApp("")
	a.sample = true
	a.cat = catalog.New(nil, nil)
	a.cat.Upsert(makeSyntheticIssues(2000))
	jql := "assignee = currentUser() AND resolution = Unresolved ORDER BY updated DESC"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = a.issuesFromIndex(jql)
	}
}

func BenchmarkShelfFreshRead(b *testing.B) {
	s := shelf.New(shelf.NewMem(), shelf.Options{Lanes: 4})
	defer s.Close()
	payload := make([]byte, 32*1024)
	s.Read(context.Background(), "page:1", time.Hour, true, true, func(context.Context, string) (shelf.Result, error) {
		return shelf.Result{Body: payload, ETag: "e1"}, nil
	})
	_ = s.Settle(context.Background())
	fetch := func(context.Context, string) (shelf.Result, error) { return shelf.Result{}, nil }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.Read(context.Background(), "page:1", time.Hour, false, true, fetch)
	}
}

func BenchmarkJiraParseSearch50(b *testing.B) {
	c := jira.SampleClient()
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _, err := c.Search(ctx, "project = PLAT ORDER BY updated DESC", 0, 50, "")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAppDataWorkListCached(b *testing.B) {
	a, _ := benchApp(b)
	jql := "assignee = currentUser() AND resolution = Unresolved ORDER BY updated DESC"
	_, _ = a.loadSearchCached(jql, 1, true, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = a.projectsCached(false)
		cb, _ := a.boardsCached(false)
		for j, bid := range cb.ids {
			_, _ = a.sprintsByKey(bid, cb.sprintKeys[j], false)
		}
		_, _ = a.filtersCached(false)
		cp, _ := a.loadSearchCached(jql, 1, true, false)
		_ = cp.groups
	}
}

func BenchmarkAppDataSprint200Cached(b *testing.B) {
	a, _ := benchApp(b)
	issues := makeSyntheticIssues(200)
	page := jira.Page{Start: 0, Limit: 200, Total: 200, Issues: issues}
	raw, _ := json.Marshal(page)
	a.shelf.Read(context.Background(), "sprint:999:issues", time.Hour, true, true, func(context.Context, string) (shelf.Result, error) {
		return shelf.Result{Body: raw}, nil
	})
	_ = a.shelf.Settle(context.Background())
	_, _ = a.loadSprintCached(999, 1, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cb, _ := a.boardsCached(false)
		for j, bid := range cb.ids {
			_, _ = a.sprintsByKey(bid, cb.sprintKeys[j], false)
		}
		_, _ = a.sprintMeta(42)
		cs, _ := a.loadSprintCached(999, 1, false)
		_ = cs.cols
	}
}

func TestLoadSprintParallelPaginationAndETag(t *testing.T) {
	var inFlight, peak atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rest/agile/1.0/sprint/77/issue" {
			if r.Header.Get("If-None-Match") == `"sp77"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"sp77"`)
			_, _ = w.Write([]byte(`{"startAt":0,"maxResults":50,"total":1,"issues":[{"id":"1","key":"PLAT-1","fields":{"summary":"One","issuetype":{"name":"Task"},"status":{"name":"To Do","statusCategory":{"key":"new"}},"project":{"key":"PLAT"}}}]}`))
			return
		}
		if r.URL.Path == "/rest/agile/1.0/sprint/88/issue" {
			start, _ := strconv.Atoi(r.URL.Query().Get("startAt"))
			if start > 0 {
				cur := inFlight.Add(1)
				for {
					old := peak.Load()
					if cur <= old || peak.CompareAndSwap(old, cur) {
						break
					}
				}
				time.Sleep(25 * time.Millisecond)
				inFlight.Add(-1)
			}
			issues := make([]map[string]any, 0, 50)
			for i := 0; i < 50 && start+i < 150; i++ {
				id := start + i + 1
				issues = append(issues, map[string]any{
					"id":  strconv.Itoa(id),
					"key": fmt.Sprintf("PLAT-%d", id),
					"fields": map[string]any{
						"summary":   fmt.Sprintf("Issue %d", id),
						"issuetype": map[string]string{"name": "Task"},
						"status":    map[string]any{"name": "To Do", "statusCategory": map[string]string{"key": "new"}},
						"project":   map[string]string{"key": "PLAT"},
					},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"startAt": start, "maxResults": 50, "total": 150, "issues": issues,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client, err := jira.New(srv.URL, "bearer", "", "tok", "")
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(t.TempDir())
	a.swap(client, "test.db")
	t.Cleanup(func() {
		a.cancel()
		a.shelf.Close()
		_ = a.shelf.Settle(context.Background())
		if a.db != nil {
			_ = a.db.Close()
		}
	})

	// Multi-page sprint should fetch pages 1 and 2 concurrently and keep order.
	_, _ = a.loadSprint(88, 1, true)
	if err := a.shelf.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	p, _ := a.loadSprint(88, 1, false)
	if len(p.Issues) != 150 || p.Issues[0].Key != "PLAT-1" || p.Issues[149].Key != "PLAT-150" {
		t.Fatalf("got %d issues first=%v last=%v", len(p.Issues), p.Issues[0].Key, p.Issues[len(p.Issues)-1].Key)
	}
	if peak.Load() < 2 {
		t.Fatalf("expected parallel page fetches, peak=%d", peak.Load())
	}

	// Single-page sprint should store ETag and get 304 on forced refresh without bumping Rev.
	_, _ = a.loadSprint(77, 1, true)
	if err := a.shelf.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, e1 := a.loadSprint(77, 1, false)
	if e1.ETag != `"sp77"` || e1.Rev != 1 {
		t.Fatalf("first sprint77: %+v", e1)
	}
	_, _ = a.loadSprint(77, 1, true)
	if err := a.shelf.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, e2 := a.loadSprint(77, 1, false)
	if e2.Rev != e1.Rev {
		t.Fatalf("expected 304 to keep rev %d, got %d", e1.Rev, e2.Rev)
	}
}
