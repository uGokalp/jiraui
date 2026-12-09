package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"kite/internal/catalog"
	"kite/internal/jira"
	"kite/internal/skill"
)

type command struct {
	name    string
	args    string
	doc     string
	more    string
	minArgs int
	maxArgs int
	flags   []string
	run     func(ctx context.Context, e *env, args []string) error
}

const writeMore = "Prints one JSON line: {ok, changed, action, key, note, warning, issue}. changed is true only when the issue read back differs from before; values it already holds are not sent. " +
	"kite reads the issue back after sending, so ok means the change is on the issue, even if the site's answer was lost (then warning says so). " +
	"Needs KITE_WRITE=1 or Kite → Settings → Let kite change issues; --dry-run prints the requests instead."

var listFlags = []string{"fields", "format", "out", "limit", "all", "description", "comments"}

var commands []command

func init() {
	commands = []command{
		{name: "issue", args: "KEY...", minArgs: 1, maxArgs: -1, run: runIssue,
			doc:   "Print whole issues: fields, description, links and the latest comments. Markdown by default.",
			more:  "Several keys are fetched at once. With --format json one key prints an object, several an array.\nA cached copy is used with --offline, or with --max-age when it is newer than that, and when the site does not answer.",
			flags: []string{"fields", "format", "out", "description", "comments", "max-age", "offline"}},
		{name: "search", args: "JQL", minArgs: 1, maxArgs: 1, run: runSearch,
			doc:   "Run a JQL search. TSV by default; --fields picks columns.",
			more:  "Only the Jira fields the printed fields need are asked for, so narrow --fields make faster searches.",
			flags: listFlags},
		{name: "mine", maxArgs: 0, run: runMine,
			doc:   "My unresolved issues, most recently updated first.",
			flags: listFlags},
		{name: "filter", args: "ID|NAME", minArgs: 1, maxArgs: 1, run: runFilter,
			doc:   "Run a saved filter, by id or by the name of a favourite.",
			flags: listFlags},
		{name: "filters", maxArgs: 0, run: runFilters,
			doc:   "My favourite filters, with their JQL.",
			flags: []string{"format", "out"}},
		{name: "sprint", args: "ID", minArgs: 1, maxArgs: 1, run: runSprint,
			doc:   "The issues of a sprint, in rank order, with its name, state and goal.",
			flags: append([]string{"mine"}, listFlags...)},
		{name: "sprints", maxArgs: 0, run: runSprints,
			doc:   "Active sprints that hold my issues, or with --board the sprints of a board.",
			flags: []string{"board", "state", "format", "out"}},
		{name: "boards", maxArgs: 0, run: runBoards,
			doc:   "Boards, optionally of one --project.",
			flags: []string{"project", "format", "out"}},
		{name: "projects", maxArgs: 0, run: runProjects,
			doc:   "Projects I can see.",
			flags: []string{"format", "out"}},
		{name: "comment", args: "KEY [TEXT|-]", minArgs: 1, maxArgs: -1, run: runComment,
			doc:   "Add a comment, written in Markdown. With - or no text it reads stdin. The same text is not added twice within 15 minutes.",
			more:  writeMore,
			flags: []string{"wiki", "dry-run", "fields", "comments"}},
		{name: "transition", args: "KEY [MOVE|STATUS]", minArgs: 1, maxArgs: -1, run: runTransition,
			doc: "Move an issue to a status, by the status's name, the move's name or its id. Without MOVE, list the moves allowed now and the fields they need.",
			more: "Names match loosely (in-review finds In Review). An issue already in that status is left alone. A move to a done status fills the resolution with Done (or Fixed) unless --set resolution=... says otherwise; other required fields go in --set.\n" +
				writeMore,
			flags: []string{"set", "dry-run", "fields"}},
		{name: "assign", args: "KEY USER|me|none", minArgs: 2, maxArgs: 2, run: runAssign,
			doc:   "Assign an issue to a user by login, full display name or email, to me, or to nobody.",
			more:  "The user must match exactly one person who may be given the issue; otherwise the error lists the closest logins.\n" + writeMore,
			flags: []string{"dry-run", "fields"}},
		{name: "edit", args: "KEY", minArgs: 1, maxArgs: 1, run: runEdit,
			doc: "Change fields with --set field=value. Without --set, list the fields this issue lets you change, their types and allowed values.",
			more: "A field is its id or name, loosely: summary, description, priority, due, labels, components, fixVersions, storyPoints, epic, sprint, assignee, or any custom field. " +
				"Values are typed from the field: numbers, dates (2026-12-31, today, +3d), options matched without case, users by login, name or email. " +
				"labels=a,b replaces a list, labels+=a adds, labels-=a removes. Descriptions are Markdown unless --wiki.\n" + writeMore,
			flags: []string{"set", "wiki", "dry-run", "fields"}},
		{name: "local", args: "[QUERY]", maxArgs: -1, run: runLocal,
			doc:   "Search issues already on this machine, by key, summary or assignee. Never uses the network.",
			more:  "An empty query lists the most recently updated. Rows come from every page the app or kite has loaded.",
			flags: []string{"limit", "format", "out"}},
		{name: "me", maxArgs: 0, run: runMe,
			doc:   "Who kite is signed in as, and on which site.",
			flags: []string{"format"}},
		{name: "skill", args: "[install]", maxArgs: 1, run: runSkill,
			doc:  "Print the agent skill for kite. install writes it to ~/.claude/skills, and to ~/.codex/skills and ~/.agents/skills when those agents are here.",
			more: "The Kite app refreshes installed copies when it updates, so they match this kite."},
		{name: "schema", maxArgs: 0, run: runSchema,
			doc: "Commands, flags, fields and exit codes as JSON, for agents."},
	}
}

func commandByName(name string) (command, bool) {
	for _, c := range commands {
		if c.name == name {
			return c, true
		}
	}
	return command{}, false
}

func runIssue(ctx context.Context, e *env, keys []string) error {
	fs, err := pickFields(e.o.fields, issueDefault)
	if err != nil {
		return err
	}
	if err := e.connect(false); err != nil {
		return err
	}
	res := make([]fetchedIssue, len(keys))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, k := range keys {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			iss, err := e.issue(ctx, k)
			res[i] = fetchedIssue{iss, err}
		}()
	}
	wg.Wait()
	var ok []jira.Issue
	var firstErr error
	for _, r := range res {
		if r.err != nil {
			if firstErr == nil {
				firstErr = r.err
			}
			if len(keys) > 1 {
				b, _ := json.Marshal(classify(r.err))
				fmt.Fprintf(e.stderr, "%s\n", b)
			}
			continue
		}
		ok = append(ok, r.iss)
	}
	if len(ok) == 0 {
		return firstErr
	}
	if err := e.emitIssues(ok, fs, "md"); err != nil {
		return err
	}
	if firstErr != nil {
		return &cliError{Code: "partial", Msg: fmt.Sprintf("%d of %d issues failed", len(keys)-len(ok), len(keys)), exit: 1}
	}
	return nil
}

func searchAndEmit(ctx context.Context, e *env, jql string, meta object) error {
	fs, err := pickFields(e.o.fields, listDefault)
	if err != nil {
		return err
	}
	issues, total, err := e.search(ctx, jql, fs)
	if err != nil {
		return err
	}
	return e.emitList(issues, total, fs, append(meta, kv{"jql", jql}))
}

func runSearch(ctx context.Context, e *env, args []string) error {
	return searchAndEmit(ctx, e, args[0], nil)
}

const mineJQL = "assignee = currentUser() AND resolution = Unresolved ORDER BY updated DESC"

func runMine(ctx context.Context, e *env, _ []string) error {
	return searchAndEmit(ctx, e, mineJQL, nil)
}

func runFilter(ctx context.Context, e *env, args []string) error {
	if err := e.connect(true); err != nil {
		return err
	}
	want := args[0]
	favs, _, _, err := e.client.Filters(ctx, "")
	if err != nil {
		return err
	}
	var f jira.Filter
	for _, c := range favs {
		if c.ID == want || strings.EqualFold(c.Name, want) {
			f = c
			break
		}
	}
	if f.ID == "" {
		if _, err := strconv.Atoi(want); err != nil {
			return &cliError{Code: "not_found", exit: 3, Msg: "no favourite filter is named " + strconv.Quote(want), Hint: "`kite filters` lists them"}
		}
		if f, err = e.client.Filter(ctx, want); err != nil {
			return err
		}
	}
	return searchAndEmit(ctx, e, f.JQL, object{{"filter", f.Name}})
}

func runFilters(ctx context.Context, e *env, _ []string) error {
	if err := e.connect(true); err != nil {
		return err
	}
	list, _, _, err := e.client.Filters(ctx, "")
	if err != nil {
		return err
	}
	t := table{cols: []string{"id", "name", "jql"}}
	for _, f := range list {
		t.rows = append(t.rows, []any{f.ID, f.Name, f.JQL})
	}
	return e.emitTable(t)
}

func runSprint(ctx context.Context, e *env, args []string) error {
	id, err := strconv.Atoi(args[0])
	if err != nil {
		return usage("a sprint id is a number; `kite sprints` lists them")
	}
	if err := e.connect(true); err != nil {
		return err
	}
	s, _, _, err := e.client.Sprint(ctx, id, "")
	if err != nil {
		return err
	}
	jql := fmt.Sprintf("sprint = %d", id)
	if e.o.mine {
		jql += " AND assignee = currentUser()"
	}
	jql += " ORDER BY Rank ASC"
	meta := object{{"sprint", s.Name}, {"state", s.State}}
	if s.Goal != "" {
		meta = append(meta, kv{"goal", s.Goal})
	}
	return searchAndEmit(ctx, e, jql, meta)
}

func runSprints(ctx context.Context, e *env, _ []string) error {
	if err := e.connect(true); err != nil {
		return err
	}
	var list []jira.Sprint
	var err error
	if e.o.board > 0 {
		list, _, _, err = e.client.Sprints(ctx, e.o.board, "")
		states := strings.Split(strings.ToLower(e.o.state), ",")
		if e.o.state == "" {
			states = []string{"active", "future"}
		}
		list = slices.DeleteFunc(list, func(s jira.Sprint) bool { return !slices.Contains(states, strings.ToLower(s.State)) })
	} else {
		list, _, _, err = e.client.MySprints(ctx, "")
	}
	if err != nil {
		return err
	}
	t := table{cols: []string{"id", "name", "state", "start", "end", "board", "goal"}}
	for _, s := range list {
		t.rows = append(t.rows, []any{s.ID, s.Name, s.State, s.Start, s.End, s.BoardID, s.Goal})
	}
	return e.emitTable(t)
}

func runBoards(ctx context.Context, e *env, _ []string) error {
	if err := e.connect(true); err != nil {
		return err
	}
	list, _, _, err := e.client.Boards(ctx, "")
	if err != nil {
		return err
	}
	t := table{cols: []string{"id", "name", "type", "project"}}
	for _, b := range list {
		if e.o.project != "" && !strings.EqualFold(b.ProjectKey, e.o.project) {
			continue
		}
		t.rows = append(t.rows, []any{b.ID, b.Name, b.Type, b.ProjectKey})
	}
	return e.emitTable(t)
}

func runProjects(ctx context.Context, e *env, _ []string) error {
	if err := e.connect(true); err != nil {
		return err
	}
	list, _, _, err := e.client.Projects(ctx, "")
	if err != nil {
		return err
	}
	t := table{cols: []string{"key", "name", "id"}}
	for _, p := range list {
		t.rows = append(t.rows, []any{p.Key, p.Name, p.ID})
	}
	return e.emitTable(t)
}

func runLocal(_ context.Context, e *env, args []string) error {
	if err := e.connect(false); err != nil {
		return err
	}
	if e.db == nil {
		return &cliError{Code: "offline_miss", exit: 5, Msg: "there is no cache for this site yet", Hint: "open the site in Kite, or run a search with kite"}
	}
	items, err := e.db.Issues()
	if err != nil {
		return err
	}
	limit := e.o.limit
	if limit == 0 {
		limit = 50
	}
	if e.o.all {
		limit = len(items)
	}
	found := catalog.New(items, nil).Search(strings.Join(args, " "), limit)
	t := table{cols: []string{"key", "type", "status", "assigneeLogin", "updated", "summary"}}
	for _, it := range found {
		t.rows = append(t.rows, []any{it.Key, it.Type, it.Status, it.Assignee, it.Updated, it.Summary})
	}
	return e.emitTable(t)
}

func runMe(ctx context.Context, e *env, _ []string) error {
	if err := e.connect(true); err != nil {
		return err
	}
	u, _, _, err := e.client.Myself(ctx, "")
	if err != nil {
		return err
	}
	o := object{{"name", u.Name}, {"display", u.Display}, {"site", e.client.Base}}
	if u.Email != "" {
		o = append(o, kv{"email", u.Email})
	}
	if e.format("json") != "json" {
		for _, p := range o {
			fmt.Fprintf(e.stdout, "%s\t%v\n", p.k, p.v)
		}
		return nil
	}
	b, _ := json.Marshal(o)
	_, err = fmt.Fprintf(e.stdout, "%s\n", b)
	return err
}

func runSkill(_ context.Context, e *env, args []string) error {
	if len(args) == 0 {
		_, err := e.stdout.Write(skill.Text)
		return err
	}
	if args[0] != "install" {
		return usage("usage: kite skill [install]")
	}
	written, err := skill.Install(skill.Roots())
	b, _ := json.Marshal(map[string]any{"installed": written})
	fmt.Fprintf(e.stdout, "%s\n", b)
	return err
}

func runSchema(_ context.Context, e *env, _ []string) error {
	type flagOut struct {
		Name  string `json:"name"`
		Short string `json:"short,omitempty"`
		Type  string `json:"type"`
		Doc   string `json:"doc"`
	}
	type cmdOut struct {
		Name  string   `json:"name"`
		Args  string   `json:"args,omitempty"`
		Doc   string   `json:"doc"`
		More  string   `json:"more,omitempty"`
		Flags []string `json:"flags,omitempty"`
	}
	type fieldOut struct {
		Name string `json:"name"`
		Doc  string `json:"doc"`
	}
	var out struct {
		Commands []cmdOut          `json:"commands"`
		Flags    []flagOut         `json:"flags"`
		Fields   []fieldOut        `json:"fields"`
		Defaults map[string]string `json:"defaultFields"`
		Formats  map[string]string `json:"formats"`
		Exit     map[string]string `json:"exitCodes"`
		Env      map[string]string `json:"env"`
	}
	for _, c := range commands {
		out.Commands = append(out.Commands, cmdOut{c.name, c.args, c.doc, c.more, c.flags})
	}
	for _, f := range flagSpecs {
		out.Flags = append(out.Flags, flagOut{f.name, f.short, f.kind, f.doc})
	}
	for _, f := range fieldList {
		out.Fields = append(out.Fields, fieldOut{f.name, f.doc})
	}
	out.Defaults = map[string]string{"issue": issueDefault, "lists": listDefault}
	out.Formats = map[string]string{
		"md":     "Markdown; the default for issue. Lists print as a table.",
		"json":   "One document. Lists are {total, count, jql, issues}. Empty fields are left out: a list says so once in note, an issue printed alone lists the fields you named that it lacks in unset; notOnSite names fields the site does not have.",
		"ndjson": "One JSON object per issue or row per line.",
		"tsv":    "Header row, then one row per issue; the default for lists. Tabs, newlines and backslashes in values are escaped as \\t, \\n and \\\\; list values are joined with \"; \".",
	}
	out.Exit = map[string]string{"0": "ok", "1": "error or partial", "2": "usage", "3": "not_found", "4": "unauthorized, forbidden, not_signed_in or keychain", "5": "network, proxy or offline_miss", "6": "writes_off, rejected, invalid_transition or invalid_user: a change was refused and nothing changed", "7": "unknown_outcome: the site did not answer a change and could not be read back; read the issue before trying again"}
	out.Env = map[string]string{
		"KITE_SITE": "Site address; overrides the app's sign-in", "KITE_TOKEN": "Personal access token, or password with KITE_AUTH=basic",
		"KITE_AUTH": "bearer (default) or basic", "KITE_USER": "User name for basic", "KITE_CA": "PEM file of a company certificate",
		"KITE_APP": "release or dev: which Kite app's sign-in and cache to use", "KITE_DIR": "Data directory, in place of the app's",
		"KITE_WRITE": "1 lets kite change issues, 0 forbids it even when Kite's Settings allow it",
	}
	enc := json.NewEncoder(e.stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}
