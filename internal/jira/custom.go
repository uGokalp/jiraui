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
			if _, rest, ok := strings.Cut(x, "name="); ok {
				name, _, _ := strings.Cut(rest, ",startDate=")
				name, _, _ = strings.Cut(name, ",goal=")
				name = strings.TrimSuffix(name, "]")
				if name != "" {
					out = append(out, name)
				}
			}
		}
	}
	return out
}
