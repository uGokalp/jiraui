package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func TestCommentConvertsMarkdown(t *testing.T) {
	sampleWrites(t)
	out, errOut, code := kiteIn(t, "Fixed in **worker.go**, see [PR](https://git.test/1)\n", "comment", "plat-141", "--sample")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	v := decode(t, out)
	comments := v["comments"].([]any)
	body := comments[0].(map[string]any)["body"].(string)
	if v["commentCount"].(float64) != 1 || body != "Fixed in **worker.go**, see [PR](https://git.test/1)" {
		t.Fatalf("got %v", v)
	}
}

func TestTransitionNeedsItsFields(t *testing.T) {
	sampleWrites(t)
	if _, errOut, code := kiteIn(t, "", "transition", "PLAT-131", "done", "--sample"); code != 6 || !strings.Contains(errOut, "resolution") {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	out, _, code := kiteIn(t, "", "transition", "PLAT-131", "Done", "--set", "resolution=Fixed", "--sample")
	v := decode(t, out)
	if code != 0 || v["status"] != "Done" || v["resolution"] != "Fixed" {
		t.Fatalf("exit %d: %v", code, v)
	}
	_, errOut, code := kiteIn(t, "", "transition", "PLAT-131", "Done", "--set", "resolution=Fixed", "--sample")
	if code != 6 || !strings.Contains(errOut, "invalid_transition") || !strings.Contains(errOut, "Reopen") {
		t.Fatalf("moving to the status it has: exit %d: %s", code, errOut)
	}
}

func TestEditListsAndCustomFields(t *testing.T) {
	sampleWrites(t)
	out, errOut, code := kiteIn(t, "", "edit", "PLAT-128", "--sample",
		"--set", "labels+=ui", "--set", "labels-=perf", "--set", "storyPoints=8", "--set", "due=2027-01-15", "--set", "epic=plat-100")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	v := decode(t, out)
	labels, _ := json.Marshal(v["labels"])
	if string(labels) != `["export","ui"]` || v["storyPoints"] != "8" || v["due"] != "2027-01-15" || v["epic"] != "PLAT-100" {
		t.Fatalf("got %v", v)
	}
	if _, errOut, code := kiteIn(t, "", "edit", "PLAT-128", "--sample", "--set", "summary="); code != 6 || !strings.Contains(errOut, "rejected") {
		t.Fatalf("empty summary: exit %d: %s", code, errOut)
	}
}

func TestAssign(t *testing.T) {
	sampleWrites(t)
	out, _, code := kiteIn(t, "", "assign", "PLAT-128", "none", "--sample")
	if v := decode(t, out); code != 0 || v["assignee"] != nil {
		t.Fatalf("unassign: exit %d: %v", code, v)
	}
	out, _, code = kiteIn(t, "", "assign", "PLAT-128", "pshah", "--sample")
	if v := decode(t, out); code != 0 || v["assigneeLogin"] != "pshah" {
		t.Fatalf("assign: exit %d: %v", code, v)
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
	fakeSite(t, `{"baseUrl":"https://127.0.0.1:1"}`)
	out, errOut, code := kiteIn(t, "", "edit", "X-1", "--dry-run", "--set", "labels=a,b", "--set", "description=**hi**", "--set", "priority=High")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	want := `{"dryRun":true,"requests":[{"method":"PUT","url":"https://127.0.0.1:1/rest/api/2/issue/X-1","body":{"fields":{"description":"*hi*","labels":["a","b"],"priority":{"name":"High"}}}}]}`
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
