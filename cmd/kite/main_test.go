package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func kite(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, strings.NewReader(""), &out, &errb)
	return out.String(), errb.String(), code
}

func sampleEnv(t *testing.T) {
	t.Setenv("KITE_DIR", t.TempDir())
	t.Setenv("KITE_SITE", "")
	t.Setenv("KITE_TOKEN", "")
}

func TestSearchPrintsOnlyAskedFields(t *testing.T) {
	sampleEnv(t)
	out, _, code := kite(t, "search", "project = PLAT", "--sample", "-n", "2", "--fields", "key,status,storyPoints")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	rows := strings.Split(strings.TrimSpace(out), "\n")
	if len(rows) != 3 || rows[0] != "key\tstatus\tstoryPoints" {
		t.Fatalf("rows = %q", rows)
	}
	if rows[1] != "PLAT-128\tIn Progress\t5" {
		t.Fatalf("first row = %q", rows[1])
	}
}

func TestListJSONEnvelope(t *testing.T) {
	sampleEnv(t)
	out, _, code := kite(t, "mine", "--sample", "-n", "2", "-f", "json", "--fields", "key")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var v struct {
		Total  int              `json:"total"`
		Count  int              `json:"count"`
		JQL    string           `json:"jql"`
		Issues []map[string]any `json:"issues"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	if v.Count != 2 || v.Total < 2 || v.JQL != mineJQL || len(v.Issues) != 2 || len(v.Issues[0]) != 1 {
		t.Fatalf("envelope = %+v", v)
	}
}

func TestOutWritesFileAndSummary(t *testing.T) {
	sampleEnv(t)
	path := filepath.Join(t.TempDir(), "plat.jsonl")
	out, _, code := kite(t, "search", "project = PLAT", "--sample", "--all", "-o", path)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var s summary
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Count(string(body), "\n")
	if s.Format != "ndjson" || s.Count != lines || s.Count != s.Total || len(s.Preview) != 5 || s.Bytes != len(body) {
		t.Fatalf("summary = %+v, %d lines", s, lines)
	}
}

func TestIssueIsCachedForOffline(t *testing.T) {
	sampleEnv(t)
	if _, _, code := kite(t, "issue", "PLAT-128", "--sample", "--offline"); code != 5 {
		t.Fatalf("offline before fetch: exit %d", code)
	}
	if _, _, code := kite(t, "issue", "plat-128", "--sample"); code != 0 {
		t.Fatalf("fetch: exit %d", code)
	}
	out, _, code := kite(t, "issue", "PLAT-128", "--sample", "--offline", "--fields", "key,storyPoints,comments", "--comments", "1")
	if code != 0 {
		t.Fatalf("offline: exit %d", code)
	}
	for _, want := range []string{"# PLAT-128", "storyPoints: 5", "## Comments (1 of 2)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}
	local, _, code := kite(t, "local", "ledger", "--sample")
	if code != 0 || !strings.Contains(local, "PLAT-128") {
		t.Fatalf("local: exit %d\n%s", code, local)
	}
}

func TestPartialFailureKeepsGoodIssues(t *testing.T) {
	sampleEnv(t)
	out, errOut, code := kite(t, "issue", "PLAT-131", "NOPE-1", "--sample", "-f", "ndjson", "--fields", "key")
	if code != 1 || strings.TrimSpace(out) != `{"key":"PLAT-131"}` || !strings.Contains(errOut, `"not_found"`) {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestErrorsAreJSONWithExitCodes(t *testing.T) {
	sampleEnv(t)
	t.Setenv("KITE_APP", "dev")
	cases := []struct {
		args []string
		code int
		kind string
	}{
		{[]string{"search"}, 2, "usage"},
		{[]string{"mine", "--fields", "nope", "--sample"}, 2, "usage"},
		{[]string{"nope"}, 2, "usage"},
		{[]string{"issue", "PLAT-999", "--sample"}, 3, "not_found"},
		{[]string{"mine"}, 4, "not_signed_in"},
		{[]string{"search", "x", "--offline", "--sample"}, 5, "offline_miss"},
	}
	for _, c := range cases {
		_, errOut, code := kite(t, c.args...)
		var e cliError
		if err := json.Unmarshal([]byte(errOut), &e); err != nil || code != c.code || e.Code != c.kind {
			t.Errorf("%v: exit %d, %q", c.args, code, errOut)
		}
	}
}

func TestTSVEscapesValues(t *testing.T) {
	if got := tsvCell("a\tb\nc\\d"); got != `a\tb\nc\\d` {
		t.Fatalf("got %q", got)
	}
	if got := tsvCell([]string{"x", "y"}); got != "x, y" {
		t.Fatalf("got %q", got)
	}
}

func TestPickFields(t *testing.T) {
	fs, err := pickFields("+labels,key", listDefault)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != len(strings.Split(listDefault, ","))+1 || fs[len(fs)-1].name != "labels" {
		t.Fatalf("fields = %v", fs)
	}
	if got := searchFields(fs); strings.Contains(got, "*") || !strings.Contains(got, "labels") {
		t.Fatalf("search fields = %q", got)
	}
	custom, _ := pickFields("key,sprints", listDefault)
	if got := searchFields(custom); !strings.HasPrefix(got, "*navigable,") {
		t.Fatalf("search fields = %q", got)
	}
}

func TestFlagsMayFollowArguments(t *testing.T) {
	o, pos, err := parseArgs([]string{"search", "-n", "3", "project = X", "--all", "--format=json"})
	if err != nil || o.limit != 3 || !o.all || o.format != "json" || len(pos) != 2 || pos[1] != "project = X" {
		t.Fatalf("o=%+v pos=%q err=%v", o, pos, err)
	}
}
