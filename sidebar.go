package main

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"kite/internal/jira"
)

func (a *App) sidebar(c *ui.Context, k *colors) {
	t := a.tab()
	sel := "/work"
	if t != nil {
		sel = sidebarSelection(t.Router.Location())
	}
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		side := ui.Sidebar(c, &sel, func() {
			ui.SidebarSection(c, "Work", nil, func() {
				ui.SidebarItem(c, "/work", icon("inbox"), "Your work")
				ui.SidebarItem(c, "/recent", icon("clock"), "Recent")
			})
			cp, _ := a.projectsCached(false)
			ui.SidebarSection(c, "Projects", &a.projectsOpen, func() {
				for i, p := range cp.list {
					if a.projectHidden(p.Key) {
						continue
					}
					ui.SidebarItem(c.Key(p.Key), cp.paths[i], icon("folder"), p.Name)
				}
			})
			a.sprintSection(c)
			cf, _ := a.filtersCached(false)
			if len(cf.list) > 0 {
				ui.SidebarSection(c, "Filters", &a.filtersOpen, func() {
					for i, f := range cf.list {
						if a.filterHidden(f.ID) {
							continue
						}
						ui.SidebarItem(c.Key(cf.keys[i]), cf.urls[i], icon("bookmark"), f.Name)
					}
				})
			}
		}).Grow(1).MinHeight(0).Background(ui.Transparent)
		if side.Changed() && t != nil && sel != "" && sel != t.Router.Location() && sel != "/no-sprint" {
			t.Router.Push(sel)
			a.focusContent = true
			a.save()
		}
		a.sideFooter(c, k)
	})
}

func (a *App) sprintSection(c *ui.Context) {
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
	if !a.activeSprints.valid || a.activeSprints.sig != sig {
		var items []activeSprintItem
		seen := map[int]bool{}
		add := func(s jira.Sprint) {
			if seen[s.ID] {
				return
			}
			seen[s.ID] = true
			idStr := strconv.Itoa(s.ID)
			items = append(items, activeSprintItem{sprint: s, key: "s" + idStr, path: "/sprint/" + idStr})
		}
		for _, s := range mine {
			add(s)
		}
		for i, bid := range cb.ids {
			if !a.boardFollowed(bid) {
				continue
			}
			sprints, _ := a.sprintsByKey(bid, cb.sprintKeys[i], false)
			for _, s := range sprints {
				if s.State == "active" {
					add(s)
				}
			}
		}
		a.activeSprints = activeSprintsCache{sig: sig, valid: true, items: items}
	}
	active := a.activeSprints.items
	ui.SidebarSection(c, "Active sprints", &a.sprintsOpen, func() {
		if len(active) == 0 {
			ui.SidebarItem(c, "/no-sprint", nil, "No active sprint")
			return
		}
		for i := range active {
			it := &active[i]
			ui.SidebarItem(c.Key(it.key), it.path, icon("kanban"), it.sprint.Name)
		}
	})
}

func (a *App) sideFooter(c *ui.Context, k *colors) {
	who := "Not signed in"
	if a.me.Display != "" {
		who = a.me.Display
	} else if a.sample {
		who = "Mira Chen"
	}
	site := "Sample"
	if !a.sample && a.srv.Title != "" {
		site = a.srv.Title
	} else if !a.sample && a.baseURL != "" {
		site = a.baseURL
	}
	// Space(2.5) is the sidebar's own padding and Space(2) the item's, so
	// the avatar lines up with the icons above it. The row is the pager's
	// height, and the pane below it is inset by the card's gap.
	inset := c.Theme().Space(2.5) + c.Theme().Space(2)
	row := ui.Row(c).Height(footerH).Padding(0, 12, 0, inset).Gap(8).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(k.line).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(who)
	if row.Hovered() {
		row.Background(k.hover)
	}
	if row.Clicked() {
		a.openSettings()
	}
	row.Children(func() {
		ui.Avatar(c, who, a.avatar(a.me.Avatar))
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, who).FontSize(12).FontWeight(600).TextColor(k.text).SingleLine().Ellipsis("…")
			ui.Text(c, site).FontSize(11).TextColor(k.textFaint).SingleLine().Ellipsis("…")
		})
	})
}
