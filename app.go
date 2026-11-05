package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"kite/internal/catalog"
	"kite/internal/jira"
	"kite/internal/local"
	"kite/internal/shelf"
)

const (
	pageSize   = 15
	freshList  = 45 * time.Second
	freshIssue = 30 * time.Second
	freshMeta  = 2 * time.Minute
	appName    = "Kite"
)

// App is the window: the site, the shelf in front of it, and the tabs.
type App struct {
	win      *mygo.Window
	services ui.Services
	ctx      context.Context
	cancel   context.CancelFunc
	dataDir  string

	client *jira.Client
	shelf  *shelf.Shelf
	db     *local.DB
	cat    *catalog.Catalog
	seen   map[string]int
	sample bool
	secret string

	baseURL, auth, user, caFile string
	me                          jira.User
	srv                         jira.Server
	lanes                       int
	appearance                  string
	sideW                       float32
	sideHidden                  bool
	slow                        bool

	tabs   []*Tab
	active int
	recent []string

	projectsOpen bool
	sprintsOpen  bool
	filtersOpen  bool

	paletteOpen  bool
	paletteQuery string
	paletteSel   int

	searchText  string
	focusSearch bool
	refreshPage bool

	draftURL, draftUser, draftSecret, draftCA, draftAuth string
	draftLanes                                           int
	drafting                                             bool
	authIdx                                              int
	appearIdx                                            int
	formErr                                              string
	busy                                                 bool
	dbNotice                                             string
	connectGen                                           int

	svcMu sync.Mutex
	names map[string]string
}

// Tab is one page stack, with its own back and forward history.
type Tab struct {
	ID     string
	Router *ui.Router
}

func newApp(dir string) *App {
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{
		ctx: ctx, cancel: cancel, dataDir: dir,
		lanes: 4, sideW: 248, auth: "bearer",
		projectsOpen: true, sprintsOpen: true, filtersOpen: true,
		seen: map[string]int{}, names: map[string]string{},
	}
	return a
}

func (a *App) tab() *Tab {
	if len(a.tabs) == 0 {
		return nil
	}
	if a.active < 0 || a.active >= len(a.tabs) {
		a.active = 0
	}
	return a.tabs[a.active]
}

func (a *App) ui(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
	a.services.Invalidate()
}

func (a *App) read(key string, fresh time.Duration, foreground, force bool, fetch shelf.Fetch) shelf.Entry {
	if a.shelf == nil || a.client == nil {
		return shelf.Entry{Key: key, Err: errors.New("not connected")}
	}
	return a.shelf.Read(a.ctx, key, fresh, force, foreground, fetch)
}

func (a *App) searchFetch(jql string, start int) shelf.Fetch {
	c := a.client
	return func(ctx context.Context, etag string) (shelf.Result, error) {
		page, et, notMod, err := c.Search(ctx, jql, start, pageSize, etag)
		if err != nil {
			return shelf.Result{}, err
		}
		if notMod {
			return shelf.Result{NotModified: true, ETag: et}, nil
		}
		b, err := json.Marshal(page)
		return shelf.Result{Body: b, ETag: et}, err
	}
}

func searchKey(jql string, start int) string {
	sum := sha256.Sum256([]byte(jql))
	return fmt.Sprintf("search:%x:%d", sum[:8], start)
}

func (a *App) loadSearch(jql string, page int, foreground, force bool) (jira.Page, shelf.Entry) {
	if page < 1 {
		page = 1
	}
	start := (page - 1) * pageSize
	key := searchKey(jql, start)
	e := a.read(key, freshList, foreground, force, a.searchFetch(jql, start))
	p := decodePage(e)
	a.take(key, e, p.Issues)
	if foreground && p.Total > start+len(p.Issues) {
		next := searchKey(jql, start+pageSize)
		a.read(next, freshList, false, false, a.searchFetch(jql, start+pageSize))
	}
	if foreground && page > 1 {
		prev := searchKey(jql, start-pageSize)
		a.read(prev, freshList, false, false, a.searchFetch(jql, start-pageSize))
	}
	return p, e
}

func (a *App) issue(key string, force bool) (jira.Issue, shelf.Entry) {
	key = strings.ToUpper(strings.TrimSpace(key))
	c := a.client
	e := a.read("issue:"+key, freshIssue, true, force, func(ctx context.Context, etag string) (shelf.Result, error) {
		iss, et, notMod, err := c.Issue(ctx, key, etag)
		if err != nil {
			return shelf.Result{}, err
		}
		if notMod {
			return shelf.Result{NotModified: true, ETag: et}, nil
		}
		b, err := json.Marshal(iss)
		return shelf.Result{Body: b, ETag: et}, err
	})
	var iss jira.Issue
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &iss)
		a.take("issue:"+key, e, []jira.Issue{iss})
	}
	return iss, e
}

func (a *App) projects(force bool) ([]jira.Project, shelf.Entry) {
	c := a.client
	e := a.read("projects", freshMeta, false, force, func(ctx context.Context, etag string) (shelf.Result, error) {
		list, et, notMod, err := c.Projects(ctx, etag)
		if err != nil {
			return shelf.Result{}, err
		}
		if notMod {
			return shelf.Result{NotModified: true, ETag: et}, nil
		}
		b, err := json.Marshal(list)
		return shelf.Result{Body: b, ETag: et}, err
	})
	var list []jira.Project
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &list)
		for _, p := range list {
			a.names["project:"+p.Key] = p.Name
		}
	}
	return list, e
}

func (a *App) boards(force bool) ([]jira.Board, shelf.Entry) {
	c := a.client
	e := a.read("boards", freshMeta, false, force, func(ctx context.Context, etag string) (shelf.Result, error) {
		list, et, notMod, err := c.Boards(ctx, etag)
		if err != nil {
			return shelf.Result{}, err
		}
		if notMod {
			return shelf.Result{NotModified: true, ETag: et}, nil
		}
		b, err := json.Marshal(list)
		return shelf.Result{Body: b, ETag: et}, err
	})
	var list []jira.Board
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &list)
		for _, b := range list {
			a.names[fmt.Sprintf("board:%d", b.ID)] = b.Name
		}
	}
	return list, e
}

func (a *App) sprints(boardID int, force bool) ([]jira.Sprint, shelf.Entry) {
	c := a.client
	key := fmt.Sprintf("board:%d:sprints", boardID)
	e := a.read(key, freshMeta, false, force, func(ctx context.Context, etag string) (shelf.Result, error) {
		list, et, notMod, err := c.Sprints(ctx, boardID, etag)
		if err != nil {
			return shelf.Result{}, err
		}
		if notMod {
			return shelf.Result{NotModified: true, ETag: et}, nil
		}
		b, err := json.Marshal(list)
		return shelf.Result{Body: b, ETag: et}, err
	})
	var list []jira.Sprint
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &list)
		for _, s := range list {
			a.names[fmt.Sprintf("sprint:%d", s.ID)] = s.Name
		}
	}
	return list, e
}

func (a *App) loadSprint(id, page int, force bool) (jira.Page, shelf.Entry) {
	if page < 1 {
		page = 1
	}
	c := a.client
	key := fmt.Sprintf("sprint:%d:issues", id)
	e := a.read(key, freshList, true, force, func(ctx context.Context, etag string) (shelf.Result, error) {
		_ = etag
		var all jira.Page
		start := 0
		for n := 0; n < 10; n++ {
			p, _, _, err := c.SprintIssues(ctx, id, start, 50, "")
			if err != nil {
				return shelf.Result{}, err
			}
			if n == 0 {
				all.Total = p.Total
			}
			all.Issues = append(all.Issues, p.Issues...)
			start += len(p.Issues)
			if len(p.Issues) == 0 || (p.Total > 0 && start >= p.Total) || start >= 500 {
				break
			}
		}
		all.Limit = len(all.Issues)
		b, err := json.Marshal(all)
		return shelf.Result{Body: b}, err
	})
	p := decodePage(e)
	a.take(key, e, p.Issues)
	return p, e
}

func (a *App) filters(force bool) ([]jira.Filter, shelf.Entry) {
	c := a.client
	e := a.read("filters", freshMeta, false, force, func(ctx context.Context, etag string) (shelf.Result, error) {
		list, et, notMod, err := c.Filters(ctx, etag)
		if err != nil {
			return shelf.Result{}, err
		}
		if notMod {
			return shelf.Result{NotModified: true, ETag: et}, nil
		}
		b, err := json.Marshal(list)
		return shelf.Result{Body: b, ETag: et}, err
	})
	var list []jira.Filter
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &list)
	}
	return list, e
}

func (a *App) loadMyself(force bool) {
	c := a.client
	e := a.read("myself", freshMeta, false, force, func(ctx context.Context, etag string) (shelf.Result, error) {
		u, et, notMod, err := c.Myself(ctx, etag)
		if err != nil {
			return shelf.Result{}, err
		}
		if notMod {
			return shelf.Result{NotModified: true, ETag: et}, nil
		}
		b, err := json.Marshal(u)
		return shelf.Result{Body: b, ETag: et}, err
	})
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &a.me)
	}
}

func (a *App) loadServer(force bool) {
	c := a.client
	e := a.read("server", freshMeta, false, force, func(ctx context.Context, etag string) (shelf.Result, error) {
		s, et, notMod, err := c.Server(ctx, etag)
		if err != nil {
			return shelf.Result{}, err
		}
		if notMod {
			return shelf.Result{NotModified: true, ETag: et}, nil
		}
		b, err := json.Marshal(s)
		return shelf.Result{Body: b, ETag: et}, err
	})
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &a.srv)
	}
}

func (a *App) take(key string, e shelf.Entry, issues []jira.Issue) {
	if e.Rev == 0 || a.seen[key] == e.Rev {
		return
	}
	a.seen[key] = e.Rev
	if a.cat != nil {
		a.cat.Upsert(issues)
	}
	for _, iss := range issues {
		if iss.Key == "" {
			continue
		}
		b, err := json.Marshal(iss)
		if err != nil {
			continue
		}
		a.shelf.Seed("issue:"+iss.Key, b)
	}
}

func decodePage(e shelf.Entry) jira.Page {
	var p jira.Page
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &p)
	}
	if p.Issues == nil {
		p.Issues = []jira.Issue{}
	}
	return p
}

func (a *App) swap(client *jira.Client, file string) {
	if old := a.shelf; old != nil {
		a.shelf = nil
		old.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = old.Settle(ctx)
		cancel()
	}
	if a.db != nil {
		_ = a.db.Close()
		a.db = nil
	}
	var store shelf.Store = shelf.NewMem()
	var items []catalog.Item
	var save catalog.Save
	a.dbNotice = ""
	if a.dataDir != "" && file != "" {
		_ = os.MkdirAll(a.dataDir, 0o700)
		db, err := local.Open(context.Background(), filepath.Join(a.dataDir, file))
		if err != nil {
			a.dbNotice = "The cache database did not open, so this launch keeps issues in memory only."
		} else {
			a.db = db
			store = db
			items, _ = db.Issues()
			save = db.SaveIssues
		}
	}
	a.client = client
	a.sample = client != nil && client.SampleRT != nil
	a.seen = map[string]int{}
	a.cat = catalog.New(items, save)
	n := a.lanes
	if n < 1 {
		n = 4
	}
	a.shelf = shelf.New(store, shelf.Options{
		Lanes:    n,
		OnUpdate: func(string, bool) { a.invalidate() },
	})
	if a.sample && client != nil && client.SampleRT != nil && a.slow {
		client.SampleRT.SetDelay(800 * time.Millisecond)
	}
	a.loadMyself(false)
	a.loadServer(false)
}

func (a *App) setServices(s ui.Services) {
	a.svcMu.Lock()
	a.services = s
	a.svcMu.Unlock()
}

func (a *App) invalidate() {
	a.svcMu.Lock()
	s := a.services
	a.svcMu.Unlock()
	s.Invalidate()
}

func (a *App) useSample() { a.swap(jira.SampleClient(), "cache-sample.db") }

func (a *App) useSite() {
	if a.baseURL == "" || a.secret == "" && a.auth == "bearer" {
		a.useSample()
		return
	}
	client, err := jira.New(a.baseURL, a.auth, a.user, a.secret, a.caFile)
	if err != nil {
		a.formErr = err.Error()
		a.useSample()
		return
	}
	a.swap(client, siteFile(a.baseURL))
}

func siteFile(base string) string {
	sum := sha256.Sum256([]byte(strings.TrimRight(base, "/")))
	return fmt.Sprintf("cache-%x.db", sum[:6])
}

type settings struct {
	BaseURL    string   `json:"baseUrl,omitempty"`
	Auth       string   `json:"auth,omitempty"`
	User       string   `json:"user,omitempty"`
	CAFile     string   `json:"caFile,omitempty"`
	Appearance string   `json:"appearance,omitempty"`
	Lanes      int      `json:"lanes,omitempty"`
	Sidebar    float32  `json:"sidebar,omitempty"`
	SideHidden bool     `json:"sideHidden,omitempty"`
	Sample     bool     `json:"sample,omitempty"`
	Slow       bool     `json:"slow,omitempty"`
	Tabs       []string `json:"tabs,omitempty"`
	Active     int      `json:"active,omitempty"`
	Recent     []string `json:"recent,omitempty"`
}

func (a *App) settingsPath() string { return filepath.Join(a.dataDir, "settings.json") }

func (a *App) load() {
	if a.dataDir == "" {
		a.useSample()
		a.addTab("/work")
		return
	}
	var s settings
	if b, err := os.ReadFile(a.settingsPath()); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	if s.Auth != "" {
		a.auth = s.Auth
	}
	a.baseURL, a.user, a.caFile = s.BaseURL, s.User, s.CAFile
	a.appearance, a.slow = s.Appearance, s.Slow
	if s.Lanes >= 1 && s.Lanes <= 8 {
		a.lanes = s.Lanes
	}
	if s.Sidebar >= 180 && s.Sidebar <= 420 {
		a.sideW = s.Sidebar
	}
	a.sideHidden = s.SideHidden
	a.recent = s.Recent
	a.secret = strings.TrimSpace(a.loadSecret())
	applyAppearance(a.appearance)
	if s.Sample || a.baseURL == "" {
		a.useSample()
	} else {
		a.useSite()
	}
	if len(s.Tabs) == 0 {
		a.addTab("/work")
	} else {
		for _, path := range s.Tabs {
			if path == "" || !strings.HasPrefix(path, "/") {
				continue
			}
			a.tabs = append(a.tabs, &Tab{ID: a.nextID(), Router: ui.NewRouter(path)})
		}
		if len(a.tabs) == 0 {
			a.addTab("/work")
		}
		if s.Active >= 0 && s.Active < len(a.tabs) {
			a.active = s.Active
		}
	}
	a.save()
}

func (a *App) nextID() string {
	return fmt.Sprintf("t%x", time.Now().UnixNano())
}

func (a *App) save() {
	if a.dataDir == "" {
		return
	}
	s := settings{
		BaseURL: a.baseURL, Auth: a.auth, User: a.user, CAFile: a.caFile,
		Appearance: a.appearance, Lanes: a.lanes, Sidebar: a.sideW, SideHidden: a.sideHidden,
		Sample: a.sample, Slow: a.slow, Active: a.active, Recent: a.recent,
	}
	for _, t := range a.tabs {
		s.Tabs = append(s.Tabs, t.Router.Location())
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(a.dataDir, 0o700)
	_ = os.WriteFile(a.settingsPath(), b, 0o600)
}

func (a *App) loadSecret() string {
	b, err := mygo.Secrets.Get("site-secret")
	if err == nil {
		return string(b)
	}
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return ""
	}
	if errors.Is(err, errors.ErrUnsupported) {
		raw, err := os.ReadFile(filepath.Join(a.dataDir, "secret"))
		if err == nil {
			return strings.TrimSpace(string(raw))
		}
	}
	return ""
}

func (a *App) saveSecret(secret string) error {
	secret = strings.TrimSpace(secret)
	a.secret = secret
	err := mygo.Secrets.Set("site-secret", []byte(secret))
	if err == nil {
		_ = os.Remove(filepath.Join(a.dataDir, "secret"))
		return nil
	}
	if errors.Is(err, errors.ErrUnsupported) && a.dataDir != "" {
		_ = os.MkdirAll(a.dataDir, 0o700)
		return os.WriteFile(filepath.Join(a.dataDir, "secret"), []byte(secret), 0o600)
	}
	return err
}

func (a *App) forgetSecret() {
	a.secret = ""
	_ = mygo.Secrets.Delete("site-secret")
	_ = os.Remove(filepath.Join(a.dataDir, "secret"))
}

func applyAppearance(v string) {
	switch v {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func (a *App) addTab(path string) *Tab {
	if path == "" {
		path = "/work"
	}
	t := &Tab{ID: a.nextID(), Router: ui.NewRouter(path)}
	a.tabs = append(a.tabs, t)
	a.active = len(a.tabs) - 1
	a.save()
	return t
}

func (a *App) closeTab(t *Tab) {
	if len(a.tabs) == 1 {
		if a.tabs[0] == t {
			a.tabs[0].Router.Replace("/work")
			a.save()
		}
		return
	}
	for i, tab := range a.tabs {
		if tab != t {
			continue
		}
		a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
		if a.active >= len(a.tabs) {
			a.active = len(a.tabs) - 1
		} else if a.active > i {
			a.active--
		}
		break
	}
	a.save()
}

func (a *App) selectTab(i int) {
	if i < 0 || i >= len(a.tabs) || i == a.active {
		return
	}
	a.active = i
	a.save()
}

func (a *App) cycleTab(d int) {
	n := len(a.tabs)
	if n < 2 {
		return
	}
	a.selectTab(((a.active+d)%n + n) % n)
}

func (a *App) showTab(n int) {
	if n == 9 {
		a.selectTab(len(a.tabs) - 1)
		return
	}
	a.selectTab(n - 1)
}

func (a *App) moveTab(t *Tab, to int) {
	from := -1
	for i := range a.tabs {
		if a.tabs[i] == t {
			from = i
			break
		}
	}
	if from < 0 || to == from || to < 0 || to >= len(a.tabs) {
		return
	}
	cur := a.tab()
	a.tabs = append(a.tabs[:from], a.tabs[from+1:]...)
	if to > len(a.tabs) {
		to = len(a.tabs)
	}
	a.tabs = append(a.tabs[:to], append([]*Tab{t}, a.tabs[to:]...)...)
	for i := range a.tabs {
		if a.tabs[i] == cur {
			a.active = i
			break
		}
	}
	a.save()
}

func (a *App) openIssue(key string, newTab bool) {
	key = strings.ToUpper(strings.TrimSpace(key))
	if !looksLikeKey(key) {
		return
	}
	a.noteRecent(key)
	t := a.tab()
	if newTab {
		from := "/work"
		if t != nil {
			from = t.Router.Location()
		}
		tab := a.addTab(from)
		tab.Router.Push(issueURL(from, key))
		return
	}
	if t == nil {
		a.addTab("/issue/" + key)
		return
	}
	base := t.Router.Path()
	if i := strings.LastIndex(base, "/"); i > 0 && looksLikeKey(base[i+1:]) {
		base = base[:i]
	}
	switch {
	case base == "/settings" || strings.HasPrefix(base, "/board"):
		base = "/issue"
	case base == "" || base == "/":
		base = "/issue"
	}
	t.Router.Push(base + "/" + key)
	a.save()
}

func issueURL(from, key string) string {
	base := from
	if i := strings.IndexByte(base, '?'); i >= 0 {
		base = base[:i]
	}
	if i := strings.LastIndex(base, "/"); i > 0 && looksLikeKey(base[i+1:]) {
		base = base[:i]
	}
	switch {
	case base == "/settings" || strings.HasPrefix(base, "/board") || base == "" || base == "/":
		base = "/issue"
	}
	return base + "/" + key
}

func (a *App) noteRecent(key string) {
	out := []string{key}
	for _, k := range a.recent {
		if !strings.EqualFold(k, key) && len(out) < 12 {
			out = append(out, k)
		}
	}
	a.recent = out
}

func (a *App) openPalette() {
	a.paletteOpen = true
	a.paletteQuery = ""
	a.paletteSel = 0
}

func (a *App) toggleSlow() {
	a.slow = !a.slow
	if a.client != nil && a.client.SampleRT != nil {
		if a.slow {
			a.client.SampleRT.SetDelay(800 * time.Millisecond)
		} else {
			a.client.SampleRT.SetDelay(0)
		}
	}
	a.save()
}

func (a *App) setAppearance(v string) {
	a.appearance = v
	applyAppearance(v)
	a.save()
}

func (a *App) prepareDrafts() {
	a.draftURL, a.draftUser, a.draftCA = a.baseURL, a.user, a.caFile
	a.draftAuth = a.auth
	if a.draftAuth == "" {
		a.draftAuth = "bearer"
	}
	a.draftSecret = ""
	a.draftLanes = a.lanes
	if a.draftLanes < 1 {
		a.draftLanes = 4
	}
	a.authIdx = 0
	if a.draftAuth == "basic" {
		a.authIdx = 1
	}
	switch a.appearance {
	case "light":
		a.appearIdx = 1
	case "dark":
		a.appearIdx = 2
	default:
		a.appearIdx = 0
	}
	a.drafting = true
}

func (a *App) connect() {
	if a.busy {
		return
	}
	a.busy = true
	a.formErr = ""
	base := strings.TrimSpace(a.draftURL)
	auth := a.draftAuth
	if auth == "" {
		auth = "bearer"
	}
	user, secret, ca := strings.TrimSpace(a.draftUser), a.draftSecret, strings.TrimSpace(a.draftCA)
	if secret == "" {
		secret = a.secret
	}
	lanes := a.draftLanes
	a.connectGen++
	gen := a.connectGen
	go func() {
		client, err := jira.New(base, auth, user, secret, ca)
		var me jira.User
		var srv jira.Server
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			me, _, _, err = client.Myself(ctx, "")
			if err == nil {
				srv, _, _, _ = client.Server(ctx, "")
			}
			cancel()
		}
		a.ui(func() {
			a.busy = false
			if gen != a.connectGen {
				return
			}
			if err != nil {
				a.formErr = explain(err)
				return
			}
			if err := a.saveSecret(secret); err != nil {
				a.formErr = "Couldn't save the token: " + err.Error()
				return
			}
			a.baseURL, a.auth, a.user, a.caFile = base, auth, user, ca
			if lanes >= 1 && lanes <= 8 {
				a.lanes = lanes
			}
			a.me, a.srv = me, srv
			a.formErr = ""
			a.drafting = false
			a.swap(client, siteFile(base))
			if a.shelf != nil {
				a.shelf.SetLanes(a.lanes)
			}
			a.save()
			if t := a.tab(); t != nil {
				t.Router.Push("/work")
			}
		})
	}()
}

func (a *App) disconnect() {
	a.connectGen++
	a.busy = false
	a.drafting = false
	a.baseURL, a.user, a.caFile = "", "", ""
	a.forgetSecret()
	a.me, a.srv = jira.User{}, jira.Server{}
	a.formErr = ""
	a.useSample()
	a.save()
	if t := a.tab(); t != nil {
		t.Router.Push("/work")
	}
}

func (a *App) titleFor(loc string) string {
	u := strings.SplitN(loc, "?", 2)
	path := u[0]
	q := ""
	if len(u) == 2 {
		q = u[1]
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return "Your work"
	}
	switch parts[0] {
	case "work":
		if len(parts) == 2 {
			return parts[1]
		}
		return "Your work"
	case "recent":
		if len(parts) == 2 {
			return parts[1]
		}
		return "Recent"
	case "search":
		if len(parts) == 2 {
			return parts[1]
		}
		if v := queryValue(q, "q"); v != "" {
			return v
		}
		if queryValue(q, "jql") != "" {
			return "Filter"
		}
		return "Search"
	case "settings":
		return "Settings"
	case "project":
		if len(parts) >= 3 {
			return parts[2]
		}
		if len(parts) == 2 {
			if n := a.names["project:"+parts[1]]; n != "" {
				return n
			}
			return parts[1]
		}
	case "board":
		if len(parts) == 2 {
			if n := a.names["board:"+parts[1]]; n != "" {
				return n
			}
			return "Board"
		}
	case "sprint":
		if len(parts) >= 3 {
			return parts[2]
		}
		if len(parts) == 2 {
			if n := a.names["sprint:"+parts[1]]; n != "" {
				return n
			}
			return "Sprint"
		}
	case "issue":
		if len(parts) == 2 {
			return parts[1]
		}
	}
	return "Kite"
}

func queryValue(raw, name string) string {
	v, err := url.ParseQuery(raw)
	if err != nil {
		return ""
	}
	return v.Get(name)
}
