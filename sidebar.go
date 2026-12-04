package main

import (
	"strconv"

	"github.com/egoist/mygo/ui"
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
					ui.SidebarItem(c.Key(p.Key), cp.paths[i], icon("folder"), p.Name)
				}
			})
			a.sprintSection(c)
			cf, _ := a.filtersCached(false)
			if len(cf.list) > 0 {
				ui.SidebarSection(c, "Filters", &a.filtersOpen, func() {
					for i, f := range cf.list {
						ui.SidebarItem(c.Key(cf.keys[i]), cf.urls[i], icon("bookmark"), f.Name)
					}
				})
			}
		}).Grow(1)
		if side.Changed() && t != nil && sel != "" && sel != t.Router.Location() && sel != "/no-sprint" {
			t.Router.Push(sel)
			a.save()
		}
		a.sideFooter(c, k)
	})
}

func (a *App) sprintSection(c *ui.Context) {
	cb, be := a.boardsCached(false)
	sig := uint64(be.Rev) * 1099511628211
	for i, bid := range cb.ids {
		_, se := a.sprintsByKey(bid, cb.sprintKeys[i], false)
		sig ^= uint64(se.Rev) + 0x9e3779b97f4a7c15 + (sig << 6) + (sig >> 2)
	}
	if !a.activeSprints.valid || a.activeSprints.sig != sig {
		var items []activeSprintItem
		for i, bid := range cb.ids {
			sprints, _ := a.sprintsByKey(bid, cb.sprintKeys[i], false)
			for _, s := range sprints {
				if s.State == "active" {
					idStr := strconv.Itoa(s.ID)
					items = append(items, activeSprintItem{
						sprint: s,
						key:    "s" + idStr,
						path:   "/sprint/" + idStr,
					})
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
	ui.Column(c).Padding(8, 12, 12, 12).Gap(2).BorderWidth(1, 0, 0, 0).BorderColor(k.line).Children(func() {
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
		ui.Text(c, who).FontSize(12).FontWeight(600).TextColor(k.text).SingleLine().Ellipsis("…")
		ui.Text(c, site).FontSize(11).TextColor(k.textFaint).SingleLine().Ellipsis("…")
		ui.Row(c).Gap(4).Padding(4, 0, 0, 0).Children(func() {
			if iconButton(c, k, "panel-left", "Hide Sidebar", 26, 14).Clicked() {
				a.sideHidden = true
				a.save()
			}
			if iconButton(c, k, "settings", "Settings", 26, 14).Clicked() {
				a.openSettings()
			}
		})
	})
}
