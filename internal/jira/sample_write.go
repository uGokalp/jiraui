package jira

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

type sampleMove struct {
	id, name, to, cat string
	needsResolution   bool
}

var sampleMoves = []sampleMove{
	{"11", "Start Progress", "In Progress", "indeterminate", false},
	{"21", "Send to Review", "In Review", "indeterminate", false},
	{"31", "Done", "Done", "done", true},
	{"41", "Reopen", "To Do", "new", false},
}

var sampleResolutions = []string{"Done", "Fixed", "Won't Do", "Duplicate"}

// errInvalid is a change the sample site refuses, answered as 400 with
// the field it is about.
type errInvalid struct{ field, msg string }

func (e errInvalid) Error() string { return e.msg }

func rejected(field, msg string) error { return errInvalid{field, msg} }

func sampleWrite(req *http.Request) ([]byte, int, error) {
	path := strings.TrimPrefix(req.URL.Path, "/rest/api/2/issue/")
	if path == req.URL.Path {
		return nil, http.StatusNotFound, nil
	}
	key, action, _ := strings.Cut(path, "/")
	var body map[string]json.RawMessage
	if req.Body != nil {
		raw, _ := io.ReadAll(req.Body)
		if len(raw) > 0 && json.Unmarshal(raw, &body) != nil {
			return []byte(`{"errorMessages":["The request body is not JSON."]}`), http.StatusBadRequest, nil
		}
	}
	var out []byte
	code := http.StatusNoContent
	found, err := editSeed(key, func(s *seed) error {
		switch {
		case req.Method == http.MethodPost && action == "comment":
			var text string
			if json.Unmarshal(body["body"], &text) != nil || strings.TrimSpace(text) == "" {
				return rejected("comment", "Comment body can not be empty!")
			}
			c := Comment{ID: fmt.Sprint(20000 + len(s.Comments)), Author: "Mira Chen", Body: text, Created: time.Now().UTC().Truncate(time.Second)}
			s.Comments = append(slices.Clone(s.Comments), c)
			s.CommentTotal = len(s.Comments)
			out, _ = json.Marshal(sampleComment{ID: c.ID, Body: c.Body, Created: formatTime(c.Created), Author: newSampleUser("mchen", "Mira Chen")})
			code = http.StatusCreated
			return nil
		case req.Method == http.MethodPost && action == "transitions":
			return sampleTransition(s, body)
		case req.Method == http.MethodPut && action == "assignee":
			var login *string
			if err := json.Unmarshal(body["name"], &login); err != nil {
				return rejected("assignee", "name must be a user name or null")
			}
			if login == nil {
				s.Assignee, s.AssigneeName = "", ""
				return nil
			}
			for display, l := range sampleLogins {
				if l == *login {
					s.Assignee, s.AssigneeName = l, display
					return nil
				}
			}
			return rejected("assignee", fmt.Sprintf("User '%s' does not exist.", *login))
		case req.Method == http.MethodPut && action == "":
			return sampleEdit(s, body)
		}
		return errors.ErrUnsupported
	})
	var inv errInvalid
	switch {
	case !found || errors.Is(err, errors.ErrUnsupported):
		return nil, http.StatusNotFound, nil
	case errors.As(err, &inv):
		b, _ := json.Marshal(map[string]any{"errorMessages": []string{}, "errors": map[string]string{inv.field: inv.msg}})
		return b, http.StatusBadRequest, nil
	case err != nil:
		return nil, 0, err
	}
	return out, code, nil
}

func sampleTransitions(s seed) []sampleMove {
	var out []sampleMove
	for _, m := range sampleMoves {
		if m.to != s.Status {
			out = append(out, m)
		}
	}
	return out
}

func sampleTransitionsBody(key string) ([]byte, int, error) {
	s, ok := sampleSeedByKey(key)
	if !ok {
		return nil, http.StatusNotFound, nil
	}
	var list []map[string]any
	for _, m := range sampleTransitions(s) {
		t := map[string]any{"id": m.id, "name": m.name, "to": map[string]any{"name": m.to, "statusCategory": map[string]string{"key": m.cat}}, "fields": map[string]any{}}
		if m.needsResolution {
			t["fields"] = map[string]any{"resolution": map[string]any{
				"required": true, "name": "Resolution", "hasDefaultValue": false,
				"schema":        map[string]string{"type": "resolution", "system": "resolution"},
				"allowedValues": named(sampleResolutions), "operations": []string{"set"},
			}}
		}
		list = append(list, t)
	}
	b, err := json.Marshal(map[string]any{"transitions": list})
	return b, http.StatusOK, err
}

func named(list []string) []map[string]string {
	out := make([]map[string]string, len(list))
	for i, v := range list {
		out[i] = map[string]string{"id": fmt.Sprint(i + 1), "name": v}
	}
	return out
}

var samplePriorities = []string{"Highest", "High", "Medium", "Low", "Lowest"}

func sampleEditMeta(key string) ([]byte, int, error) {
	s, ok := sampleSeedByKey(key)
	if !ok {
		return nil, http.StatusNotFound, nil
	}
	field := func(name, typ, items, system, custom string, allowed []map[string]string, ops ...string) map[string]any {
		schema := map[string]string{"type": typ}
		for k, v := range map[string]string{"items": items, "system": system, "custom": custom} {
			if v != "" {
				schema[k] = v
			}
		}
		f := map[string]any{"required": name == "Summary", "name": name, "schema": schema, "operations": ops}
		if allowed != nil {
			f["allowedValues"] = allowed
		}
		return f
	}
	components := []string{}
	if s.ProjectKey == "PLAT" {
		components = []string{"Exports", "Search", "Workers"}
	}
	fields := map[string]any{
		"summary":           field("Summary", "string", "", "summary", "", nil, "set"),
		"description":       field("Description", "string", "", "description", "", nil, "set"),
		"environment":       field("Environment", "string", "", "environment", "", nil, "set"),
		"priority":          field("Priority", "priority", "", "priority", "", named(samplePriorities), "set"),
		"duedate":           field("Due Date", "date", "", "duedate", "", nil, "set"),
		"labels":            field("Labels", "array", "string", "labels", "", nil, "add", "set", "remove"),
		"components":        field("Component/s", "array", "component", "components", "", named(components), "add", "set", "remove"),
		"fixVersions":       field("Fix Version/s", "array", "version", "fixVersions", "", named([]string{"2.4", "2.5"}), "set", "add", "remove"),
		"assignee":          field("Assignee", "user", "", "assignee", "", nil, "set"),
		"customfield_10002": field("Story Points", "number", "", "", "com.atlassian.jira.plugin.system.customfieldtypes:float", nil, "set"),
		"customfield_10008": field("Epic Link", "any", "", "", "com.pyxis.greenhopper.jira:gh-epic-link", nil, "set"),
	}
	b, err := json.Marshal(map[string]any{"fields": fields})
	return b, http.StatusOK, err
}

func sampleUserSearch(q string) []map[string]any {
	q = strings.ToLower(q)
	out := []map[string]any{}
	for display, login := range sampleLogins {
		email := login + "@kite.test"
		if q == "" || strings.HasPrefix(strings.ToLower(login), q) || strings.HasPrefix(email, q) || slices.ContainsFunc(strings.Fields(strings.ToLower(display)), func(w string) bool { return strings.HasPrefix(w, q) }) || strings.HasPrefix(strings.ToLower(display), q) {
			out = append(out, map[string]any{"name": login, "key": login, "displayName": display, "emailAddress": email, "active": true})
		}
	}
	slices.SortFunc(out, func(a, b map[string]any) int { return strings.Compare(a["name"].(string), b["name"].(string)) })
	return out
}

func sampleTransition(s *seed, body map[string]json.RawMessage) error {
	var req struct {
		Transition struct {
			ID string `json:"id"`
		} `json:"transition"`
	}
	raw, _ := json.Marshal(body)
	_ = json.Unmarshal(raw, &req)
	for _, m := range sampleTransitions(*s) {
		if m.id != req.Transition.ID {
			continue
		}
		var fields struct {
			Resolution *struct {
				Name string `json:"name"`
			} `json:"resolution"`
		}
		_ = json.Unmarshal(body["fields"], &fields)
		res := ""
		if fields.Resolution != nil {
			res = fields.Resolution.Name
		}
		if m.needsResolution && res == "" {
			return rejected("resolution", "Resolution is required.")
		}
		if res != "" && !slices.Contains(sampleResolutions, res) {
			return rejected("resolution", fmt.Sprintf("Resolution '%s' does not exist.", res))
		}
		s.Status, s.StatusCategory, s.Resolution = m.to, m.cat, res
		return nil
	}
	return rejected("transition", "It seems that you have tried to perform a workflow operation ("+req.Transition.ID+") that is not valid for the current state of this issue.")
}

func sampleEdit(s *seed, body map[string]json.RawMessage) error {
	var fields map[string]json.RawMessage
	var update map[string][]map[string]json.RawMessage
	_ = json.Unmarshal(body["fields"], &fields)
	_ = json.Unmarshal(body["update"], &update)
	str := func(raw json.RawMessage) (string, bool) {
		var v *string
		if json.Unmarshal(raw, &v) != nil {
			return "", false
		}
		if v == nil {
			return "", true
		}
		return *v, true
	}
	named := func(raw json.RawMessage) string {
		var v struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &v) == nil && v.Name != "" {
			return v.Name
		}
		s, _ := str(raw)
		return s
	}
	list := func(raw json.RawMessage) ([]string, bool) {
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return nil, false
		}
		out := []string{}
		for _, it := range items {
			out = append(out, named(it))
		}
		return out, true
	}
	for id, raw := range fields {
		bad := rejected(id, fmt.Sprintf("Field '%s' cannot be set. It is not on the appropriate screen, or unknown.", id))
		switch id {
		case "summary":
			v, ok := str(raw)
			if !ok || strings.TrimSpace(v) == "" {
				return rejected(id, "You must specify a summary of the issue.")
			}
			s.Summary = v
		case "description", "environment":
			v, ok := str(raw)
			if !ok {
				return bad
			}
			if id == "description" {
				s.Description = v
			} else {
				s.Environment = v
			}
		case "priority":
			s.Priority = named(raw)
		case "duedate":
			v, ok := str(raw)
			if !ok {
				return bad
			}
			if v == "" {
				s.Due = time.Time{}
				continue
			}
			t, err := time.Parse(time.DateOnly, v)
			if err != nil {
				return rejected(id, "Error parsing date string: "+v)
			}
			s.Due = t
		case "labels", "components", "fixVersions":
			v, ok := list(raw)
			if !ok {
				return bad
			}
			setList(s, id, v)
		case "customfield_10002":
			var n *float64
			if json.Unmarshal(raw, &n) != nil {
				return rejected(id, "Story Points must be a number.")
			}
			s.StoryPoints = ""
			if n != nil {
				s.StoryPoints = strings.TrimSuffix(fmt.Sprintf("%g", *n), ".0")
			}
		case "customfield_10008":
			v, ok := str(raw)
			if !ok {
				return bad
			}
			s.EpicKey = v
		default:
			return bad
		}
	}
	for id, ops := range update {
		if id != "labels" && id != "components" && id != "fixVersions" {
			return rejected(id, fmt.Sprintf("Field '%s' cannot be updated with add or remove.", id))
		}
		cur := slices.Clone(getList(s, id))
		for _, op := range ops {
			for verb, raw := range op {
				switch verb {
				case "add":
					if v := named(raw); !slices.Contains(cur, v) {
						cur = append(cur, v)
					}
				case "remove":
					v := named(raw)
					cur = slices.DeleteFunc(cur, func(x string) bool { return x == v })
				case "set":
					v, _ := list(raw)
					cur = v
				default:
					return rejected(id, "Unknown operation "+verb)
				}
			}
		}
		setList(s, id, cur)
	}
	return nil
}

func getList(s *seed, id string) []string {
	switch id {
	case "labels":
		return s.Labels
	case "components":
		return s.Components
	}
	return s.FixVersions
}

func setList(s *seed, id string, v []string) {
	switch id {
	case "labels":
		s.Labels = v
	case "components":
		s.Components = v
	default:
		s.FixVersions = v
	}
}
