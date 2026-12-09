// Command kite reads Jira Data Center for scripts and coding agents. It
// signs in as the Kite app does, answers from the app's local cache when
// asked, and prints only the fields that were asked for, in Markdown,
// JSON, NDJSON or TSV, or writes them to a file and prints a summary.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"kite/internal/jira"
)

type options struct {
	format   string
	fields   string
	out      string
	desc     string
	comments int
	limit    int
	all      bool
	maxAge   time.Duration
	offline  bool
	dev      bool
	sample   bool
	help     bool
	timeout  time.Duration
	board    int
	sets     []string
	dryRun   bool
	wiki     bool
	project  string
	state    string
	mine     bool
}

type flagSpec struct {
	name, short, kind, doc string
	set                    func(o *options, v string) error
}

var flagSpecs = []flagSpec{
	{"format", "f", "string", "md, json, ndjson or tsv. Issues default to md, lists to tsv; --out infers it from the extension.",
		func(o *options, v string) error { o.format = v; return checkFormat(v) }},
	{"fields", "", "list", "Comma-separated fields to print, see `kite schema`. Prefix with + to add to the defaults (+labels,sprints).",
		func(o *options, v string) error { o.fields = v; return nil }},
	{"out", "o", "path", "Write the result to this file and print a JSON summary (path, count, preview) instead.",
		func(o *options, v string) error { o.out = v; return nil }},
	{"limit", "n", "int", "Most issues to return (default 50).",
		func(o *options, v string) (err error) { o.limit, err = positive(v); return }},
	{"all", "", "bool", "Return every matching issue (up to 10000). Combine with --out.",
		func(o *options, v string) error { o.all = true; return nil }},
	{"comments", "", "int|all", "Latest comments to include (issue default 20, 0 for none, all for every one).",
		func(o *options, v string) error {
			if v == "all" {
				o.comments = -1
				return nil
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return usage("--comments takes a number or all")
			}
			o.comments = n
			return nil
		}},
	{"description", "d", "mode", "How to print descriptions and comments: md (default), plain, raw (Jira wiki markup) or none.",
		func(o *options, v string) error {
			switch v {
			case "md", "plain", "raw", "none":
				o.desc = v
				return nil
			}
			return usage("--description takes md, plain, raw or none")
		}},
	{"max-age", "", "duration", "Use a cached issue if it is newer than this (30s, 10m, 2h) instead of asking the site.",
		func(o *options, v string) (err error) {
			o.maxAge, err = time.ParseDuration(v)
			if err != nil {
				return usage("--max-age takes a duration such as 10m")
			}
			return nil
		}},
	{"offline", "", "bool", "Never use the network; answer from the cache or fail with offline_miss.",
		func(o *options, v string) error { o.offline = true; return nil }},
	{"board", "", "int", "Board id, for `kite sprints`.",
		func(o *options, v string) (err error) { o.board, err = positive(v); return }},
	{"project", "p", "key", "Project key, for `kite boards`.",
		func(o *options, v string) error { o.project = strings.ToUpper(v); return nil }},
	{"state", "", "list", "Sprint states for `kite sprints --board`: active, future, closed (default active,future).",
		func(o *options, v string) error { o.state = v; return nil }},
	{"mine", "", "bool", "Only issues assigned to me, for `kite sprint`.",
		func(o *options, v string) error { o.mine = true; return nil }},
	{"set", "s", "field=value", "A change for edit or transition; repeat it. field=value replaces, field+=value adds to a list, field-=value removes. value @file or @- reads a file or stdin.",
		func(o *options, v string) error { o.sets = append(o.sets, v); return nil }},
	{"dry-run", "", "bool", "Print the requests a change would send, and send nothing. Works with writes turned off.",
		func(o *options, v string) error { o.dryRun = true; return nil }},
	{"wiki", "", "bool", "The text of a comment or description is Jira wiki markup already, not Markdown.",
		func(o *options, v string) error { o.wiki = true; return nil }},
	{"timeout", "", "duration", "Give up after this long (default 2m).",
		func(o *options, v string) (err error) {
			o.timeout, err = time.ParseDuration(v)
			if err != nil {
				return usage("--timeout takes a duration such as 30s")
			}
			return nil
		}},
	{"dev", "", "bool", "Use the Kite Dev app's sign-in and cache.",
		func(o *options, v string) error { o.dev = true; return nil }},
	{"sample", "", "bool", "Use the built-in sample site, for trying kite out.",
		func(o *options, v string) error { o.sample = true; return nil }},
	{"help", "h", "bool", "Show help.",
		func(o *options, v string) error { o.help = true; return nil }},
}

func positive(v string) (int, error) {
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, usage("expected a positive number, got " + strconv.Quote(v))
	}
	return n, nil
}

func checkFormat(f string) error {
	switch f {
	case "md", "json", "ndjson", "tsv":
		return nil
	}
	return usage("--format takes md, json, ndjson or tsv")
}

func parseArgs(args []string) (options, []string, error) {
	o := options{comments: -2, timeout: 2 * time.Minute}
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if len(a) < 2 || a[0] != '-' || strings.ContainsAny(a, " \t\n") {
			pos = append(pos, a)
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimLeft(a, "-"), "=")
		spec, ok := findFlag(name, !strings.HasPrefix(a, "--"))
		if !ok {
			return o, nil, usage("unknown flag " + a)
		}
		if spec.kind == "bool" {
			if hasVal && val != "true" {
				continue
			}
		} else if !hasVal {
			if i+1 >= len(args) {
				return o, nil, usage("--" + spec.name + " needs a value")
			}
			i++
			val = args[i]
		}
		if err := spec.set(&o, val); err != nil {
			return o, nil, err
		}
	}
	return o, pos, nil
}

func findFlag(name string, short bool) (flagSpec, bool) {
	for _, f := range flagSpecs {
		if (!short && f.name == name) || (short && f.short == name) || (short && f.name == name) {
			return f, true
		}
	}
	return flagSpec{}, false
}

type cliError struct {
	Code string `json:"error"`
	Msg  string `json:"message"`
	Hint string `json:"hint,omitempty"`
	exit int
}

func (e *cliError) Error() string { return e.Msg }

func usage(msg string) error {
	return &cliError{Code: "usage", Msg: msg, Hint: "run `kite help` or `kite schema`", exit: 2}
}

func classify(err error) *cliError {
	var ce *cliError
	if errors.As(err, &ce) {
		return ce
	}
	var ne net.Error
	switch {
	case errors.Is(err, jira.ErrUnauthorized):
		return &cliError{Code: "unauthorized", Msg: err.Error(), Hint: "sign in again in Kite Settings, or set KITE_TOKEN", exit: 4}
	case errors.Is(err, jira.ErrRejected):
		return &cliError{Code: "rejected", Msg: err.Error(), Hint: "Jira refused the change; the message names the field", exit: 6}
	case errors.Is(err, jira.ErrForbidden):
		return &cliError{Code: "forbidden", Msg: err.Error(), Hint: "this user may not see or change it", exit: 4}
	case errors.Is(err, jira.ErrNotFound):
		return &cliError{Code: "not_found", Msg: err.Error(), exit: 3}
	case errors.Is(err, jira.ErrRedirected):
		return &cliError{Code: "redirected", Msg: err.Error(), Hint: "nothing was changed; the site address is probably off (http for https, or a missing path), fix it in Kite Settings or KITE_SITE", exit: 5}
	case errors.Is(err, jira.HTMLError):
		return &cliError{Code: "proxy", Msg: err.Error(), Hint: "a proxy or sign-in page answered; check the site address and VPN", exit: 5}
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne):
		return &cliError{Code: "network", Msg: err.Error(), Hint: "the site did not answer; try --max-age or --offline to use the cache", exit: 5}
	}
	return &cliError{Code: "error", Msg: err.Error(), exit: 1}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	o, pos, err := parseArgs(args)
	if err == nil {
		err = dispatch(o, pos, stdin, stdout, stderr)
	}
	if err == nil {
		return 0
	}
	ce := classify(err)
	b, _ := json.Marshal(ce)
	fmt.Fprintf(stderr, "%s\n", b)
	return ce.exit
}

func dispatch(o options, pos []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(pos) == 0 || pos[0] == "help" {
		if len(pos) > 1 {
			return commandHelp(stdout, pos[1])
		}
		printHelp(stdout)
		return nil
	}
	cmd, ok := commandByName(pos[0])
	if !ok {
		return usage("unknown command " + strconv.Quote(pos[0]))
	}
	if o.help {
		return commandHelp(stdout, cmd.name)
	}
	args := pos[1:]
	if len(args) < cmd.minArgs || (cmd.maxArgs >= 0 && len(args) > cmd.maxArgs) {
		return usage(fmt.Sprintf("usage: kite %s %s", cmd.name, cmd.args))
	}
	ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
	defer cancel()
	e := &env{o: o, stdin: stdin, stdout: stdout, stderr: stderr}
	defer e.close()
	return cmd.run(ctx, e, args)
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `kite reads Jira Data Center with the Kite app's sign-in and cache.

Commands:
`)
	for _, c := range commands {
		fmt.Fprintf(w, "  %-26s %s\n", strings.TrimSpace(c.name+" "+c.args), c.doc)
	}
	fmt.Fprint(w, "\nFlags:\n")
	for _, f := range flagSpecs {
		name := "--" + f.name
		if f.short != "" {
			name = "-" + f.short + ", " + name
		}
		if f.kind != "bool" {
			name += " " + f.kind
		}
		fmt.Fprintf(w, "  %-26s %s\n", name, f.doc)
	}
	fmt.Fprint(w, `
Data goes to stdout; errors go to stderr as JSON {"error","message","hint"}.
Exit codes: 0 ok, 1 error, 2 usage, 3 not found, 4 unauthorized, 5 network or offline_miss,
6 a change refused and nothing changed, 7 a change whose outcome is unknown (read the issue before retrying).
A change prints {ok, changed, note, warning, issue}; kite reads the issue back, so ok means it is there.
Changes need KITE_WRITE=1 or Kite → Settings → Let kite change issues; --dry-run shows them without either.
Sign-in: the Kite app's (Settings), or KITE_SITE with KITE_TOKEN (KITE_AUTH=basic with KITE_USER for a password).
Run `+"`kite schema`"+` for commands, flags and fields as JSON.
`)
}

func commandHelp(w io.Writer, name string) error {
	c, ok := commandByName(name)
	if !ok {
		return usage("unknown command " + strconv.Quote(name))
	}
	fmt.Fprintf(w, "kite %s %s\n\n%s\n", c.name, c.args, c.doc)
	if c.more != "" {
		fmt.Fprintf(w, "\n%s\n", c.more)
	}
	if len(c.flags) > 0 {
		flags := append([]string(nil), c.flags...)
		sort.Strings(flags)
		fmt.Fprintf(w, "\nFlags: --%s\n", strings.Join(flags, ", --"))
	}
	return nil
}
