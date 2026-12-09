package jira

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// applyCustom reads the fields a site added, by the names it gives them,
// so Story Points or Epic Link are found whatever their ids are.
func (iss *Issue) applyCustom(names map[string]string, fields map[string]json.RawMessage) {
	has := map[string]bool{}
	for _, n := range names {
		has[strings.ToLower(n)] = true
	}
	iss.Absent = nil
	for _, k := range []struct {
		field string
		names []string
	}{
		{"storyPoints", []string{"story points", "story point estimate"}},
		{"epic", []string{"epic link"}},
		{"epicName", []string{"epic name"}},
		{"sprints", []string{"sprint"}},
	} {
		if !slices.ContainsFunc(k.names, func(n string) bool { return has[n] }) {
			iss.Absent = append(iss.Absent, k.field)
		}
	}
	ids := make([]string, 0, len(fields))
	for id := range fields {
		if strings.HasPrefix(id, "customfield_") && names[id] != "" {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b string) int { return strings.Compare(names[a], names[b]) })
	for _, id := range ids {
		raw := fields[id]
		name := names[id]
		switch strings.ToLower(name) {
		case "story points", "story point estimate":
			iss.StoryPoints = customText(raw)
		case "epic link":
			iss.EpicKey = customText(raw)
		case "epic name":
			iss.EpicName = customText(raw)
		case "sprint":
			iss.Sprints = sprintNames(raw)
		case "rank", "development", "epic status", "epic colour", "epic color", "epic theme":
		default:
			if strings.HasPrefix(name, "[CHART]") || strings.HasPrefix(name, "[chart]") {
				continue
			}
			v := customText(raw)
			if v == "" || len(v) > 600 || strings.Contains(v, "com.atlassian") {
				continue
			}
			iss.Extra = append(iss.Extra, Field{Name: name, Value: v})
		}
	}
}

func customText(raw json.RawMessage) string {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		return ""
	}
	return strings.TrimSpace(valueText(v, 0))
}

func valueText(v any, depth int) string {
	if depth > 4 {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case []any:
		parts := make([]string, 0, len(x))
		for _, e := range x {
			if s := valueText(e, depth+1); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		for _, k := range []string{"value", "name", "displayName", "key"} {
			if s, ok := x[k].(string); ok && s != "" {
				if child, ok := x["child"]; ok {
					if c := valueText(child, depth+1); c != "" {
						return s + " / " + c
					}
				}
				return s
			}
		}
	}
	return ""
}

// sprintNames reads the Sprint field: objects on newer sites, and on
// older ones strings like "...Sprint@1f[id=4,state=ACTIVE,name=Sprint 4,...]".
func sprintNames(raw json.RawMessage) []string {
	var list []any
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	var out []string
	for _, e := range list {
		switch x := e.(type) {
		case map[string]any:
			if s, ok := x["name"].(string); ok && s != "" {
				out = append(out, s)
			}
		case string:
			if name := legacySprint(x).Name; name != "" {
				out = append(out, name)
			}
		}
	}
	return out
}

func parseSprintField(body []byte) string {
	var list []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Schema struct {
			Custom string `json:"custom"`
		} `json:"schema"`
	}
	if json.Unmarshal(body, &list) != nil {
		return ""
	}
	for _, f := range list {
		if f.Schema.Custom == "com.pyxis.greenhopper.jira:gh-sprint" {
			return f.ID
		}
	}
	for _, f := range list {
		if strings.EqualFold(f.Name, "Sprint") && strings.HasPrefix(f.ID, "customfield_") {
			return f.ID
		}
	}
	return ""
}

// parseIssueSprints collects the active sprints named in the Sprint field
// of a page of issues, once each, in the order they first appear.
func parseIssueSprints(body []byte, field string) ([]Sprint, error) {
	var page struct {
		Issues []struct {
			Fields map[string]json.RawMessage `json:"fields"`
		} `json:"issues"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, err
	}
	var out []Sprint
	count := map[int]int{}
	for _, iss := range page.Issues {
		for _, s := range sprintValues(iss.Fields[field]) {
			if s.ID == 0 || !strings.EqualFold(s.State, "active") {
				continue
			}
			if count[s.ID] == 0 {
				out = append(out, s)
			}
			count[s.ID]++
		}
	}
	// The sprint holding most of the issues first, and of two as full the
	// newer, as a sprint left open when the next one started is older.
	slices.SortStableFunc(out, func(a, b Sprint) int {
		if d := count[b.ID] - count[a.ID]; d != 0 {
			return d
		}
		return b.ID - a.ID
	})
	return out, nil
}

func sprintValues(raw json.RawMessage) []Sprint {
	var list []any
	if len(raw) == 0 || json.Unmarshal(raw, &list) != nil {
		return nil
	}
	var out []Sprint
	for _, e := range list {
		switch x := e.(type) {
		case map[string]any:
			s := Sprint{}
			if v, ok := x["id"].(float64); ok {
				s.ID = int(v)
			}
			if v, ok := x["boardId"].(float64); ok {
				s.BoardID = int(v)
			}
			s.Name, _ = x["name"].(string)
			s.State, _ = x["state"].(string)
			s.Goal, _ = x["goal"].(string)
			out = append(out, s)
		case string:
			out = append(out, legacySprint(x))
		}
	}
	return out
}

// legacySprint reads "...Sprint@1f[id=4,rapidViewId=7,state=ACTIVE,name=Sprint 4,goal=...,startDate=...]".
// Names and goals may hold commas, so each value runs to the next known key.
func legacySprint(s string) Sprint {
	open := strings.IndexByte(s, '[')
	if open < 0 {
		return Sprint{}
	}
	body := strings.TrimSuffix(s[open+1:], "]")
	keys := []string{"id", "rapidViewId", "state", "name", "goal", "startDate", "endDate", "completeDate", "activatedDate", "sequence", "synced", "autoStartStop", "incompleteIssuesDestinationId"}
	vals := map[string]string{}
	i := 0
	for i < len(body) {
		eq := strings.IndexByte(body[i:], '=')
		if eq < 0 {
			break
		}
		key := body[i : i+eq]
		start := i + eq + 1
		end := len(body)
		for _, k := range keys {
			if j := strings.Index(body[start:], ","+k+"="); j >= 0 && start+j < end {
				end = start + j
			}
		}
		vals[key] = body[start:end]
		i = end + 1
	}
	out := Sprint{Name: vals["name"], State: vals["state"], Goal: vals["goal"]}
	if vals["goal"] == "<null>" {
		out.Goal = ""
	}
	out.ID, _ = strconv.Atoi(vals["id"])
	out.BoardID, _ = strconv.Atoi(vals["rapidViewId"])
	return out
}
