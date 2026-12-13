package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"kite/internal/catalog"
	"kite/internal/jira"
	"kite/internal/local"
	"kite/internal/shelf"
	"kite/internal/site"
	"kite/internal/wiki"
)

const (
	pageSize   = 15
	freshList  = 45 * time.Second
	freshIssue = 30 * time.Second
	freshMeta  = 2 * time.Minute
	appName    = "Kite"
)

type decodedEntry struct {
	rev int
	val any
}

type cachedPage struct {
	page   jira.Page
	groups []issueGroup
}

type cachedSprint struct {
	page jira.Page
	cols []column
}

type cachedIssue struct {
	iss      jira.Issue
	desc     string
	env      string
	comments []string
}

type cachedProjects struct {
	list  []jira.Project
	paths []string
}

type cachedBoards struct {
	list       []jira.Board
	ids        []int
	sprintKeys []string
}

type cachedFilters struct {
	list []jira.Filter
	urls []string
	keys []string
}

type activeSprintItem struct {
	sprint jira.Sprint
	key    string
	path   string
}

type activeSprintsCache struct {
	sig   uint64
	valid bool
	items []activeSprintItem
}

type sprintMetaInfo struct {
	name  string
	goal  string
	state string
}

type indexCacheEntry struct {
	jql    string
	me     string
	catVer uint64
	valid  bool
	issues []jira.Issue
	groups []issueGroup
}

type paletteCacheEntry struct {
	query  string
	catVer uint64
	valid  bool
	items  []paletteItem
}

type jqlKeyCache struct {
	prefix string
	page1  string
}

// App is the window: the site, the shelf in front of it, and the tabs.
//
// The view reads the app's plain fields in bindings that also read rev,
// and everything that changes them, a handler or data arriving, ends in
// changed, which bumps rev on the main thread.
type App struct {
	win     *mygo.Window
	uictx   *ui.Context
	rev     *ui.Signal[uint64]
	ctx     context.Context
	cancel  context.CancelFunc
	dataDir string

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
	// sideRoom is whether the page leaves the sidebar its room: it lags
	// sideHidden by the slide as the sidebar hides.
	sideRoom       *ui.Signal[bool]
	updatesOn      bool
	cliWrites      bool
	hidden         map[string]hiddenItems
	hiddenRev      uint64
	sideQuery      *ui.Signal[string]
	fieldQuery     *ui.Signal[string]
	drafts         map[string]*ui.Signal[string]
	moves          map[string]move
	moveSent       map[string]bool
	md             *markdown.Options
	folded         []string
	avatars        map[string]avatarBitmap
	projectFilters map[string]projectFilter
	hiddenFields   []string
	updateVersion  string
	slow           bool

	tabs   []*Tab
	active int
	recent []string
	// lists holds the issue keys each list page shows, by its path, in
	// order, for the keys going to the next and previous issue.
	lists map[string][]string

	projectsOpen, sprintsOpen, filtersOpen *ui.Signal[bool]

	paletteOpen  *ui.Signal[bool]
	paletteQuery *ui.Signal[string]
	paletteSel   *ui.Signal[int]

	searchText *ui.Signal[string]
	search     ui.Element
	content    ui.Element
	// forcePath is the page a refresh asked for: the page of that path
	// reads its data again from the site, once.
	forcePath string

	draftURL, draftUser, draftSecret, draftCA *ui.Signal[string]
	draftAuth                                 string
	draftLanes                                int
	drafting                                  bool
	authIdx, appearIdx                        *ui.Signal[int]
	formErr                                   string
	busy                                      bool
	dbNotice                                  string
	connectGen                                int

	svcMu sync.Mutex
	names map[string]string

	decoded       map[string]decodedEntry
	jqlHashes     map[string]jqlKeyCache
	boardKeys     map[int]string
	sprintKeys    map[int]string
	sprintInfo    map[int]sprintMetaInfo
	activeSprints activeSprintsCache
	indexCache    indexCacheEntry
	paletteCache  paletteCacheEntry
	lastTitle     string
	lastSaved     []byte

	saveMu     sync.Mutex
	saveCh     chan []byte
	saveDone   chan struct{}
	saveActive bool
}

// Tab is one page stack, with its own back and forward history.
// issue is the last issue this tab opened, so a list can keep that row selected.
type Tab struct {
	ID     string
	Router *ui.Router
	issue  string
}

func newApp(dir string) *App {
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{
		ctx: ctx, cancel: cancel, dataDir: dir, rev: ui.NewSignal(uint64(0)), lists: map[string][]string{},
		lanes: 4, sideW: 248, auth: "bearer",
		projectsOpen: ui.NewSignal(true), sprintsOpen: ui.NewSignal(true), filtersOpen: ui.NewSignal(true),
		paletteOpen: ui.NewSignal(false), paletteQuery: ui.NewSignal(""), paletteSel: ui.NewSignal(0),
		searchText: ui.NewSignal(""), sideRoom: ui.NewSignal(true), sideQuery: ui.NewSignal(""), fieldQuery: ui.NewSignal(""),
		draftURL: ui.NewSignal(""), draftUser: ui.NewSignal(""), draftSecret: ui.NewSignal(""), draftCA: ui.NewSignal(""),
		authIdx: ui.NewSignal(0), appearIdx: ui.NewSignal(0),
		seen:       map[string]int{},
		names:      map[string]string{},
		decoded:    map[string]decodedEntry{},
		jqlHashes:  map[string]jqlKeyCache{},
		boardKeys:  map[int]string{},
		sprintKeys: map[int]string{},
		sprintInfo: map[int]sprintMetaInfo{},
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
		a.win.Update(func() {
			fn()
			a.changed()
		})
		return
	}
	a.post(func() {
		fn()
		a.changed()
	})
}

func (a *App) read(key string, fresh time.Duration, foreground, force bool, fetch shelf.Fetch) shelf.Entry {
	if a.shelf == nil || a.client == nil {
		return shelf.Entry{Key: key, Err: errors.New("not connected")}
	}
	return a.shelf.Read(a.ctx, key, fresh, force, foreground, fetch)
}

func (a *App) fastRead(key string, fresh time.Duration, force bool) (shelf.Entry, bool) {
	if force || a.shelf == nil || a.client == nil {
		return shelf.Entry{}, false
	}
	return a.shelf.FastRead(key, fresh)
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

func (a *App) searchKeyFor(jql string, start int) string {
	kc, ok := a.jqlHashes[jql]
	if !ok {
		sum := sha256.Sum256([]byte(jql))
		prefix := fmt.Sprintf("search:%x:", sum[:8])
		kc = jqlKeyCache{prefix: prefix, page1: prefix + "0"}
		a.jqlHashes[jql] = kc
	}
	if start == 0 {
		return kc.page1
	}
	return kc.prefix + strconv.Itoa(start)
}

func (a *App) boardSprintKey(boardID int) string {
	if k, ok := a.boardKeys[boardID]; ok {
		return k
	}
	k := "board:" + strconv.Itoa(boardID) + ":sprints"
	a.boardKeys[boardID] = k
	return k
}

func (a *App) sprintIssuesKey(id int) string {
	if k, ok := a.sprintKeys[id]; ok {
		return k
	}
	k := "sprint:" + strconv.Itoa(id) + ":issues"
	a.sprintKeys[id] = k
	return k
}

func (a *App) loadSearch(jql string, page int, foreground, force bool) (jira.Page, shelf.Entry) {
	cp, e := a.loadSearchCached(jql, page, foreground, force)
	return cp.page, e
}

func (a *App) loadSearchCached(jql string, page int, foreground, force bool) (cachedPage, shelf.Entry) {
	if page < 1 {
		page = 1
	}
	start := (page - 1) * pageSize
	key := a.searchKeyFor(jql, start)
	e, ok := a.fastRead(key, freshList, force)
	if !ok {
		e = a.read(key, freshList, foreground, force, a.searchFetch(jql, start))
	}
	cp := a.decodePageCached(key, e)
	a.take(key, e, cp.page.Issues)
	if foreground && a.shelf != nil && a.client != nil {
		if cp.page.Total > start+len(cp.page.Issues) {
			next := a.searchKeyFor(jql, start+pageSize)
			if a.shelf.NeedsPrefetch(next, freshList) {
				a.shelf.Prefetch(a.ctx, next, freshList, a.searchFetch(jql, start+pageSize))
			}
		}
		if page > 1 {
			prev := a.searchKeyFor(jql, start-pageSize)
			if a.shelf.NeedsPrefetch(prev, freshList) {
				a.shelf.Prefetch(a.ctx, prev, freshList, a.searchFetch(jql, start-pageSize))
			}
		}
	}
	return cp, e
}

func (a *App) decodePageCached(key string, e shelf.Entry) cachedPage {
	if e.Rev > 0 {
		if d, ok := a.decoded[key]; ok && d.rev == e.Rev {
			if cp, ok := d.val.(cachedPage); ok {
				return cp
			}
		}
	}
	p := decodePage(e)
	cp := cachedPage{page: p, groups: statusGroups(p.Issues)}
	if e.Rev > 0 && len(e.Body) > 0 {
		a.decoded[key] = decodedEntry{rev: e.Rev, val: cp}
	}
	return cp
}

func (a *App) issue(key string, force bool) (jira.Issue, shelf.Entry) {
	ci, e := a.issueCached(key, force)
	return ci.iss, e
}

func (a *App) issueCached(key string, force bool) (cachedIssue, shelf.Entry) {
	key = strings.ToUpper(strings.TrimSpace(key))
	cacheKey := site.IssueKey(key)
	e, ok := a.fastRead(cacheKey, freshIssue, force)
	if !ok {
		c := a.client
		e = a.read(cacheKey, freshIssue, true, force, func(ctx context.Context, etag string) (shelf.Result, error) {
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
	}
	if e.Rev > 0 {
		if d, ok := a.decoded[cacheKey]; ok && d.rev == e.Rev {
			if ci, ok := d.val.(cachedIssue); ok {
				return ci, e
			}
		}
	}
	var ci cachedIssue
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &ci.iss)
		a.projectsCached(false)
		own := ci.iss.ProjectKey
		opts := wiki.Options{IsProject: func(p string) bool { return p == own || a.names["project:"+p] != "" }}
		ci.desc = wiki.ToMarkdownWith(ci.iss.Description, opts)
		ci.env = wiki.ToMarkdownWith(ci.iss.Environment, opts)
		ci.comments = make([]string, len(ci.iss.Comments))
		for i, com := range ci.iss.Comments {
			ci.comments[i] = wiki.ToMarkdownWith(com.Body, opts)
		}
		if e.Rev > 0 {
			a.decoded[cacheKey] = decodedEntry{rev: e.Rev, val: ci}
		}
		a.take(cacheKey, e, []jira.Issue{ci.iss})
	}
	return ci, e
}

func (a *App) projects(force bool) ([]jira.Project, shelf.Entry) {
	cp, e := a.projectsCached(force)
	return cp.list, e
}

func (a *App) projectsCached(force bool) (cachedProjects, shelf.Entry) {
	e, ok := a.fastRead("projects", freshMeta, force)
	if !ok {
		c := a.client
		e = a.read("projects", freshMeta, false, force, func(ctx context.Context, etag string) (shelf.Result, error) {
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
	}
	if e.Rev > 0 {
		if d, ok := a.decoded["projects"]; ok && d.rev == e.Rev {
			if cp, ok := d.val.(cachedProjects); ok {
				return cp, e
			}
		}
	}
	var cp cachedProjects
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &cp.list)
		cp.paths = make([]string, len(cp.list))
		for i, p := range cp.list {
			cp.paths[i] = "/project/" + p.Key
			a.names["project:"+p.Key] = p.Name
		}
		if e.Rev > 0 {
			a.decoded["projects"] = decodedEntry{rev: e.Rev, val: cp}
		}
	}
	return cp, e
}

func (a *App) boards(force bool) ([]jira.Board, shelf.Entry) {
	cb, e := a.boardsCached(force)
	return cb.list, e
}

func (a *App) boardsCached(force bool) (cachedBoards, shelf.Entry) {
	e, ok := a.fastRead("boards", freshMeta, force)
	if !ok {
		c := a.client
		e = a.read("boards", freshMeta, false, force, func(ctx context.Context, etag string) (shelf.Result, error) {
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
	}
	if e.Rev > 0 {
		if d, ok := a.decoded["boards"]; ok && d.rev == e.Rev {
			if cb, ok := d.val.(cachedBoards); ok {
				return cb, e
			}
		}
	}
	var cb cachedBoards
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &cb.list)
		cb.ids = make([]int, len(cb.list))
		cb.sprintKeys = make([]string, len(cb.list))
		for i, b := range cb.list {
			idStr := strconv.Itoa(b.ID)
			cb.ids[i] = b.ID
			cb.sprintKeys[i] = "board:" + idStr + ":sprints"
			a.names["board:"+idStr] = b.Name
		}
		if e.Rev > 0 {
			a.decoded["boards"] = decodedEntry{rev: e.Rev, val: cb}
		}
	}
	return cb, e
}

// mySprintsCached is the active sprints that hold the user's issues.
func (a *App) mySprintsCached(force bool) ([]jira.Sprint, shelf.Entry) {
	const key = "mysprints"
	e, ok := a.fastRead(key, freshMeta, force)
	if !ok {
		c := a.client
		e = a.read(key, freshMeta, false, force, func(ctx context.Context, etag string) (shelf.Result, error) {
			list, et, notMod, err := c.MySprints(ctx, etag)
			if err != nil {
				return shelf.Result{}, err
			}
			if notMod {
				return shelf.Result{NotModified: true, ETag: et}, nil
			}
			b, err := json.Marshal(list)
			return shelf.Result{Body: b, ETag: et}, err
		})
	}
	if e.Rev > 0 {
		if d, ok := a.decoded[key]; ok && d.rev == e.Rev {
			if list, ok := d.val.([]jira.Sprint); ok {
				return list, e
			}
		}
	}
	var list []jira.Sprint
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &list)
		for _, s := range list {
			a.names["sprint:"+strconv.Itoa(s.ID)] = s.Name
			info := a.sprintInfo[s.ID]
			info.name, info.state = s.Name, "active"
			if s.Goal != "" {
				info.goal = s.Goal
			}
			a.sprintInfo[s.ID] = info
		}
		if e.Rev > 0 {
			a.decoded[key] = decodedEntry{rev: e.Rev, val: list}
		}
	}
	return list, e
}

func (a *App) sprints(boardID int, force bool) ([]jira.Sprint, shelf.Entry) {
	return a.sprintsByKey(boardID, a.boardSprintKey(boardID), force)
}

func (a *App) sprintsByKey(boardID int, key string, force bool) ([]jira.Sprint, shelf.Entry) {
	e, ok := a.fastRead(key, freshMeta, force)
	if !ok {
		c := a.client
		e = a.read(key, freshMeta, false, force, func(ctx context.Context, etag string) (shelf.Result, error) {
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
	}
	if e.Rev > 0 {
		if d, ok := a.decoded[key]; ok && d.rev == e.Rev {
			if list, ok := d.val.([]jira.Sprint); ok {
				return list, e
			}
		}
	}
	var list []jira.Sprint
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &list)
		for _, s := range list {
			a.names["sprint:"+strconv.Itoa(s.ID)] = s.Name
			a.sprintInfo[s.ID] = sprintMetaInfo{name: s.Name, goal: s.Goal, state: s.State}
		}
		if e.Rev > 0 {
			a.decoded[key] = decodedEntry{rev: e.Rev, val: list}
		}
	}
	return list, e
}

func (a *App) loadSprint(id, page int, force bool) (jira.Page, shelf.Entry) {
	cs, e := a.loadSprintCached(id, page, force)
	return cs.page, e
}

func (a *App) loadSprintCached(id, page int, force bool) (cachedSprint, shelf.Entry) {
	if page < 1 {
		page = 1
	}
	key := a.sprintIssuesKey(id)
	e, ok := a.fastRead(key, freshList, force)
	if !ok {
		c := a.client
		e = a.read(key, freshList, true, force, func(ctx context.Context, etag string) (shelf.Result, error) {
			p0, et0, notMod, err := c.SprintIssues(ctx, id, 0, 50, etag)
			if err != nil {
				return shelf.Result{}, err
			}
			if notMod {
				return shelf.Result{NotModified: true, ETag: et0}, nil
			}
			all := jira.Page{Total: p0.Total, Issues: p0.Issues}
			step := len(p0.Issues)
			capTotal := p0.Total
			if capTotal > 500 {
				capTotal = 500
			}
			if step > 0 && capTotal > step {
				var starts []int
				for start := step; start < capTotal && len(starts) < 9; start += step {
					starts = append(starts, start)
				}
				if len(starts) > 0 {
					pages := make([]jira.Page, len(starts))
					errs := make([]error, len(starts))
					var wg sync.WaitGroup
					for i, start := range starts {
						wg.Add(1)
						go func(idx, off int) {
							defer wg.Done()
							p, _, _, perr := c.SprintIssues(ctx, id, off, 50, "")
							pages[idx] = p
							errs[idx] = perr
						}(i, start)
					}
					wg.Wait()
					for i, perr := range errs {
						if perr != nil {
							return shelf.Result{}, perr
						}
						if len(pages[i].Issues) == 0 {
							break
						}
						all.Issues = append(all.Issues, pages[i].Issues...)
					}
					et0 = ""
				}
			}
			all.Limit = len(all.Issues)
			b, err := json.Marshal(all)
			return shelf.Result{Body: b, ETag: et0}, err
		})
	}
	if e.Rev > 0 {
		if d, ok := a.decoded[key]; ok && d.rev == e.Rev {
			if cs, ok := d.val.(cachedSprint); ok {
				return cs, e
			}
		}
	}
	p := decodePage(e)
	cs := cachedSprint{page: p, cols: groupIssues(p.Issues)}
	if e.Rev > 0 && len(e.Body) > 0 {
		a.decoded[key] = decodedEntry{rev: e.Rev, val: cs}
	}
	a.take(key, e, p.Issues)
	return cs, e
}

func (a *App) filters(force bool) ([]jira.Filter, shelf.Entry) {
	cf, e := a.filtersCached(force)
	return cf.list, e
}

func (a *App) filtersCached(force bool) (cachedFilters, shelf.Entry) {
	e, ok := a.fastRead("filters", freshMeta, force)
	if !ok {
		c := a.client
		e = a.read("filters", freshMeta, false, force, func(ctx context.Context, etag string) (shelf.Result, error) {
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
	}
	if e.Rev > 0 {
		if d, ok := a.decoded["filters"]; ok && d.rev == e.Rev {
			if cf, ok := d.val.(cachedFilters); ok {
				return cf, e
			}
		}
	}
	var cf cachedFilters
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &cf.list)
		cf.urls = make([]string, len(cf.list))
		cf.keys = make([]string, len(cf.list))
		for i, f := range cf.list {
			cf.urls[i] = "/search?jql=" + urlQuery(f.JQL)
			cf.keys[i] = "f" + f.ID
		}
		if e.Rev > 0 {
			a.decoded["filters"] = decodedEntry{rev: e.Rev, val: cf}
		}
	}
	return cf, e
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
	if a.shelf == nil || len(issues) == 0 {
		return
	}
	var batch []shelf.StoredEntry
	for i := range issues {
		iss := &issues[i]
		if iss.Key == "" {
			continue
		}
		ikey := "issue:" + iss.Key
		if a.shelf.Has(ikey) {
			continue
		}
		b, err := json.Marshal(iss)
		if err != nil {
			continue
		}
		batch = append(batch, shelf.StoredEntry{Key: ikey, Body: b})
	}
	if len(batch) > 0 {
		a.shelf.SeedBatch(batch)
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
	a.decoded = map[string]decodedEntry{}
	a.sprintInfo = map[int]sprintMetaInfo{}
	a.activeSprints = activeSprintsCache{}
	a.indexCache = indexCacheEntry{}
	a.paletteCache = paletteCacheEntry{}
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

func (a *App) setContext(c *ui.Context) {
	a.svcMu.Lock()
	a.uictx = c
	a.svcMu.Unlock()
}

func (a *App) context() *ui.Context {
	a.svcMu.Lock()
	defer a.svcMu.Unlock()
	return a.uictx
}

// post runs fn on the main thread, or now when no window shows yet.
func (a *App) post(fn func()) {
	if c := a.context(); c != nil {
		c.Post(fn)
		return
	}
	fn()
}

// changed shows what the app's fields hold now. It runs on the main
// thread; invalidate is for other goroutines.
func (a *App) changed() { a.rev.Set(a.rev.Peek() + 1) }

// watch makes the binding calling it run again when the app changes.
func (a *App) watch() { a.rev.Get() }

// act is a handler that changes the app and shows it.
func (a *App) act(fn func()) func() {
	return func() {
		fn()
		a.changed()
	}
}

func (a *App) invalidate() {
	if c := a.context(); c != nil {
		c.Post(a.changed)
	}
}

func (a *App) writeClipboard(text string) {
	if c := a.context(); c != nil {
		c.WriteClipboard(text)
	}
}

func (a *App) openURL(u string) {
	if c := a.context(); c != nil {
		c.OpenURL(u)
	}
}

func (a *App) useSample() { a.swap(jira.SampleClient(), site.SampleFile) }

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
	a.swap(client, site.File(a.baseURL))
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

	Hidden         map[string]hiddenItems   `json:"hidden,omitempty"`
	Folded         []string                 `json:"folded,omitempty"`
	HiddenFields   []string                 `json:"hiddenFields,omitempty"`
	ProjectFilters map[string]projectFilter `json:"projectFilters,omitempty"`
	CLIWrites      bool                     `json:"cliWrites,omitempty"`
}

// hiddenItems are what one site keeps out of the sidebar.
type hiddenItems struct {
	Projects []string `json:"projects,omitempty"`
	Filters  []string `json:"filters,omitempty"`
	Follow   []int    `json:"follow,omitempty"`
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
		a.lastSaved = b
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
	a.sideRoom.Set(!s.SideHidden)
	a.recent = s.Recent
	a.hidden = s.Hidden
	a.folded, a.hiddenFields, a.projectFilters = s.Folded, s.HiddenFields, s.ProjectFilters
	a.cliWrites = s.CLIWrites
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
			a.tabs = append(a.tabs, &Tab{ID: a.nextID(), Router: newRouter(path)})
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

func (a *App) marshalSettings() []byte {
	s := settings{
		BaseURL: a.baseURL, Auth: a.auth, User: a.user, CAFile: a.caFile,
		Appearance: a.appearance, Lanes: a.lanes, Sidebar: a.sideW, SideHidden: a.sideHidden,
		Sample: a.sample, Slow: a.slow, Active: a.active, Recent: a.recent,
		Hidden: a.hidden, Folded: a.folded, HiddenFields: a.hiddenFields, ProjectFilters: a.projectFilters,
		CLIWrites: a.cliWrites,
	}
	s.Tabs = make([]string, len(a.tabs))
	for i, t := range a.tabs {
		s.Tabs[i] = t.Router.Location()
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil
	}
	return b
}

func (a *App) writeSettings(b []byte) {
	if a.dataDir == "" || len(b) == 0 {
		return
	}
	_ = os.MkdirAll(a.dataDir, 0o700)
	_ = os.WriteFile(a.settingsPath(), b, 0o600)
}

func (a *App) save() {
	if a.dataDir == "" {
		return
	}
	b := a.marshalSettings()
	if len(b) == 0 || bytes.Equal(b, a.lastSaved) {
		return
	}
	a.lastSaved = b
	if a.win == nil {
		a.writeSettings(b)
		return
	}
	a.saveMu.Lock()
	if !a.saveActive {
		a.saveCh = make(chan []byte, 1)
		a.saveDone = make(chan struct{})
		a.saveActive = true
		ch := a.saveCh
		done := a.saveDone
		go func() {
			defer close(done)
			for payload := range ch {
				a.writeSettings(payload)
			}
		}()
	}
	select {
	case a.saveCh <- b:
	default:
		select {
		case <-a.saveCh:
		default:
		}
		a.saveCh <- b
	}
	a.saveMu.Unlock()
}

func (a *App) saveNow() {
	if a.dataDir == "" {
		return
	}
	a.saveMu.Lock()
	if a.saveActive {
		close(a.saveCh)
		done := a.saveDone
		a.saveActive = false
		a.saveMu.Unlock()
		<-done
	} else {
		a.saveMu.Unlock()
	}
	b := a.marshalSettings()
	if len(b) == 0 || bytes.Equal(b, a.lastSaved) {
		return
	}
	a.lastSaved = b
	a.writeSettings(b)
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
	t := &Tab{ID: a.nextID(), Router: newRouter(path)}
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

// newRouter is a tab's history. Pages show at once: a slide on every
// click reads as the screen shifting.
func newRouter(path string) *ui.Router {
	r := ui.NewRouter(path)
	r.Transition = ui.PageNone
	return r
}

func (a *App) openIssue(key string, newTab bool) {
	key = strings.ToUpper(strings.TrimSpace(key))
	if !looksLikeKey(key) {
		return
	}
	a.noteRecent(key)
	t := a.tab()
	if t != nil {
		t.issue = key
	}
	if newTab {
		from := "/work"
		if t != nil {
			from = t.Router.Location()
		}
		tab := a.addTab(from)
		tab.issue = key
		tab.Router.Push(issueURL(from, key))
		return
	}
	if t == nil {
		a.addTab("/issue/" + key).issue = key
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

func (a *App) currentIssueKey() string {
	t := a.tab()
	if t == nil {
		return ""
	}
	return issueKeyOf(t.Router.Path())
}

func issueKeyOf(path string) string {
	if i := strings.LastIndex(path, "/"); i >= 0 && looksLikeKey(path[i+1:]) {
		return strings.ToUpper(path[i+1:])
	}
	return ""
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
	if len(a.recent) > 0 && strings.EqualFold(a.recent[0], key) {
		return
	}
	out := make([]string, 0, min(len(a.recent)+1, 12))
	out = append(out, key)
	for _, k := range a.recent {
		if !strings.EqualFold(k, key) && len(out) < 12 {
			out = append(out, k)
		}
	}
	a.recent = out
}

func (a *App) openPalette() {
	a.paletteQuery.Set("")
	a.paletteSel.Set(0)
	a.paletteOpen.Set(true)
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
	a.draftURL.Set(a.baseURL)
	a.draftUser.Set(a.user)
	a.draftCA.Set(a.caFile)
	a.draftAuth = a.auth
	if a.draftAuth == "" {
		a.draftAuth = "bearer"
	}
	a.draftSecret.Set("")
	a.draftLanes = a.lanes
	if a.draftLanes < 1 {
		a.draftLanes = 4
	}
	auth := 0
	if a.draftAuth == "basic" {
		auth = 1
	}
	a.authIdx.Set(auth)
	switch a.appearance {
	case "light":
		a.appearIdx.Set(1)
	case "dark":
		a.appearIdx.Set(2)
	default:
		a.appearIdx.Set(0)
	}
	a.drafting = true
}

func (a *App) connect() {
	if a.busy {
		return
	}
	a.busy = true
	a.formErr = ""
	base := strings.TrimSpace(a.draftURL.Peek())
	auth := "bearer"
	if a.authIdx.Peek() == 1 {
		auth = "basic"
	}
	user, secret, ca := strings.TrimSpace(a.draftUser.Peek()), a.draftSecret.Peek(), strings.TrimSpace(a.draftCA.Peek())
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
			var wg sync.WaitGroup
			wg.Add(1)
			go func() {
				defer wg.Done()
				srv, _, _, _ = client.Server(ctx, "")
			}()
			me, _, _, err = client.Myself(ctx, "")
			wg.Wait()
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
			a.swap(client, site.File(base))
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
	path, q, _ := strings.Cut(loc, "?")
	path = strings.Trim(path, "/")
	if path == "" {
		return "Your work"
	}
	first, rest, hasRest := strings.Cut(path, "/")
	switch first {
	case "work":
		if hasRest && !strings.Contains(rest, "/") {
			return rest
		}
		return "Your work"
	case "recent":
		if hasRest && !strings.Contains(rest, "/") {
			return rest
		}
		return "Recent"
	case "search":
		if hasRest && !strings.Contains(rest, "/") {
			return rest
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
		if hasRest {
			second, third, hasThird := strings.Cut(rest, "/")
			if hasThird && third != "" {
				if idx := strings.IndexByte(third, '/'); idx >= 0 {
					return third[:idx]
				}
				return third
			}
			if n := a.names["project:"+second]; n != "" {
				return n
			}
			return second
		}
	case "board":
		if hasRest && !strings.Contains(rest, "/") {
			if n := a.names["board:"+rest]; n != "" {
				return n
			}
			return "Board"
		}
	case "sprint":
		if hasRest {
			second, third, hasThird := strings.Cut(rest, "/")
			if hasThird && third != "" {
				if idx := strings.IndexByte(third, '/'); idx >= 0 {
					return third[:idx]
				}
				return third
			}
			if n := a.names["sprint:"+second]; n != "" {
				return n
			}
			return "Sprint"
		}
	case "issue":
		if hasRest && !strings.Contains(rest, "/") {
			return rest
		}
	}
	return "Kite"
}

func queryValue(raw, name string) string {
	if raw == "" {
		return ""
	}
	v, err := url.ParseQuery(raw)
	if err != nil {
		return ""
	}
	return v.Get(name)
}
