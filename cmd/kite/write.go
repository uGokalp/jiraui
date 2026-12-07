package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"kite/internal/jira"
	"kite/internal/wiki"
)

// writable connects for a change. A dry run records the requests instead
// of sending them, so it needs no permission; a real change needs
// KITE_WRITE=1, the app's setting, or the sample site.
func (e *env) writable() error {
	if err := e.connect(true); err != nil {
		return err
	}
	if e.o.dryRun {
		e.client.DryRun = true
		return nil
	}
	switch strings.ToLower(os.Getenv("KITE_WRITE")) {
	case "1", "true", "yes":
		return nil
	case "0", "false", "no":
	default:
		if e.conn.CLIWrites || e.client.SampleRT != nil {
			return nil
		}
	}
	return &cliError{Code: "writes_off", exit: 6, Msg: "kite may not change issues on this site",
		Hint: "turn on Kite → Settings → Let kite change issues, or set KITE_WRITE=1; --dry-run shows the change without either"}
}

// done prints what a change did: the requests of a dry run, or the issue
// as it is now, with the fields the change was about.
func (e *env) done(ctx context.Context, key string, fields string) error {
	if e.client.DryRun {
		enc := json.NewEncoder(e.stdout)
		enc.SetEscapeHTML(false)
		return enc.Encode(map[string]any{"dryRun": true, "requests": e.client.Planned})
	}
	iss, etag, _, err := e.client.Issue(ctx, key, "")
	if err != nil {
		return fmt.Errorf("the change was made, but reading %s back failed: %w", key, err)
	}
	e.saveIssue(iss, etag)
	if e.o.fields == "" {
		e.o.fields = fields
	}
	fs, err := pickFields(e.o.fields, fields)
	if err != nil {
		return err
	}
	return e.emitIssues([]jira.Issue{iss}, fs, "json")
}

// text reads a value given on the command line: @file, @- or - for
// stdin, otherwise the value itself.
func (e *env) text(v string) (string, error) {
	var r io.Reader
	switch {
	case v == "-" || v == "@-":
		r = e.stdin
	case strings.HasPrefix(v, "@"):
		f, err := os.Open(v[1:])
		if err != nil {
			return "", usage(err.Error())
		}
		defer f.Close()
		r = f
	default:
		return v, nil
	}
	b, err := io.ReadAll(io.LimitReader(r, 1<<20))
	return strings.TrimRight(string(b), "\n"), err
}

func (e *env) markup(md string) string {
	if e.o.wiki {
		return md
	}
	return wiki.FromMarkdown(md)
}

func issueKey(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func runComment(ctx context.Context, e *env, args []string) error {
	src := "-"
	if len(args) > 1 {
		src = strings.Join(args[1:], " ")
	}
	body, err := e.text(src)
	if err != nil {
		return err
	}
	if strings.TrimSpace(body) == "" {
		return usage("the comment is empty; pass it as an argument, or - to read stdin")
	}
	if err := e.writable(); err != nil {
		return err
	}
	key := issueKey(args[0])
	if _, err := e.client.AddComment(ctx, key, e.markup(body)); err != nil {
		return err
	}
	if e.o.comments == -2 {
		e.o.comments = 1
	}
	return e.done(ctx, key, "key,status,commentCount,comments")
}

func runAssign(ctx context.Context, e *env, args []string) error {
	if err := e.writable(); err != nil {
		return err
	}
	key := issueKey(args[0])
	var login *string
	switch who := strings.TrimSpace(args[1]); strings.ToLower(who) {
	case "none", "unassigned", "-":
	case "me":
		u, _, _, err := e.client.Myself(ctx, "")
		if err != nil {
			return err
		}
		login = &u.Name
	default:
		login = &who
	}
	if err := e.client.Assign(ctx, key, login); err != nil {
		return err
	}
	return e.done(ctx, key, "key,status,assignee,assigneeLogin,updated")
}

func runEdit(ctx context.Context, e *env, args []string) error {
	if len(e.o.sets) == 0 {
		return usage("edit needs at least one --set field=value; `kite schema` lists the fields")
	}
	if err := e.writable(); err != nil {
		return err
	}
	key := issueKey(args[0])
	edit, touched, err := e.buildEdit(ctx, e.o.sets)
	if err != nil {
		return err
	}
	if err := e.client.EditIssue(ctx, key, edit); err != nil {
		return err
	}
	return e.done(ctx, key, "key,summary,status,updated,"+strings.Join(touched, ","))
}

func runTransition(ctx context.Context, e *env, args []string) error {
	key := issueKey(args[0])
	if len(args) == 1 {
		if err := e.connect(true); err != nil {
			return err
		}
		list, err := e.client.Transitions(ctx, key)
		if err != nil {
			return err
		}
		t := table{cols: []string{"id", "name", "to", "required"}}
		for _, tr := range list {
			t.rows = append(t.rows, []any{tr.ID, tr.Name, tr.To, tr.Required})
		}
		return e.emitTable(t)
	}
	if err := e.writable(); err != nil {
		return err
	}
	want := strings.Join(args[1:], " ")
	list, err := e.client.Transitions(ctx, key)
	if err != nil {
		return err
	}
	tr, err := pickTransition(list, want)
	if err != nil {
		return err
	}
	edit, _, err := e.buildEdit(ctx, e.o.sets)
	if err != nil {
		return err
	}
	if len(edit.Update) > 0 {
		return usage("a transition takes field=value; use kite edit to add to or remove from a list")
	}
	for _, id := range tr.Required {
		if _, ok := edit.Fields[id]; !ok {
			return &cliError{Code: "rejected", exit: 6, Msg: fmt.Sprintf("%q needs %s", tr.Name, strings.Join(tr.Required, ", ")),
				Hint: "pass each with --set, such as --set resolution=Done"}
		}
	}
	if err := e.client.Transition(ctx, key, tr.ID, edit.Fields); err != nil {
		return err
	}
	return e.done(ctx, key, "key,summary,status,resolution,updated")
}

// pickTransition finds a move by its name, the status it leads to, or its id.
func pickTransition(list []jira.Transition, want string) (jira.Transition, error) {
	var found []jira.Transition
	for _, t := range list {
		if strings.EqualFold(t.Name, want) || strings.EqualFold(t.To, want) || t.ID == want {
			found = append(found, t)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	if i := slices.IndexFunc(found, func(t jira.Transition) bool { return strings.EqualFold(t.Name, want) }); len(found) > 1 && i >= 0 {
		return found[i], nil
	}
	var names []string
	for _, t := range list {
		names = append(names, fmt.Sprintf("%s → %s", t.Name, t.To))
	}
	msg := "no move named " + strconv.Quote(want) + " from this status"
	if len(found) > 1 {
		msg = strconv.Quote(want) + " matches more than one move; use its id"
	}
	hint := "this issue has no moves"
	if len(names) > 0 {
		hint = "moves: " + strings.Join(names, "; ")
	}
	return jira.Transition{}, &cliError{Code: "invalid_transition", exit: 6, Msg: msg, Hint: hint}
}

// setOp is one --set: field, operator (=, += or -=) and value.
type setOp struct {
	name, op, value string
}

func parseSet(s string) (setOp, error) {
	i := strings.IndexByte(s, '=')
	if i <= 0 {
		return setOp{}, usage("--set takes field=value, got " + strconv.Quote(s))
	}
	name, op := s[:i], "="
	if strings.HasSuffix(name, "+") || strings.HasSuffix(name, "-") {
		op = name[len(name)-1:] + "="
		name = name[:len(name)-1]
	}
	return setOp{strings.TrimSpace(name), op, s[i+1:]}, nil
}

var listIDs = map[string]string{"labels": "labels", "components": "components", "fixversions": "fixVersions", "versions": "versions"}

// buildEdit turns --set values into an edit, and returns the printable
// fields it touches.
func (e *env) buildEdit(ctx context.Context, sets []string) (jira.Edit, []string, error) {
	edit := jira.Edit{Fields: map[string]any{}, Update: map[string][]map[string]any{}}
	var touched []string
	var ids map[string]string
	fieldID := func(name string) (string, error) {
		if ids == nil {
			m, err := e.client.FieldIDs(ctx)
			if err != nil {
				return "", err
			}
			ids = m
		}
		if id, ok := ids[strings.ToLower(name)]; ok {
			return id, nil
		}
		return "", usage("this site has no field named " + strconv.Quote(name))
	}
	for _, raw := range sets {
		s, err := parseSet(raw)
		if err != nil {
			return edit, nil, err
		}
		value, err := e.text(s.value)
		if err != nil {
			return edit, nil, err
		}
		key := strings.ToLower(s.name)
		if id, ok := listIDs[key]; ok {
			items := splitList(value)
			wrap := func(v string) any {
				if id == "labels" {
					return v
				}
				return map[string]string{"name": v}
			}
			switch s.op {
			case "=":
				vals := make([]any, len(items))
				for i, v := range items {
					vals[i] = wrap(v)
				}
				edit.Fields[id] = vals
			default:
				verb := map[string]string{"+=": "add", "-=": "remove"}[s.op]
				for _, v := range items {
					edit.Update[id] = append(edit.Update[id], map[string]any{verb: wrap(v)})
				}
			}
			touched = append(touched, id)
			continue
		}
		if s.op != "=" {
			return edit, nil, usage(s.name + " is not a list; use " + s.name + "=value")
		}
		switch key {
		case "summary":
			edit.Fields["summary"] = value
			touched = append(touched, "summary")
		case "description", "environment":
			edit.Fields[key] = e.markup(value)
			touched = append(touched, key)
		case "priority", "resolution":
			edit.Fields[key] = map[string]string{"name": value}
			touched = append(touched, key)
		case "assignee":
			edit.Fields["assignee"] = map[string]any{"name": nullable(value)}
			touched = append(touched, "assignee")
		case "due", "duedate":
			if value != "" {
				if _, err := time.Parse(time.DateOnly, value); err != nil {
					return edit, nil, usage("due takes a date such as 2026-12-31, or nothing to clear it")
				}
			}
			edit.Fields["duedate"] = nullable(value)
			touched = append(touched, "due")
		case "storypoints", "story points":
			id, err := storyPointsID(fieldID)
			if err != nil {
				return edit, nil, err
			}
			if value == "" {
				edit.Fields[id] = nil
			} else {
				n, err := strconv.ParseFloat(value, 64)
				if err != nil {
					return edit, nil, usage("storyPoints takes a number")
				}
				edit.Fields[id] = n
			}
			touched = append(touched, "storyPoints")
		case "epic", "epic link":
			id, err := fieldID("Epic Link")
			if err != nil {
				return edit, nil, err
			}
			edit.Fields[id] = nullable(strings.ToUpper(value))
			touched = append(touched, "epic")
		default:
			id := s.name
			if !strings.HasPrefix(key, "customfield_") {
				if id, err = fieldID(s.name); err != nil {
					return edit, nil, err
				}
			}
			edit.Fields[id] = jsonOrText(value)
			touched = append(touched, "extra")
		}
	}
	if len(edit.Fields) == 0 {
		edit.Fields = nil
	}
	if len(edit.Update) == 0 {
		edit.Update = nil
	}
	return edit, slices.Compact(touched), nil
}

func storyPointsID(fieldID func(string) (string, error)) (string, error) {
	if id, err := fieldID("Story Points"); err == nil {
		return id, nil
	}
	return fieldID("Story point estimate")
}

func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// jsonOrText sends a value that reads as JSON (an object, list, number or
// quoted string) as it is, and anything else as text.
func jsonOrText(v string) any {
	t := strings.TrimSpace(v)
	if t != "" && strings.ContainsRune(`{["-0123456789tfn`, rune(t[0])) {
		var out any
		if json.Unmarshal([]byte(t), &out) == nil {
			return out
		}
	}
	return v
}
