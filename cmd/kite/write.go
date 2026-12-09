package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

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

// change is one write: what it sends, and how to tell from the issue
// afterwards that it is there.
type change struct {
	action string
	key    string
	fields string
	note   string
	send   func(ctx context.Context) error
	landed func(after jira.Issue) bool
	// differs tells whether the issue read back differs from before; nil
	// means landed tells it, as the change was not there before.
	differs func(after jira.Issue) bool
}

type result struct {
	OK       bool           `json:"ok"`
	Changed  bool           `json:"changed"`
	DryRun   bool           `json:"dryRun,omitempty"`
	Action   string         `json:"action"`
	Key      string         `json:"key"`
	Note     string         `json:"note,omitempty"`
	Warning  string         `json:"warning,omitempty"`
	Requests []jira.Request `json:"requests,omitempty"`
	Issue    any            `json:"issue,omitempty"`
}

// begin checks the write and reads the issue as it is now, from the site.
func (e *env) begin(ctx context.Context, key string) (jira.Issue, error) {
	if err := e.writable(); err != nil {
		return jira.Issue{}, err
	}
	if _, err := pickFields(e.o.fields, "key"); err != nil {
		return jira.Issue{}, err
	}
	iss, etag, _, err := e.client.Issue(ctx, key, "")
	if err != nil {
		return jira.Issue{}, fmt.Errorf("%s: %w", key, err)
	}
	e.saveIssue(iss, etag)
	return iss, nil
}

// reread reads the issue after a change on a fresh clock, as the
// command's own may have run out waiting for the site.
func (e *env) reread(key string) (jira.Issue, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	iss, etag, _, err := e.client.Issue(ctx, key, "")
	if err == nil {
		e.saveIssue(iss, etag)
	}
	return iss, err
}

// settled reports whether a failed send certainly changed nothing: the
// site refused it in words, or never took it.
func settled(err error) bool {
	var ce *cliError
	return errors.As(err, &ce) || errors.Is(err, jira.ErrRejected) || errors.Is(err, jira.ErrForbidden) ||
		errors.Is(err, jira.ErrNotFound) || errors.Is(err, jira.ErrUnauthorized) || errors.Is(err, jira.ErrRedirected)
}

// apply sends a change and decides from the issue itself whether it was
// made, so an answer lost on the way back is not reported as a failure.
func (e *env) apply(ctx context.Context, c change) error {
	if e.client.DryRun {
		if err := c.send(ctx); err != nil {
			return err
		}
		return e.report(result{OK: true, DryRun: true, Action: c.action, Key: c.key, Note: c.note, Requests: e.client.Planned}, nil, c.fields)
	}
	sendErr := c.send(ctx)
	if sendErr != nil && settled(sendErr) {
		return sendErr
	}
	after, err := e.reread(c.key)
	switch {
	case sendErr != nil && err != nil:
		return &cliError{Code: "unknown_outcome", exit: 7,
			Msg:  fmt.Sprintf("the site did not answer the %s (%v), and reading %s back failed too, so it is not known whether it was made", c.action, sendErr, c.key),
			Hint: "read it with `kite issue " + c.key + "` before running the change again"}
	case sendErr != nil && !c.landed(after):
		ce := classify(sendErr)
		return &cliError{Code: ce.Code, exit: ce.exit, Msg: ce.Msg,
			Hint: c.key + " was read back and does not have the change; running the same command again is safe"}
	}
	r := result{OK: true, Action: c.action, Key: c.key, Note: c.note}
	if err != nil {
		r.Changed = true
		r.Warning = fmt.Sprintf("Jira accepted the change, but reading %s back failed (%v), so it is not verified", c.key, err)
		return e.report(r, nil, c.fields)
	}
	landed := c.landed(after)
	r.Changed = landed
	if c.differs != nil {
		r.Changed = c.differs(after)
	}
	switch {
	case sendErr != nil:
		r.Warning = fmt.Sprintf("the site's answer was lost (%v), but %s was read back and has the change", sendErr, c.key)
	case !landed && r.Changed:
		r.Warning = "Jira accepted the change, but the issue read back shows other values; a workflow rule may have changed them"
	case !landed:
		r.Warning = "Jira accepted the change, but the issue read back is as it was; a workflow rule may have undone it"
	case !r.Changed:
		r.Note = strings.TrimSpace(r.Note + " (Jira accepted it, but the issue read back is as it was)")
	}
	return e.report(r, &after, c.fields)
}

// unchanged reports a change that was made already, and sends nothing.
func (e *env) unchanged(action string, iss jira.Issue, note, fields string) error {
	return e.report(result{OK: true, DryRun: e.o.dryRun, Action: action, Key: iss.Key, Note: note}, &iss, fields)
}

func (e *env) report(r result, iss *jira.Issue, fields string) error {
	if iss != nil {
		fs, err := pickFields(e.o.fields, fields)
		if err != nil {
			return err
		}
		rd := e.renderer()
		for _, f := range fs {
			rd.named[f.name] = true
		}
		r.Issue = issueObject(rd, iss, fs)
	}
	enc := json.NewEncoder(e.stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(r)
}

// text reads a value given on the command line: - or @- for stdin, @path
// for a file, otherwise the value itself. Text that merely starts with @,
// such as "@mira can you check", is text.
func (e *env) text(v string) (string, error) {
	var r io.Reader
	switch {
	case v == "-" || v == "@-":
		r = e.stdin
	case strings.HasPrefix(v, "@") && !strings.ContainsAny(v, " \t\n"):
		f, err := os.Open(v[1:])
		if err != nil && os.IsNotExist(err) && !strings.ContainsAny(v, "./") {
			return v, nil
		}
		if err != nil {
			return "", usage("cannot read " + v[1:] + ": " + err.Error() + "; to send text that starts with @, put a space in it or pipe it with -")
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

// norm folds a name for matching: case, spaces and punctuation do not
// count, so "in-review" finds "In Review".
func norm(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func sameText(a, b string) bool {
	return strings.Join(strings.Fields(a), " ") == strings.Join(strings.Fields(b), " ")
}

// newComment reports whether a comment with this text is among after
// and not among before.
func newComment(before, after []jira.Comment, body string) bool {
	seen := map[string]bool{}
	for _, c := range before {
		seen[c.ID] = true
	}
	for _, c := range after {
		if !seen[c.ID] && sameText(c.Body, body) {
			return true
		}
	}
	return false
}

// recentComment finds a comment with this text added in the last while.
func recentComment(list []jira.Comment, body string, within time.Duration) *jira.Comment {
	for i := len(list) - 1; i >= 0; i-- {
		if sameText(list[i].Body, body) && time.Since(list[i].Created) < within {
			return &list[i]
		}
	}
	return nil
}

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
	key := issueKey(args[0])
	before, err := e.begin(ctx, key)
	if err != nil {
		return err
	}
	if e.o.comments == -2 {
		e.o.comments = 1
	}
	const fields = "key,status,commentCount,comments"
	markup := e.markup(body)
	if c := recentComment(before.Comments, markup, 15*time.Minute); c != nil {
		return e.unchanged("comment", before, fmt.Sprintf("the same comment was added at %s; it was not added again", stamp(c.Created)), fields)
	}
	return e.apply(ctx, change{
		action: "comment", key: key, fields: fields,
		send: func(ctx context.Context) error {
			_, err := e.client.AddComment(ctx, key, markup)
			return err
		},
		landed: func(after jira.Issue) bool { return newComment(before.Comments, after.Comments, markup) },
	})
}

func runAssign(ctx context.Context, e *env, args []string) error {
	key := issueKey(args[0])
	before, err := e.begin(ctx, key)
	if err != nil {
		return err
	}
	const fields = "key,status,assignee,assigneeLogin"
	login, display, err := e.assignee(ctx, key, args[1])
	if err != nil {
		return err
	}
	want := ""
	if login != nil {
		want = *login
	}
	if strings.EqualFold(before.Assignee, want) {
		note := "already unassigned"
		if want != "" {
			note = "already assigned to " + display
		}
		return e.unchanged("assign", before, note, fields)
	}
	note := "unassigned"
	if want != "" {
		note = "assigned to " + display
	}
	return e.apply(ctx, change{
		action: "assign", key: key, fields: fields, note: note,
		send:   func(ctx context.Context) error { return e.client.Assign(ctx, key, login) },
		landed: func(after jira.Issue) bool { return strings.EqualFold(after.Assignee, want) },
	})
}

// assignee turns what the caller wrote into a login: me, none, a login, a
// display name or an email, matched exactly against the people who may
// be given the issue. It never guesses between several people.
func (e *env) assignee(ctx context.Context, key, who string) (*string, string, error) {
	who = strings.TrimSpace(who)
	switch strings.ToLower(who) {
	case "none", "nobody", "unassigned", "unassign", "-", "":
		return nil, "", nil
	case "me", "myself", "@me":
		u, _, _, err := e.client.Myself(ctx, "")
		if err != nil {
			return nil, "", err
		}
		return &u.Name, u.Display + " (" + u.Name + ")", nil
	}
	u, err := e.findUser(ctx, key, strings.TrimPrefix(who, "@"), true)
	if err != nil {
		return nil, "", err
	}
	return &u.Name, u.Display + " (" + u.Name + ")", nil
}

func userMatches(u jira.User, q string) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	for _, v := range []string{u.Name, u.Email, u.Display, u.Display + " (" + u.Name + ")"} {
		if v != "" && strings.ToLower(v) == q {
			return true
		}
	}
	return false
}

func userList(us []jira.User) string {
	var parts []string
	for i, u := range us {
		if i == 8 {
			parts = append(parts, "…")
			break
		}
		parts = append(parts, u.Name+" ("+u.Display+")")
	}
	return strings.Join(parts, ", ")
}

// findUser finds exactly one user. assignable limits the search to the
// people who may be given this issue.
func (e *env) findUser(ctx context.Context, key, q string, assignable bool) (jira.User, error) {
	search := func(q string) ([]jira.User, error) {
		if assignable {
			return e.client.AssignableUsers(ctx, key, q)
		}
		return e.client.FindUsers(ctx, q)
	}
	users, err := search(q)
	if err != nil {
		return jira.User{}, err
	}
	if len(users) == 0 && strings.Contains(q, " ") {
		if more, err := search(strings.Fields(q)[0]); err == nil {
			users = more
		}
	}
	var exact []jira.User
	for _, u := range users {
		if userMatches(u, q) {
			exact = append(exact, u)
		}
	}
	switch {
	case len(exact) == 1 && exact[0].Inactive:
		return jira.User{}, &cliError{Code: "invalid_user", exit: 6, Msg: exact[0].Name + " (" + exact[0].Display + ") is deactivated"}
	case len(exact) == 1:
		return exact[0], nil
	case len(exact) > 1:
		return jira.User{}, &cliError{Code: "invalid_user", exit: 6, Msg: fmt.Sprintf("%q matches %d people", q, len(exact)),
			Hint: "pass the login of one: " + userList(exact)}
	}
	if assignable {
		if all, err := e.client.FindUsers(ctx, q); err == nil && slices.ContainsFunc(all, func(u jira.User) bool { return userMatches(u, q) }) {
			return jira.User{}, &cliError{Code: "invalid_user", exit: 6, Msg: fmt.Sprintf("%q may not be given issues in this project", q)}
		}
	}
	hint := "no user matched; pass a login, a full display name or an email"
	if len(users) > 0 {
		hint = "did you mean one of: " + userList(users) + "; pass the login"
	}
	return jira.User{}, &cliError{Code: "invalid_user", exit: 6, Msg: fmt.Sprintf("no user is exactly %q", q), Hint: hint}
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
		t := table{cols: []string{"id", "name", "to", "needs"}}
		for _, tr := range list {
			t.rows = append(t.rows, []any{tr.ID, tr.Name, tr.To, needs(tr, nil)})
		}
		return e.emitTable(t)
	}
	want := strings.Join(args[1:], " ")
	before, err := e.begin(ctx, key)
	if err != nil {
		return err
	}
	const fields = "key,summary,status,resolution,assignee"
	list, err := e.client.Transitions(ctx, key)
	if err != nil {
		return err
	}
	tr, note, err := chooseTransition(list, want, before.Status)
	if err != nil {
		return err
	}
	if tr == nil {
		return e.unchanged("transition", before, note, fields)
	}
	meta := map[string]jira.MetaField{}
	for _, f := range tr.Fields {
		meta[f.ID] = f
	}
	edit, extra, err := e.buildEdit(ctx, key, meta, e.o.sets)
	if err != nil {
		return err
	}
	if len(edit.Update) > 0 || len(extra) > 0 {
		return usage("a move takes field=value for the fields its screen shows; change other fields with `kite edit` after the move")
	}
	if edit.Fields == nil {
		edit.Fields = map[string]any{}
	}
	if filled := fillResolution(*tr, edit.Fields); filled != "" {
		note += "; resolution " + filled
	}
	if len(edit.Fields) == 0 {
		edit.Fields = nil
	}
	err = e.apply(ctx, change{
		action: "transition", key: key, fields: fields, note: note,
		send:   func(ctx context.Context) error { return e.client.Transition(ctx, key, tr.ID, edit.Fields) },
		landed: func(after jira.Issue) bool { return norm(after.Status) == norm(tr.To) },
		differs: func(after jira.Issue) bool {
			return norm(after.Status) != norm(before.Status) || after.Updated.After(before.Updated)
		},
	})
	if errors.Is(err, jira.ErrRejected) {
		ce := classify(err)
		if n := needs(*tr, edit.Fields); n != "" {
			ce.Hint = fmt.Sprintf("the %q move asks for %s; pass each with --set field=value", tr.Name, n)
		}
		return ce
	}
	return err
}

// chooseTransition finds the move the caller meant: its id, its name, or
// the status it leads to. It returns nil when the issue is in that
// status already.
func chooseTransition(list []jira.Transition, want, status string) (*jira.Transition, string, error) {
	w := norm(want)
	for i := range list {
		if list[i].ID == strings.TrimSpace(want) {
			return &list[i], movedNote(list[i], status), nil
		}
	}
	if w == norm(status) {
		return nil, "already in " + status, nil
	}
	for i := range list {
		if norm(list[i].Name) == w {
			return &list[i], movedNote(list[i], status), nil
		}
	}
	var to []*jira.Transition
	for i := range list {
		if norm(list[i].To) == w {
			to = append(to, &list[i])
		}
	}
	if len(to) > 0 {
		best := slices.MinFunc(to, func(a, b *jira.Transition) int { return len(unfilled(*a)) - len(unfilled(*b)) })
		note := movedNote(*best, status)
		if len(to) > 1 {
			note += fmt.Sprintf(" (%d moves lead there; used the one asking for the fewest fields)", len(to))
		}
		return best, note, nil
	}
	var names []string
	for _, t := range list {
		names = append(names, fmt.Sprintf("%s → %s", t.Name, t.To))
	}
	hint := "no move leads anywhere from " + status
	if len(names) > 0 {
		hint = "moves from " + status + ": " + strings.Join(names, "; ")
	}
	return nil, "", &cliError{Code: "invalid_transition", exit: 6,
		Msg: fmt.Sprintf("the issue is in %s, and no move from there is named %q or leads to it", status, want), Hint: hint}
}

func movedNote(t jira.Transition, from string) string {
	return fmt.Sprintf("moved from %s to %s by %q", from, t.To, t.Name)
}

// unfilled lists the fields a move requires that have no default, except
// a resolution kite fills itself.
func unfilled(t jira.Transition) []jira.MetaField {
	var out []jira.MetaField
	for _, f := range t.Fields {
		if !f.Required || f.HasDefault || (f.ID == "resolution" && resolutionFor(f) != "") {
			continue
		}
		out = append(out, f)
	}
	return out
}

// needs describes the fields a move requires that were not given, with
// the values they allow.
func needs(t jira.Transition, given map[string]any) string {
	var parts []string
	for _, f := range t.Fields {
		if _, ok := given[f.ID]; ok || !f.Required || f.HasDefault {
			continue
		}
		p := f.ID
		if f.Name != "" && !strings.EqualFold(f.Name, f.ID) {
			p += " (" + f.Name + ")"
		}
		if len(f.Allowed) > 0 {
			p += ": " + strings.Join(f.Allowed, ", ")
		}
		if v := resolutionFor(f); f.ID == "resolution" && v != "" {
			p += " (kite uses " + v + " if not given)"
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, "; ")
}

func resolutionFor(f jira.MetaField) string {
	for _, want := range []string{"Done", "Fixed"} {
		for _, v := range f.Allowed {
			if strings.EqualFold(v, want) {
				return v
			}
		}
	}
	if len(f.Allowed) == 1 {
		return f.Allowed[0]
	}
	return ""
}

// fillResolution sets the resolution a move to a done status asks for,
// as someone who closes an issue means Done, and returns it.
func fillResolution(t jira.Transition, fields map[string]any) string {
	if _, ok := fields["resolution"]; ok {
		return ""
	}
	for _, f := range t.Fields {
		if f.ID != "resolution" || f.HasDefault || !(f.Required || t.ToCategory == "done") {
			continue
		}
		if v := resolutionFor(f); v != "" {
			fields["resolution"] = map[string]string{"name": v}
			return v
		}
	}
	return ""
}

func runEdit(ctx context.Context, e *env, args []string) error {
	key := issueKey(args[0])
	if len(e.o.sets) == 0 {
		return e.listEditable(ctx, key)
	}
	before, err := e.begin(ctx, key)
	if err != nil {
		return err
	}
	meta, err := e.client.EditMeta(ctx, key)
	if err != nil {
		return err
	}
	edit, extra, err := e.buildEdit(ctx, key, meta, e.o.sets)
	if err != nil {
		return err
	}
	var login *string
	assign := false
	for _, x := range extra {
		if x.name == "assignee" {
			assign, login = true, x.login
		}
	}
	wantLogin := ""
	if login != nil {
		wantLogin = *login
	}
	var held, shown []string
	for id := range edit.Fields {
		shown = append(shown, printable(meta[id]))
	}
	for id := range edit.Update {
		shown = append(shown, printable(meta[id]))
	}
	if assign {
		shown = append(shown, "assignee", "assigneeLogin")
	}
	for id, v := range edit.Fields {
		if holds(decoded(before.Fields[id]), decoded(v)) {
			delete(edit.Fields, id)
			held = append(held, printableName(meta[id]))
		}
	}
	for id, ops := range edit.Update {
		var keep []map[string]any
		for _, op := range ops {
			if !opHeld(before.Fields[id], op) {
				keep = append(keep, op)
			}
		}
		if len(keep) == 0 {
			delete(edit.Update, id)
			held = append(held, printableName(meta[id]))
			continue
		}
		edit.Update[id] = keep
	}
	if assign && strings.EqualFold(before.Assignee, wantLogin) {
		assign = false
		held = append(held, "assignee")
	}
	if len(edit.Fields) == 0 {
		edit.Fields = nil
	}
	if len(edit.Update) == 0 {
		edit.Update = nil
	}
	slices.Sort(held)
	held = slices.Compact(held)
	note := ""
	if len(held) > 0 {
		note = "already set, not sent: " + strings.Join(held, ", ")
	}
	slices.Sort(shown)
	fields := strings.Join(append([]string{"key", "summary", "status"}, slices.Compact(shown)...), ",")
	if edit.Fields == nil && edit.Update == nil && !assign {
		return e.unchanged("edit", before, "the issue already has these values; nothing was sent", fields)
	}
	return e.apply(ctx, change{
		action: "edit", key: key, fields: fields, note: note,
		send: func(ctx context.Context) error {
			if edit.Fields != nil || edit.Update != nil {
				if err := e.client.EditIssue(ctx, key, edit); err != nil {
					return err
				}
			}
			if assign {
				return e.client.Assign(ctx, key, login)
			}
			return nil
		},
		landed: func(after jira.Issue) bool {
			for id, v := range edit.Fields {
				if !holds(decoded(after.Fields[id]), decoded(v)) && !differs(before.Fields[id], after.Fields[id]) {
					return false
				}
			}
			for id, ops := range edit.Update {
				for _, op := range ops {
					if !opHeld(after.Fields[id], op) {
						return false
					}
				}
			}
			return !assign || strings.EqualFold(after.Assignee, wantLogin)
		},
		differs: func(after jira.Issue) bool {
			for id := range edit.Fields {
				if differs(before.Fields[id], after.Fields[id]) {
					return true
				}
			}
			for id := range edit.Update {
				if differs(before.Fields[id], after.Fields[id]) {
					return true
				}
			}
			return assign && !strings.EqualFold(before.Assignee, after.Assignee)
		},
	})
}

// opHeld reports whether an add is in the list already, or a remove is
// not in it.
func opHeld(raw json.RawMessage, op map[string]any) bool {
	list, _ := decoded(raw).([]any)
	if v, ok := op["add"]; ok {
		return contains(list, decoded(v))
	}
	if v, ok := op["remove"]; ok {
		return !contains(list, decoded(v))
	}
	return false
}

func printableName(f jira.MetaField) string {
	if p := printable(f); p != "extra" {
		return p
	}
	return f.ID
}

// listEditable prints the fields this user may change on the issue, with
// their types and the values they allow.
func (e *env) listEditable(ctx context.Context, key string) error {
	if err := e.connect(true); err != nil {
		return err
	}
	meta, err := e.client.EditMeta(ctx, key)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(meta))
	for id := range meta {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int {
		return strings.Compare(strings.ToLower(meta[a].Name), strings.ToLower(meta[b].Name))
	})
	t := table{cols: []string{"field", "name", "type", "allows"}}
	for _, id := range ids {
		f := meta[id]
		typ := f.Type
		if f.Type == "array" {
			typ = "list of " + f.Items
			if slices.Contains(f.Operations, "add") {
				typ += " (+= -=)"
			}
		}
		vals := f.Allowed
		if len(vals) > 12 {
			vals = append(vals[:12:12], fmt.Sprintf("… %d more", len(f.Allowed)-12))
		}
		t.rows = append(t.rows, []any{id, f.Name, typ, strings.Join(vals, ", ")})
	}
	return e.emitTable(t)
}

// printable is the kite field that shows a Jira field.
func printable(f jira.MetaField) string {
	switch {
	case f.ID == "duedate":
		return "due"
	case strings.Contains(f.Custom, "gh-epic-link"):
		return "epic"
	case strings.Contains(f.Custom, "gh-sprint"):
		return "sprints"
	case norm(f.Name) == "storypoints" || norm(f.Name) == "storypointestimate":
		return "storyPoints"
	}
	if _, ok := fieldByName(f.ID); ok {
		return f.ID
	}
	return "extra"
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

var aliases = map[string]string{
	"due": "duedate", "label": "labels", "component": "components",
	"fixversion": "fixVersions", "fixversions": "fixVersions", "fixfor": "fixVersions",
	"version": "versions", "affectsversion": "versions", "affectsversions": "versions",
}

// findField finds a field on the screen by id, name or a common alias,
// such as storyPoints, epic, sprint or due.
func findField(meta map[string]jira.MetaField, name string) (jira.MetaField, bool) {
	if f, ok := meta[name]; ok {
		return f, true
	}
	n := norm(name)
	if f, ok := meta[aliases[n]]; ok {
		return f, true
	}
	ids := make([]string, 0, len(meta))
	for id := range meta {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		f := meta[id]
		fn := norm(f.Name)
		switch {
		case norm(f.ID) == n, fn == n, fn == n+"s":
		case (n == "storypoints" || n == "points") && (fn == "storypoints" || fn == "storypointestimate"):
		case (n == "epic" || n == "epiclink") && strings.Contains(f.Custom, "gh-epic-link"):
		case n == "sprint" && strings.Contains(f.Custom, "gh-sprint"):
		default:
			continue
		}
		return f, true
	}
	return jira.MetaField{}, false
}

// special is a --set that does not go in the edit itself.
type special struct {
	name  string
	login *string
}

// buildEdit turns --set values into an edit, typing each value as the
// screen's field asks: a number, a date, an option it allows, a user.
func (e *env) buildEdit(ctx context.Context, key string, meta map[string]jira.MetaField, sets []string) (jira.Edit, []special, error) {
	edit := jira.Edit{Fields: map[string]any{}, Update: map[string][]map[string]any{}}
	var extra []special
	for _, raw := range sets {
		s, err := parseSet(raw)
		if err != nil {
			return edit, nil, err
		}
		value, err := e.text(s.value)
		if err != nil {
			return edit, nil, err
		}
		switch norm(s.name) {
		case "status":
			return edit, nil, usage("status changes with a move: kite transition " + key + " " + strconv.Quote(value))
		case "comment", "comments":
			return edit, nil, usage("add a comment with: kite comment " + key + " TEXT")
		case "assignee":
			if s.op != "=" {
				return edit, nil, usage("assignee takes assignee=login")
			}
			login, _, err := e.assignee(ctx, key, value)
			if err != nil {
				return edit, nil, err
			}
			extra = append(extra, special{name: "assignee", login: login})
			continue
		}
		f, ok := findField(meta, s.name)
		if !ok {
			return edit, nil, e.noField(ctx, meta, s.name)
		}
		if s.op != "=" {
			if f.Type != "array" {
				return edit, nil, usage(s.name + " holds one value; use " + s.name + "=value")
			}
			verb := map[string]string{"+=": "add", "-=": "remove"}[s.op]
			if len(f.Operations) > 0 && !slices.Contains(f.Operations, verb) {
				return edit, nil, usage(fmt.Sprintf("%s cannot %s one value here; set the whole list with %s=a,b", f.Name, verb, s.name))
			}
			for _, item := range splitList(value) {
				v, err := e.item(ctx, key, f, item, verb == "add")
				if err != nil {
					return edit, nil, err
				}
				edit.Update[f.ID] = append(edit.Update[f.ID], map[string]any{verb: v})
			}
			continue
		}
		v, err := e.coerce(ctx, key, f, value)
		if err != nil {
			return edit, nil, err
		}
		edit.Fields[f.ID] = v
	}
	if len(edit.Fields) == 0 {
		edit.Fields = nil
	}
	if len(edit.Update) == 0 {
		edit.Update = nil
	}
	return edit, extra, nil
}

func (e *env) noField(ctx context.Context, meta map[string]jira.MetaField, name string) error {
	var names []string
	for _, f := range meta {
		names = append(names, f.Name)
	}
	slices.Sort(names)
	hint := "fields it takes: " + strings.Join(names, ", ")
	if len(names) == 0 {
		hint = "it takes no fields"
	}
	if ids, err := e.client.FieldIDs(ctx); err == nil {
		if _, ok := ids[strings.ToLower(name)]; ok {
			return &cliError{Code: "rejected", exit: 6, Msg: fmt.Sprintf("%q exists, but this screen does not show it, so Jira would refuse it", name), Hint: hint}
		}
	}
	return usage(fmt.Sprintf("no field named %q on this screen; %s", name, hint))
}

// allowed finds v among the values a field allows, ignoring case.
func allowed(f jira.MetaField, v string) (string, error) {
	if len(f.Allowed) == 0 {
		return v, nil
	}
	for _, a := range f.Allowed {
		if strings.EqualFold(a, v) {
			return a, nil
		}
	}
	for _, a := range f.Allowed {
		if norm(a) == norm(v) {
			return a, nil
		}
	}
	list := f.Allowed
	if len(list) > 30 {
		list = append(list[:30:30], "…")
	}
	return "", usage(fmt.Sprintf("%s does not allow %q; it allows: %s", f.Name, v, strings.Join(list, ", ")))
}

// item types one value of a list field.
func (e *env) item(ctx context.Context, key string, f jira.MetaField, v string, check bool) (any, error) {
	switch f.Items {
	case "string":
		if f.ID == "labels" && strings.ContainsAny(v, " \t") {
			return nil, usage(fmt.Sprintf("a label cannot hold spaces: %q; use dashes", v))
		}
		return v, nil
	case "user":
		u, err := e.findUser(ctx, key, v, false)
		if err != nil {
			return nil, err
		}
		return map[string]string{"name": u.Name}, nil
	}
	if check {
		var err error
		if v, err = allowed(f, v); err != nil {
			return nil, err
		}
	}
	if f.Items == "option" {
		return map[string]string{"value": v}, nil
	}
	return map[string]string{"name": v}, nil
}

// coerce types the value of a field=value.
func (e *env) coerce(ctx context.Context, key string, f jira.MetaField, value string) (any, error) {
	v := strings.TrimSpace(value)
	textual := f.Type == "string" || f.ID == "description" || f.ID == "environment"
	if v == "" && !textual {
		return nil, nil
	}
	switch {
	case f.ID == "description" || f.ID == "environment" || strings.HasSuffix(f.Custom, ":textarea"):
		return e.markup(value), nil
	case strings.Contains(f.Custom, "gh-epic-link"):
		return strings.ToUpper(v), nil
	case strings.Contains(f.Custom, "gh-sprint"):
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, usage(f.Name + " takes a sprint id; `kite sprints` lists them")
		}
		return n, nil
	case f.Type == "string":
		return value, nil
	case f.Type == "number":
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return nil, usage(f.Name + " takes a number, got " + strconv.Quote(v))
		}
		return n, nil
	case f.Type == "date":
		t, err := parseWhen(v)
		if err != nil {
			return nil, usage(f.Name + " takes a date such as 2026-12-31, today or +3d; empty clears it")
		}
		return t.Format(time.DateOnly), nil
	case f.Type == "datetime":
		t, err := parseWhen(v)
		if err != nil {
			return nil, usage(f.Name + " takes a time such as 2026-12-31T17:00 or 2026-12-31")
		}
		return t.Format("2006-01-02T15:04:05.000-0700"), nil
	case f.Type == "user":
		u, err := e.findUser(ctx, key, v, false)
		if err != nil {
			return nil, err
		}
		return map[string]string{"name": u.Name}, nil
	case f.Type == "array":
		items := splitList(value)
		out := make([]any, 0, len(items))
		for _, it := range items {
			x, err := e.item(ctx, key, f, it, true)
			if err != nil {
				return nil, err
			}
			out = append(out, x)
		}
		return out, nil
	case f.Type == "option" || f.Type == "option-with-child":
		a, err := allowed(f, v)
		if err != nil {
			return nil, err
		}
		return map[string]string{"value": a}, nil
	case len(f.Allowed) > 0 || slices.Contains([]string{"priority", "resolution", "version", "component", "securitylevel", "issuetype"}, f.Type):
		a, err := allowed(f, v)
		if err != nil {
			return nil, err
		}
		return map[string]string{"name": a}, nil
	}
	return jsonOrText(value), nil
}

// parseWhen reads a date or time: 2026-12-31, 2026-12-31T17:00, RFC 3339,
// today, tomorrow, or +3d / +2w from today.
func parseWhen(v string) (time.Time, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	switch strings.ToLower(v) {
	case "today":
		return today, nil
	case "tomorrow":
		return today.AddDate(0, 0, 1), nil
	}
	if len(v) > 2 && v[0] == '+' {
		if n, err := strconv.Atoi(v[1 : len(v)-1]); err == nil {
			switch v[len(v)-1] {
			case 'd':
				return today.AddDate(0, 0, n), nil
			case 'w':
				return today.AddDate(0, 0, 7*n), nil
			}
		}
	}
	for _, layout := range []string{time.DateOnly, "2006-01-02T15:04", "2006-01-02 15:04", time.RFC3339, "2006-01-02T15:04:05.000-0700"} {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("not a date")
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
