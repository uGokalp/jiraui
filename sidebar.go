package main

import (
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kite/internal/jira"
)

// sideItem is an item of a sidebar section, as plain values.
type sideItem struct {
	key, path, label string
}

func (a *App) sidebar() {
	sel := ui.NewSignal("/work")
	ui.Watch(func() string {
		a.watch()
		if t := a.tab(); t != nil {
			return sidebarSelection(t.Router.Location())
		}
		return "/work"
	}, func(v, _ string) { sel.Set(v) })
	ui.Watch(sel.Get, func(v, _ string) {
		t := a.tab()
		if t == nil || v == "" || v == "/no-sprint" || v == sidebarSelection(t.Router.Location()) {
			return
		}
		t.Router.Push(v)
		a.save()
		a.changed()
		a.content.Focus(ui.FocusOptions{PreventScroll: true})
	})
	// item is a sidebar row whose chosen look is a shade, with the focus
	// or without it, as Codex's.
	item := func(path, glyph, label string) ui.Element {
		var svg *ui.SVG
		if glyph != "" {
			svg = icon(glyph)
		}
		return ui.SidebarItem(path, svg, label).Style(s.Dynamic(func() s.Attr {
			if sel.Get() != path {
				return s.Attr{}
			}
			return s.Of(s.Background(k.panelSel), s.TextColor(k.text), s.Hover(s.Background(k.panelSel)))
		}))
	}
	key := func(it sideItem) string { return it.key }
	projects := func() []sideItem {
		a.watch()
		cp, _ := a.projectsCached(false)
		var out []sideItem
		for i, p := range cp.list {
			if !a.projectHidden(p.Key) {
				out = append(out, sideItem{key: p.Key, path: cp.paths[i], label: p.Name})
			}
		}
		byRank(out, a.projectRanks(), func(it sideItem) string { return it.key })
		return out
	}
	filters := func() []sideItem {
		a.watch()
		cf, _ := a.filtersCached(false)
		var out []sideItem
		for i, f := range cf.list {
			if !a.filterHidden(f.ID) {
				out = append(out, sideItem{key: cf.keys[i], path: cf.urls[i], label: f.Name})
			}
		}
		return out
	}
	sprints := ui.NewMemoFunc(func() []sideItem {
		a.watch()
		var out []sideItem
		for _, it := range a.activeSprintItems() {
			out = append(out, sideItem{key: it.key, path: it.path, label: it.sprint.Name})
		}
		return out
	}, nil)
	c := ui.Current()
	dark := ui.NewMemo(func() bool { return c.Theme().Dark })
	ui.Themed(func() *ui.Theme { return sideTheme(dark.Get()) }).Style(s.Grow(1), s.MinHeight(0), s.Background(s.Transparent)).Children(func() {
		ui.Sidebar(sel, func() {
			ui.SidebarSection("Work", nil, func() {
				item("/work", "inbox", "Your work").Children(func() { sideCount(a.workCount) })
				item("/recent", "clock", "Recent").Children(func() {
					sideCount(func() string { a.watch(); return countLabel(len(a.recent)) })
				})
			})
			ui.SidebarSection("Projects", a.projectsOpen, func() {
				ui.For(projects, key, func(it sideItem) {
					item(it.path, "folder", it.label).Children(func() { sideCount(it.key) })
				})
			})
			ui.SidebarSection("Active sprints", a.sprintsOpen, func() {
				ui.Show(func() bool { return len(sprints.Get()) == 0 }, func() {
					item("/no-sprint", "", "No active sprint")
				})
				ui.For(sprints, key, func(it sideItem) { item(it.path, "kanban", it.label) })
			})
			ui.Show(func() bool { return len(filters()) > 0 }, func() {
				// Made inside Show, the section does not see the ones above it,
				// so it takes their spacing itself.
				ui.SidebarSection("Filters", a.filtersOpen, func() {
					ui.For(filters, key, func(it sideItem) { item(it.path, "bookmark", it.label) })
				}).Style(s.Padding(12, 0, 0, 0))
			})
		}).Style(s.Grow(1), s.MinHeight(0), s.Background(s.Transparent))
		a.sideFooter()
	})
}

// activeSprintItems are the sprints the sidebar lists: those the user's
// issues are in, then the active sprint of each board followed.
func (a *App) activeSprintItems() []activeSprintItem {
	mine, me := a.mySprintsCached(false)
	cb, be := a.boardsCached(false)
	sig := uint64(be.Rev)*1099511628211 ^ uint64(me.Rev)<<20 ^ a.hiddenRev<<40
	for i, bid := range cb.ids {
		if !a.boardFollowed(bid) {
			continue
		}
		_, se := a.sprintsByKey(bid, cb.sprintKeys[i], false)
		sig ^= uint64(se.Rev) + 0x9e3779b97f4a7c15 + (sig << 6) + (sig >> 2)
	}
	if a.activeSprints.valid && a.activeSprints.sig == sig {
		return a.activeSprints.items
	}
	var items []activeSprintItem
	seen := map[int]bool{}
	add := func(sp jira.Sprint) {
		if seen[sp.ID] {
			return
		}
		seen[sp.ID] = true
		id := strconv.Itoa(sp.ID)
		items = append(items, activeSprintItem{sprint: sp, key: "s" + id, path: "/sprint/" + id})
	}
	for _, sp := range mine {
		add(sp)
	}
	for i, bid := range cb.ids {
		if !a.boardFollowed(bid) {
			continue
		}
		list, _ := a.sprintsByKey(bid, cb.sprintKeys[i], false)
		// Jira lists a board's sprints oldest first; the newest active
		// one is the board's current sprint.
		for _, sp := range slices.Backward(list) {
			if sp.State == "active" {
				add(sp)
			}
		}
	}
	a.activeSprints = activeSprintsCache{sig: sig, valid: true, items: items}
	return items
}

type footer struct {
	who, site, avatar string
}

func (a *App) sideFooter() {
	c := ui.Current()
	// Space(2.5) is the sidebar's own padding and Space(2) the item's, so
	// the avatar lines up with the icons above it. The row is the pager's
	// height, and the pane below it is inset by the card's gap.
	inset := s.Dynamic(func() s.Attr {
		th := c.Theme()
		return s.Padding(0, 12, 0, th.Space(2.5)+th.Space(2))
	})
	who := ui.NewMemo(func() footer {
		a.watch()
		f := footer{who: "Not signed in", site: "Sample", avatar: a.me.Avatar}
		if a.me.Display != "" {
			f.who = a.me.Display
		} else if a.sample {
			f.who = "Mira Chen"
		}
		if !a.sample && a.srv.Title != "" {
			f.site = a.srv.Title
		} else if !a.sample && a.baseURL != "" {
			f.site = a.baseURL
		}
		return f
	})
	ui.Row().Style(s.Height(footerH), s.NoShrink(true), s.Gap(4), s.Align(s.Center),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(k.line)).Children(func() {
		a.account(who, inset)
		a.updateButton()
	})
}

func (a *App) account(who *ui.Memo[footer], inset s.Attr) {
	ui.Row().Role(ui.RoleButton).Label(func() string { return who.Get().who }).
		Style(s.Height(footerH-1), s.Grow(1), s.MinWidth(0), inset, s.Gap(8), s.Align(s.Center), hoverable).
		OnClick(a.act(a.openSettings)).
		Children(func() {
			ui.DynamicOn(who.Get, func(f footer) {
				a.avatarOf(f.who, f.avatar, 0)
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(f.who).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(k.text), oneLine)
					ui.Text(f.site).Style(s.FontSize(11), s.TextColor(k.textFaint), oneLine)
				})
			})
		})
}

var sideThemes [2]*ui.Theme

// sideTheme is the window's theme with the accent taken out: the sidebar
// is gray, its icons muted and its chosen item a shade, not a color.
func sideTheme(dark bool) *ui.Theme {
	i := 0
	if dark {
		i = 1
	}
	if t := sideThemes[i]; t != nil {
		return t
	}
	var t ui.Theme
	if dark {
		t = *ui.DarkTheme()
		t.Accent, t.AccentHover, t.AccentPressed = s.Hex("#a1a1a6"), s.RGBA(255, 255, 255, 0.12), s.RGBA(255, 255, 255, 0.14)
		t.AccentText = s.Hex("#ffffff")
		t.SurfaceHover, t.SurfacePressed = s.RGBA(255, 255, 255, 0.06), s.RGBA(255, 255, 255, 0.1)
	} else {
		t = *ui.LightTheme()
		t.Accent, t.AccentHover, t.AccentPressed = s.Hex("#6e6e73"), s.RGBA(0, 0, 0, 0.08), s.RGBA(0, 0, 0, 0.1)
		t.AccentText = s.Hex("#1d1d1f")
		t.SurfaceHover, t.SurfacePressed = s.RGBA(0, 0, 0, 0.045), s.RGBA(0, 0, 0, 0.07)
	}
	t.InactiveAccent = t.Accent
	sideThemes[i] = &t
	return &t
}

// workCount is how many issues are yours and open, once a page of them
// has been read.
func (a *App) workCount() string {
	a.watch()
	cp, e := a.loadSearchCached(workJQL, 1, false, false)
	if len(e.Body) == 0 {
		return ""
	}
	return countLabel(cp.page.Total)
}

func countLabel(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// sideCount is the faint figure at the end of a sidebar item: a count,
// or a project's key.
func sideCount[V ui.StringValue](text V) {
	ui.Text(text).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(k.textFaint), s.FontFeatures("tnum"), s.NoShrink(true))
}
