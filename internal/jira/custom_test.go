package jira

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

func TestParseIssueReadsDetailsAndCustomFields(t *testing.T) {
	body := []byte(`{
	"key": "PLAT-7",
	"names": {
		"customfield_10002": "Story Points",
		"customfield_10008": "Epic Link",
		"customfield_10004": "Sprint",
		"customfield_10019": "Rank",
		"customfield_12100": "Requirement Status",
		"customfield_12200": "Team",
		"customfield_12300": "[CHART] Time in Status"
	},
	"fields": {
		"summary": "Export stalls",
		"issuetype": {"name": "Story"},
		"status": {"name": "In Progress", "statusCategory": {"key": "indeterminate"}},
		"reporter": {"name": "oblake", "displayName": "Owen Blake"},
		"resolution": null,
		"components": [{"name": "Exports"}, {"name": "Workers"}],
		"fixVersions": [{"name": "2.4"}],
		"versions": [],
		"duedate": "2026-12-20",
		"timetracking": {"originalEstimate": "2d", "remainingEstimate": "1d 4h", "timeSpent": "4h", "originalEstimateSeconds": 57600, "timeSpentSeconds": 14400},
		"parent": {"key": "PLAT-1", "fields": {"summary": "Exports", "status": {"name": "To Do", "statusCategory": {"key": "new"}}, "issuetype": {"name": "Story"}}},
		"issuelinks": [
			{"type": {"inward": "is blocked by", "outward": "blocks"}, "outwardIssue": {"key": "PLAT-9", "fields": {"summary": "Retry", "status": {"name": "Done", "statusCategory": {"key": "done"}}}}},
			{"type": {"inward": "is blocked by", "outward": "blocks"}, "inwardIssue": {"key": "PLAT-3", "fields": {"summary": "Proxy"}}}
		],
		"customfield_10002": 5.0,
		"customfield_10008": "PLAT-2",
		"customfield_10004": ["com.atlassian.greenhopper.service.sprint.Sprint@1f[id=42,rapidViewId=7,state=ACTIVE,name=Platform 42,startDate=2026-11-03T09:00:00.000Z,endDate=2026-11-14T17:00:00.000Z]"],
		"customfield_10019": "0|i0001:",
		"customfield_12100": {"value": "NOK"},
		"customfield_12200": {"value": "Payments", "child": {"value": "Ledger"}},
		"customfield_12300": "1_*:*_1_*:*_0"
	}
}`)
	iss, err := parseIssue(body)
	if err != nil {
		t.Fatal(err)
	}
	if iss.Reporter != "Owen Blake" || iss.StoryPoints != "5" || iss.EpicKey != "PLAT-2" {
		t.Fatalf("reporter %q points %q epic %q", iss.Reporter, iss.StoryPoints, iss.EpicKey)
	}
	if !slices.Equal(iss.Sprints, []string{"Platform 42"}) {
		t.Fatalf("sprints %q", iss.Sprints)
	}
	if !slices.Equal(iss.Components, []string{"Exports", "Workers"}) || !slices.Equal(iss.FixVersions, []string{"2.4"}) {
		t.Fatalf("components %q versions %q", iss.Components, iss.FixVersions)
	}
	if iss.Estimate != "2d" || iss.Remaining != "1d 4h" || iss.Spent != "4h" || iss.EstimateSec != 57600 {
		t.Fatalf("time %+v", iss)
	}
	if iss.Due.IsZero() || iss.Parent == nil || iss.Parent.Key != "PLAT-1" {
		t.Fatalf("due %v parent %+v", iss.Due, iss.Parent)
	}
	if len(iss.Links) != 2 || iss.Links[0].Relation != "blocks" || iss.Links[1].Relation != "is blocked by" || iss.Links[0].StatusCategory != "done" {
		t.Fatalf("links %+v", iss.Links)
	}
	want := []Field{{Name: "Requirement Status", Value: "NOK"}, {Name: "Team", Value: "Payments / Ledger"}}
	if !slices.Equal(iss.Extra, want) {
		t.Fatalf("extra %+v", iss.Extra)
	}
}

func TestLegacySprintKeepsCommasInNames(t *testing.T) {
	s := legacySprint("com.atlassian.greenhopper.service.sprint.Sprint@1f[id=12,rapidViewId=8,state=ACTIVE,name=Team A, Sprint 3,goal=Ship it, then rest,startDate=2026-11-01T09:00:00.000Z,endDate=<null>]")
	if s.ID != 12 || s.BoardID != 8 || s.State != "ACTIVE" || s.Name != "Team A, Sprint 3" || s.Goal != "Ship it, then rest" {
		t.Fatalf("%+v", s)
	}
}

func TestMySprintsFromSample(t *testing.T) {
	c := SampleClient()
	list, _, _, err := c.MySprints(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "Platform 42" || list[1].Name != "Billing November" || list[0].BoardID != 7 {
		t.Fatalf("%+v", list)
	}
}

func TestAbsentNamesFieldsTheSiteLacks(t *testing.T) {
	var iss Issue
	iss.applyCustom(map[string]string{"customfield_1": "Sprint", "customfield_2": "Story point estimate"}, nil)
	if fmt.Sprint(iss.Absent) != "[epic epicName]" {
		t.Fatalf("absent = %v", iss.Absent)
	}
}

func TestSprintsHoldingMostIssuesComeFirst(t *testing.T) {
	sprint := func(id int) map[string]any {
		return map[string]any{"fields": map[string]any{"sf": []map[string]any{{"id": id, "name": fmt.Sprint("S", id), "state": "active"}}}}
	}
	closed := map[string]any{"fields": map[string]any{"sf": []map[string]any{{"id": 99, "name": "Old", "state": "closed"}}}}
	body, _ := json.Marshal(map[string]any{"issues": []any{sprint(5), sprint(7), sprint(9), sprint(7), sprint(9), closed}})
	list, err := parseIssueSprints(body, "sf")
	if err != nil {
		t.Fatal(err)
	}
	var ids []int
	for _, s := range list {
		ids = append(ids, s.ID)
	}
	if fmt.Sprint(ids) != "[9 7 5]" {
		t.Fatalf("order %v", ids)
	}
}
