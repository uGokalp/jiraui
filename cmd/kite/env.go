package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kite/internal/catalog"
	"kite/internal/jira"
	"kite/internal/local"
	"kite/internal/site"
)

type env struct {
	o      options
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer

	opened bool
	client *jira.Client
	db     *local.DB
	dbErr  error
	dir    string
	site   bool
	conn   site.Conn
}

func (e *env) close() {
	if e.db != nil {
		_ = e.db.Close()
	}
}

func (e *env) warn(format string, args ...any) {
	fmt.Fprintf(e.stderr, "kite: "+format+"\n", args...)
}

func pickApp(dev bool) site.App {
	switch strings.ToLower(os.Getenv("KITE_APP")) {
	case "dev":
		return site.Dev
	case "release", "kite":
		return site.Release
	}
	if dev {
		return site.Dev
	}
	for _, a := range []site.App{site.Release, site.Dev} {
		if dir, err := a.Dir(); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "settings.json")); err == nil {
				return a
			}
		}
	}
	return site.Release
}

// connect finds the site and opens its cache. A command that only reads
// the cache calls it too, and works without a sign-in.
func (e *env) connect(needClient bool) error {
	if !e.opened {
		e.opened = true
		if err := e.open(); err != nil {
			return err
		}
	}
	if (needClient && e.client == nil) || !e.site {
		return &cliError{Code: "not_signed_in", exit: 4,
			Msg:  "Kite is not signed in to a site",
			Hint: "sign in under Kite → Settings, set KITE_SITE and KITE_TOKEN, or pass --sample"}
	}
	return nil
}

func (e *env) open() error {
	app := pickApp(e.o.dev)
	dir := os.Getenv("KITE_DIR")
	if dir == "" {
		d, err := app.Dir()
		if err != nil {
			return err
		}
		dir = d
	}
	e.dir = dir
	conn, _ := site.ReadConn(dir)
	appSite := conn.BaseURL != "" && !conn.Sample
	if v := strings.TrimRight(os.Getenv("KITE_SITE"), "/"); v != "" && v != strings.TrimRight(conn.BaseURL, "/") {
		conn = site.Conn{BaseURL: v, Auth: "bearer"}
		appSite = false
	} else if v != "" {
		appSite = true
	}
	if v := os.Getenv("KITE_AUTH"); v != "" {
		conn.Auth = v
	}
	if v := os.Getenv("KITE_USER"); v != "" {
		conn.User = v
	}
	if v := os.Getenv("KITE_CA"); v != "" {
		conn.CAFile = v
	}
	file := ""
	switch {
	case e.o.sample:
		e.client = jira.SampleClient()
		file = site.SampleFile
	case conn.BaseURL != "" && (appSite || os.Getenv("KITE_SITE") != ""):
		secret := os.Getenv("KITE_TOKEN")
		if secret == "" && appSite {
			s, err := app.Secret(dir)
			if err != nil {
				return &cliError{Code: "keychain", exit: 4, Msg: "could not read the token from the keychain: " + err.Error(),
					Hint: "allow kite in the keychain prompt, or set KITE_TOKEN"}
			}
			secret = s
		}
		if secret != "" {
			c, err := jira.New(conn.BaseURL, conn.Auth, conn.User, secret, conn.CAFile)
			if err != nil {
				return err
			}
			e.client = c
		}
		file = site.File(conn.BaseURL)
	}
	e.site = file != ""
	e.conn = conn
	if file != "" {
		if _, err := os.Stat(dir); err == nil {
			e.db, e.dbErr = local.Open(context.Background(), filepath.Join(dir, file))
		}
	}
	return nil
}

func (e *env) baseURL() string {
	if e.client == nil {
		return ""
	}
	return e.client.Base
}

type fetchedIssue struct {
	iss jira.Issue
	err error
}

// issue returns one issue: from the cache when --offline or --max-age
// allow it, otherwise from the site, falling back to the cache when the
// site does not answer.
func (e *env) issue(ctx context.Context, key string) (jira.Issue, error) {
	key = strings.ToUpper(strings.TrimSpace(key))
	var cached jira.Issue
	var etag string
	var age time.Duration
	have := false
	if e.db != nil {
		body, fetched, et, ok, err := e.db.Load(site.IssueKey(key))
		if err == nil && ok && json.Unmarshal(body, &cached) == nil && cached.Key != "" {
			have, etag, age = true, et, time.Since(fetched)
		}
	}
	if e.o.offline {
		if !have {
			return jira.Issue{}, &cliError{Code: "offline_miss", exit: 5, Msg: key + " is not in the cache",
				Hint: "run without --offline, or `kite local` to see what is cached"}
		}
		return cached, nil
	}
	if have && e.o.maxAge > 0 && age <= e.o.maxAge {
		return cached, nil
	}
	if e.client == nil {
		if err := e.connect(true); err != nil {
			return jira.Issue{}, err
		}
	}
	iss, newTag, notMod, err := e.client.Issue(ctx, key, etag)
	switch {
	case err != nil && have && classify(err).Code == "network":
		e.warn("%s from cache, %s old: %v", key, roundAge(age), err)
		return cached, nil
	case err != nil:
		return jira.Issue{}, fmt.Errorf("%s: %w", key, err)
	case notMod:
		iss = cached
		e.saveIssue(iss, newTag)
	default:
		e.saveIssue(iss, newTag)
	}
	return iss, nil
}

func (e *env) saveIssue(iss jira.Issue, etag string) {
	if e.db == nil {
		return
	}
	if b, err := json.Marshal(iss); err == nil {
		_ = e.db.Save(site.IssueKey(iss.Key), b, time.Now(), etag)
	}
	_ = e.db.SaveIssues([]catalog.Item{catalog.ItemOf(iss)})
}

func (e *env) index(issues []jira.Issue) {
	if e.db == nil || len(issues) == 0 {
		return
	}
	items := make([]catalog.Item, len(issues))
	for i, iss := range issues {
		items[i] = catalog.ItemOf(iss)
	}
	_ = e.db.SaveIssues(items)
}

func roundAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return d.Round(time.Second).String()
	case d < time.Hour:
		return d.Round(time.Minute).String()
	default:
		return d.Round(time.Hour).String()
	}
}

const maxAll = 10000

// search pages through a JQL search, asking only for the Jira fields the
// printed fields need.
func (e *env) search(ctx context.Context, jql string, fs []field) ([]jira.Issue, int, error) {
	if e.o.offline {
		return nil, 0, &cliError{Code: "offline_miss", exit: 5, Msg: "a search needs the site",
			Hint: "use `kite local QUERY` to search issues already on this machine"}
	}
	if err := e.connect(true); err != nil {
		return nil, 0, err
	}
	want := e.o.limit
	if want == 0 {
		want = 50
	}
	if e.o.all {
		want = maxAll
	}
	apiFields := searchFields(fs)
	var out []jira.Issue
	total := 0
	for start := 0; len(out) < want; {
		n := min(want-len(out), 100)
		page, err := e.client.SearchFields(ctx, jql, start, n, apiFields)
		if err != nil {
			return nil, 0, err
		}
		total = page.Total
		out = append(out, page.Issues...)
		start += len(page.Issues)
		if len(page.Issues) == 0 || start >= page.Total {
			break
		}
	}
	if len(out) > want {
		out = out[:want]
	}
	e.index(out)
	return out, total, nil
}
