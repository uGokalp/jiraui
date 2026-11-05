package main

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"

	"kite/internal/jira"
)

func (a *App) sidebar(c *ui.Context, k *colors) {
	t := a.tab()
	sel := "/work"
	if t != nil {
		sel = listPath(t.Router.Path())
	}
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		side := ui.Sidebar(c, &sel, func() {
			ui.SidebarSection(c, "Work", nil, func() {
				ui.SidebarItem(c, "/work", icon("inbox"), "Your work")
				ui.SidebarItem(c, "/recent", icon("clock"), "Recent")
			})
			projects, _ := a.projects(false)
			ui.SidebarSection(c, "Projects", &a.projectsOpen, func() {
				for _, p := range projects {
					ui.SidebarItem(c.Key(p.Key), "/project/"+p.Key, icon("folder"), p.Name)
				}
			})
			a.sprintSection(c)
			filters, _ := a.filters(false)
			if len(filters) > 0 {
				ui.SidebarSection(c, "Filters", &a.filtersOpen, func() {
					for _, f := range filters {
						ui.SidebarItem(c.Key("f"+f.ID), "/search?jql="+urlQuery(f.JQL), icon("bookmark"), f.Name)
					}
				})
			}
		}).Grow(1)
		if side.Changed() && t != nil && sel != t.Router.Path() && sel != "/no-sprint" {
			t.Router.Push(sel)
			a.save()
		}
		a.sideFooter(c, k)
	})
}

func (a *App) sprintSection(c *ui.Context) {
	boards, _ := a.boards(false)
	var active []jira.Sprint
	for _, b := range boards {
		sprints, _ := a.sprints(b.ID, false)
		for _, s := range sprints {
			if s.State == "active" {
				active = append(active, s)
			}
		}
	}
	ui.SidebarSection(c, "Active sprints", &a.sprintsOpen, func() {
		if len(active) == 0 {
			ui.SidebarItem(c, "/no-sprint", nil, "No active sprint")
			return
		}
		for _, s := range active {
			ui.SidebarItem(c.Key(fmt.Sprintf("s%d", s.ID)), "/sprint/"+strconv.Itoa(s.ID), icon("kanban"), s.Name)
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
		n := 0
		if a.cat != nil {
			n = a.cat.Len()
		}
		ui.Text(c, fmt.Sprintf("%s · %d cached", site, n)).FontSize(11).TextColor(k.textFaint).SingleLine().Ellipsis("…")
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
