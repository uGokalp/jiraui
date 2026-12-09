package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"kite/internal/jira"
)

func kiteIn(t *testing.T, stdin string, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errb)
	return out.String(), errb.String(), code
}

func sampleWrites(t *testing.T) {
	sampleEnv(t)
	t.Cleanup(jira.ResetSample)
}

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, s)
	}
	return v
}

// write runs a change that must succeed and returns its result and issue.
func write(t *testing.T, args ...string) (map[string]any, map[string]any) {
	t.Helper()
	out, errOut, code := kiteIn(t, "", args...)
	if code != 0 {
		t.Fatalf("%v: exit %d: %s", args, code, errOut)
	}
	v := decode(t, out)
	iss, _ := v["issue"].(map[string]any)
	return v, iss
}

func TestCommentConvertsMarkdown(t *testing.T) {
	sampleWrites(t)
	out, errOut, code := kiteIn(t, "Fixed in **worker.go**, see [PR](https://git.test/1)\n", "comment", "plat-141", "--sample")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	v := decode(t, out)
	iss := v["issue"].(map[string]any)
	body := iss["comments"].([]any)[0].(map[string]any)["body"].(string)
	if v["ok"] != true || v["changed"] != true || iss["commentCount"].(float64) != 1 || body != "Fixed in **worker.go**, see [PR](https://git.test/1)" {
		t.Fatalf("got %v", v)
	}
}

func TestCommentIsNotAddedTwice(t *testing.T) {
	sampleWrites(t)
	write(t, "comment", "PLAT-141", "Deployed to staging", "--sample")
	v, iss := write(t, "comment", "PLAT-141", "Deployed to staging", "--sample")
	if v["changed"] != false || iss["commentCount"].(float64) != 1 || !strings.Contains(v["note"].(string), "not added again") {
		t.Fatalf("got %v", v)
	}
}

func TestCommentTextThatLooksLikeFlagsOrFiles(t *testing.T) {
	sampleWrites(t)
	for _, text := range []string{"- first\n- second", "@mira can you check", "@mira", "--dry-run is a flag"} {
		_, iss := write(t, "comment", "PLAT-141", text, "--sample")
		body := iss["comments"].([]any)[0].(map[string]any)["body"].(string)
		if !strings.Contains(body, strings.TrimPrefix(strings.Fields(text)[0], "-")) {
			t.Errorf("%q came back as %q", text, body)
		}
	}
	if _, errOut, code := kiteIn(t, "", "comment", "PLAT-141", "@./missing.md", "--sample"); code != 2 || !strings.Contains(errOut, "missing.md") {
		t.Fatalf("a missing file: exit %d: %s", code, errOut)
	}
}

func TestTransitionJustWorks(t *testing.T) {
	sampleWrites(t)
	v, iss := write(t, "transition", "PLAT-131", "done", "--sample")
	if iss["status"] != "Done" || iss["resolution"] != "Done" || !strings.Contains(v["note"].(string), "resolution Done") {
		t.Fatalf("closing fills the resolution: %v", v)
	}
	v, iss = write(t, "transition", "PLAT-131", "Done", "--sample")
	if v["changed"] != false || iss["status"] != "Done" || v["note"] != "already in Done" {
		t.Fatalf("moving to the status it has: %v", v)
	}
	_, iss = write(t, "transition", "PLAT-131", "in-review", "--sample")
	if iss["status"] != "In Review" {
		t.Fatalf("by status, loosely spelled: %v", iss)
	}
	_, iss = write(t, "transition", "PLAT-131", "Done", "--set", "resolution=won't do", "--sample")
	if iss["resolution"] != "Won't Do" {
		t.Fatalf("a resolution in other case: %v", iss)
	}
	_, errOut, code := kiteIn(t, "", "transition", "PLAT-131", "Shipped", "--sample")
	if code != 6 || !strings.Contains(errOut, "invalid_transition") || !strings.Contains(errOut, "Reopen → To Do") {
		t.Fatalf("no such move: exit %d: %s", code, errOut)
	}
	if _, errOut, code := kiteIn(t, "", "transition", "PLAT-128", "Done", "--set", "resolution=Shipped", "--sample"); code != 2 || !strings.Contains(errOut, "Won't Do") {
		t.Fatalf("a resolution it does not allow: exit %d: %s", code, errOut)
	}
}

func TestEditTypesValues(t *testing.T) {
	sampleWrites(t)
	v, iss := write(t, "edit", "PLAT-128", "--sample",
		"--set", "labels+=ui", "--set", "labels-=perf", "--set", "story points=8", "--set", "due=2027-01-15",
		"--set", "epic=plat-100", "--set", "priority=highest", "--set", "fix version=2.5")
	labels, _ := json.Marshal(iss["labels"])
	fix, _ := json.Marshal(iss["fixVersions"])
	if string(labels) != `["export","ui"]` || iss["storyPoints"] != "8" || iss["due"] != "2027-01-15" || iss["epic"] != "PLAT-100" || iss["priority"] != "Highest" || string(fix) != `["2.5"]` {
		t.Fatalf("got %v", iss)
	}
	if v["changed"] != true || v["note"] != "already set, not sent: epic" {
		t.Fatalf("the edit: %v", v)
	}
	if v, _ := write(t, "edit", "PLAT-128", "--set", "priority=Highest", "--sample"); v["warning"] != nil || v["changed"] != false {
		t.Fatalf("setting the value it has: %v", v)
	}
	for _, c := range []struct{ set, code, want string }{
		{"summary=", "rejected", "summary"},
		{"priority=urgent", "usage", "Highest"},
		{"labels+=two words", "usage", "dashes"},
		{"status=Done", "usage", "kite transition"},
		{"team=Payments", "usage", "Story Points"},
		{"storyPoints=lots", "usage", "number"},
	} {
		_, errOut, _ := kiteIn(t, "", "edit", "PLAT-128", "--set", c.set, "--sample")
		if !strings.Contains(errOut, `"`+c.code+`"`) || !strings.Contains(errOut, c.want) {
			t.Errorf("--set %s: %s", c.set, errOut)
		}
	}
}

func TestAssignFindsThePerson(t *testing.T) {
	sampleWrites(t)
	for _, who := range []string{"pshah", "Priya Shah", "pshah@kite.test", "PSHAH"} {
		jira.ResetSample()
		v, iss := write(t, "assign", "PLAT-128", who, "--sample")
		if iss["assigneeLogin"] != "pshah" || v["changed"] != true {
			t.Fatalf("%q: %v", who, v)
		}
	}
	v, _ := write(t, "assign", "PLAT-128", "Priya Shah", "--sample")
	if v["changed"] != false {
		t.Fatalf("assigning again: %v", v)
	}
	_, iss := write(t, "assign", "PLAT-128", "none", "--sample")
	if iss["assigneeLogin"] != nil {
		t.Fatalf("unassign: %v", iss)
	}
	_, iss = write(t, "assign", "PLAT-128", "me", "--sample")
	if iss["assigneeLogin"] != "mchen" {
		t.Fatalf("me: %v", iss)
	}
	_, errOut, code := kiteIn(t, "", "assign", "PLAT-128", "priya", "--sample")
	if code != 6 || !strings.Contains(errOut, "invalid_user") || !strings.Contains(errOut, "pshah (Priya Shah)") {
		t.Fatalf("a part of a name: exit %d: %s", code, errOut)
	}
}

// fakeJira is a site with one issue that misbehaves as asked: it can
// drop the connection after making a change, call a 204 a web page, or
// redirect a change.
type fakeJira struct {
	mu       sync.Mutex
	status   string
	comments []string
	updated  time.Time
	posts    int
	mode     string
}

func (f *fakeJira) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/rest/api/2/issue/X-1")
	if r.Method != http.MethodGet {
		f.posts++
		switch f.mode {
		case "redirect":
			http.Redirect(w, r, "https://elsewhere.test"+r.URL.Path, http.StatusMovedPermanently)
			return
		case "drop-before":
			dropConn(w)
			return
		}
		body, _ := io.ReadAll(r.Body)
		switch path {
		case "/comment":
			var c struct{ Body string }
			_ = json.Unmarshal(body, &c)
			f.comments = append(f.comments, c.Body)
		case "/transitions":
			f.status = "In Progress"
		}
		f.updated = time.Now()
		switch f.mode {
		case "drop-after":
			dropConn(w)
		case "html":
			w.Header().Set("Content-Type", "text/html;charset=UTF-8")
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch path {
	case "":
		var cs []map[string]any
		for i, c := range f.comments {
			cs = append(cs, map[string]any{"id": fmt.Sprint(i + 1), "body": c, "created": time.Now().Format("2006-01-02T15:04:05.000-0700"), "author": map[string]string{"displayName": "Me"}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"key": "X-1", "fields": map[string]any{
			"summary": "Fake", "status": map[string]any{"name": f.status, "statusCategory": map[string]string{"key": "new"}},
			"updated":     f.updated.Format("2006-01-02T15:04:05.000-0700"),
			"comment":     map[string]any{"comments": cs, "total": len(cs)},
			"fixVersions": []map[string]any{{"id": "10", "name": "2.4", "released": false}},
			"labels":      []string{"ui"},
		}})
	case "/editmeta":
		fmt.Fprint(w, `{"fields":{"fixVersions":{"name":"Fix Version/s","operations":["set","add","remove"],"schema":{"type":"array","items":"version","system":"fixVersions"},"allowedValues":[{"id":"10","name":"2.4"},{"id":"11","name":"2.5"}]},"labels":{"name":"Labels","operations":["add","set","remove"],"schema":{"type":"array","items":"string","system":"labels"}}}}`)
	case "/transitions":
		fmt.Fprint(w, `{"transitions":[{"id":"11","name":"Start","to":{"name":"In Progress","statusCategory":{"key":"indeterminate"}},"fields":{}}]}`)
	case "/remotelink":
		fmt.Fprint(w, `[]`)
	default:
		http.NotFound(w, r)
	}
}

func dropConn(w http.ResponseWriter) {
	conn, _, _ := w.(http.Hijacker).Hijack()
	_ = conn.Close()
}

func fakeServer(t *testing.T, mode string) *fakeJira {
	t.Helper()
	f := &fakeJira{status: "To Do", updated: time.Now().Add(-time.Hour), mode: mode}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Setenv("KITE_DIR", t.TempDir())
	t.Setenv("KITE_SITE", srv.URL)
	t.Setenv("KITE_TOKEN", "t")
	t.Setenv("KITE_WRITE", "1")
	return f
}

func TestLostAnswerIsNotAFailure(t *testing.T) {
	f := fakeServer(t, "drop-after")
	v, iss := write(t, "comment", "X-1", "shipped")
	if v["ok"] != true || v["changed"] != true || !strings.Contains(v["warning"].(string), "has the change") || iss["commentCount"].(float64) != 1 {
		t.Fatalf("got %v", v)
	}
	v, _ = write(t, "comment", "X-1", "shipped")
	if v["changed"] != false || len(f.comments) != 1 {
		t.Fatalf("running it again added a second comment: %v, %d comments", v, len(f.comments))
	}
	_, iss = write(t, "transition", "X-1", "In Progress")
	if iss["status"] != "In Progress" {
		t.Fatalf("transition: %v", iss)
	}
}

func TestChangeThatNeverArrivedSaysRetryIsSafe(t *testing.T) {
	f := fakeServer(t, "drop-before")
	_, errOut, code := kiteIn(t, "", "comment", "X-1", "shipped")
	if code != 5 || !strings.Contains(errOut, "again is safe") || len(f.comments) != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
}

func TestEmptySuccessCalledAWebPage(t *testing.T) {
	fakeServer(t, "html")
	if _, iss := write(t, "transition", "X-1", "Start"); iss["status"] != "In Progress" {
		t.Fatalf("got %v", iss)
	}
}

func TestRedirectedChangeIsNotFollowedAsARead(t *testing.T) {
	f := fakeServer(t, "redirect")
	_, errOut, code := kiteIn(t, "", "comment", "X-1", "shipped")
	if code != 5 || !strings.Contains(errOut, "redirected") || f.posts != 1 {
		t.Fatalf("exit %d, %d posts: %s", code, f.posts, errOut)
	}
}

func fakeSite(t *testing.T, settings string) {
	t.Helper()
	dir := t.TempDir()
	if settings != "" {
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(settings), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("KITE_DIR", dir)
	t.Setenv("KITE_TOKEN", "t")
	t.Setenv("KITE_WRITE", "")
	t.Setenv("KITE_SITE", "")
}

func TestWritesNeedOptIn(t *testing.T) {
	fakeSite(t, `{"baseUrl":"https://127.0.0.1:1"}`)
	if _, errOut, code := kiteIn(t, "", "comment", "X-1", "hi"); code != 6 || !strings.Contains(errOut, "writes_off") {
		t.Fatalf("off: exit %d: %s", code, errOut)
	}
	t.Setenv("KITE_WRITE", "1")
	if _, errOut, code := kiteIn(t, "", "comment", "X-1", "hi"); code != 5 {
		t.Fatalf("KITE_WRITE=1 should reach the (unreachable) site: exit %d: %s", code, errOut)
	}

	fakeSite(t, `{"baseUrl":"https://127.0.0.1:1","cliWrites":true}`)
	if _, errOut, code := kiteIn(t, "", "comment", "X-1", "hi"); code != 5 {
		t.Fatalf("setting on: exit %d: %s", code, errOut)
	}
	t.Setenv("KITE_WRITE", "0")
	if _, _, code := kiteIn(t, "", "comment", "X-1", "hi"); code != 6 {
		t.Fatalf("KITE_WRITE=0 should win over the setting: exit %d", code)
	}
}

func TestDryRunSendsNothing(t *testing.T) {
	sampleWrites(t)
	out, errOut, code := kiteIn(t, "", "edit", "PLAT-128", "--dry-run", "--sample", "--set", "labels=a,b", "--set", "description=**hi**", "--set", "priority=highest")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	want := `{"ok":true,"changed":false,"dryRun":true,"action":"edit","key":"PLAT-128","requests":[{"method":"PUT","url":"https://jira.kite.test/rest/api/2/issue/PLAT-128","body":{"fields":{"description":"*hi*","labels":["a","b"],"priority":{"name":"Highest"}}}}]}`
	if strings.TrimSpace(out) != want {
		t.Fatalf("got  %s\nwant %s", out, want)
	}
}

func TestParseSet(t *testing.T) {
	for in, want := range map[string]setOp{
		"labels+=a,b":   {"labels", "+=", "a,b"},
		"labels-=a":     {"labels", "-=", "a"},
		"summary=x=y":   {"summary", "=", "x=y"},
		"Team=Payments": {"Team", "=", "Payments"},
	} {
		if got, err := parseSet(in); err != nil || got != want {
			t.Errorf("parseSet(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := parseSet("=x"); err == nil {
		t.Error("=x should fail")
	}
}

func TestMissingFieldsAreExplained(t *testing.T) {
	sampleWrites(t)
	_, iss := write(t, "edit", "PLAT-128", "--set", "storyPoints=", "--sample")
	if _, ok := iss["storyPoints"]; ok || fmt.Sprint(iss["unset"]) != "[storyPoints]" {
		t.Fatalf("cleared story points: %v", iss)
	}
	out, _, _ := kiteIn(t, "", "issue", "PLAT-128", "-f", "json", "--fields", "key,storyPoints,environment,summary", "--sample")
	if v := decode(t, out); fmt.Sprint(v["unset"]) != "[storyPoints environment]" {
		t.Fatalf("one issue: %s", out)
	}
	out, _, _ = kiteIn(t, "", "search", "project = PLAT", "-f", "json", "-n", "3", "--fields", "key,storyPoints", "--sample")
	if strings.Count(out, "unset") != 1 || !strings.Contains(out, `"note":"a field left out of an issue is unset on it"`) || strings.Contains(out, "null") {
		t.Fatalf("a list says it once: %s", out)
	}
}

func TestValuesItHasAreNotReportedAsChanged(t *testing.T) {
	f := fakeServer(t, "")
	for _, set := range []string{"fix version=2.4", "fixVersions+=2.4", "labels-=perf", "labels=ui"} {
		v, iss := write(t, "edit", "X-1", "--set", set)
		if v["changed"] != false || f.posts != 0 || !strings.Contains(v["note"].(string), "already has") {
			t.Fatalf("%s: %d sent: %v", set, f.posts, v)
		}
		if set == "fix version=2.4" && fmt.Sprint(iss["fixVersions"]) != "[2.4]" {
			t.Fatalf("%s: the field it named is not shown: %v", set, iss)
		}
	}
	v, _ := write(t, "edit", "X-1", "--set", "fix version=2.4", "--set", "labels+=api")
	if f.posts != 1 || v["note"] != "already set, not sent: fixVersions" || v["changed"] != false || !strings.Contains(v["warning"].(string), "as it was") {
		t.Fatalf("an edit Jira took but did not apply: %d sent: %v", f.posts, v)
	}
}
