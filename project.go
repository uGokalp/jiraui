package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"kite/internal/shelf"
)

type quickFilter struct{ id, label, jql string }

var quickFilters = []quickFilter{
	{"mine", "Assigned to me", "assignee = currentUser()"},
	{"reported", "Reported by me", "reporter = currentUser()"},
	{"unassigned", "Unassigned", "assignee is EMPTY"},
	{"open", "Open", "resolution = Unresolved"},
	{"progress", "In progress", `statusCategory = "In Progress"`},
	{"sprint", "Current sprint", "sprint in openSprints()"},
	{"bugs", "Bugs", "issuetype = Bug"},
	{"recent", "Updated this week", "updated >= -7d"},
}

// exclusive pairs filters that cannot both hold.
var exclusive = map[string]string{"mine": "unassigned", "unassigned": "mine"}

// projectFilter is what a project's list is narrowed to, kept per project.
type projectFilter struct {
	Quick     []string `json:"quick,omitempty"`
	Component string   `json:"component,omitempty"`
}

func projectJQL(pkey string, f projectFilter) string {
	parts := []string{"project = " + jqlQuote(pkey)}
	for _, q := range quickFilters {
		if slices.Contains(f.Quick, q.id) {
			parts = append(parts, q.jql)
		}
	}
	if f.Component != "" {
		parts = append(parts, "component = "+jqlQuote(f.Component))
	}
	return strings.Join(parts, " AND ") + " ORDER BY updated DESC"
}

func (a *App) setProjectFilter(pkey string, f projectFilter) {
	if a.projectFilters == nil {
		a.projectFilters = map[string]projectFilter{}
	}
	if len(f.Quick) == 0 && f.Component == "" {
		delete(a.projectFilters, pkey)
	} else {
		a.projectFilters[pkey] = f
	}
	if t := a.tab(); t != nil && pageNum(t.Router.Query("page")) > 1 {
		t.Router.Replace("/project/" + pkey)
	}
	a.save()
}

func (a *App) projectPage(c *ui.Context, k *colors, r *ui.Route, pkey string) {
	name := a.names["project:"+pkey]
	if name == "" {
		name = pkey
	}
	r.Title(name)
	f := a.projectFilters[pkey]
	ui.Row(c).Padding(12, 16, 4, 16).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
		for _, q := range quickFilters {
			on := slices.Contains(f.Quick, q.id)
			if chip(c, k, q.label, on).Clicked() {
				next := projectFilter{Component: f.Component}
				for _, id := range f.Quick {
					if id != q.id && id != exclusive[q.id] {
						next.Quick = append(next.Quick, id)
					}
				}
				if !on {
					next.Quick = append(next.Quick, q.id)
				}
				a.setProjectFilter(pkey, next)
			}
		}
		if comps := a.components(pkey); len(comps) > 0 {
			opts := append([]string{"Any component"}, comps...)
			sel := f.Component
			if sel == "" {
				sel = opts[0]
			}
			if ui.Select(c, &sel, opts).Label("Component").Changed() {
				next := f
				next.Component = sel
				if sel == opts[0] {
					next.Component = ""
				}
				a.setProjectFilter(pkey, next)
			}
		}
		if len(f.Quick) > 0 || f.Component != "" {
			if textButton(c, k, "Clear").Clicked() {
				a.setProjectFilter(pkey, projectFilter{})
			}
		}
	})
	a.listPage(c, k, r, "", projectJQL(pkey, f), "/project/"+pkey)
}

func chip(c *ui.Context, k *colors, label string, on bool) ui.Element {
	b := ui.Box(c).Height(26).Padding(0, 10).Radius(13).Center().Cursor(ui.CursorPointer).
		Role(ui.RoleCheckBox).Checked(on).Label(label)
	ink := k.textMuted
	switch {
	case on:
		b.Background(k.accent.Alpha(0.14)).Border(1, k.accent.Alpha(0.35))
		ink = k.accent
	case b.Hovered():
		b.Background(k.hover).Border(1, k.line)
		ink = k.text
	default:
		b.Border(1, k.line)
	}
	b.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
	b.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(550).TextColor(ink)
	})
	return b
}

func (a *App) components(pkey string) []string {
	key := "components:" + pkey
	e, ok := a.fastRead(key, freshMeta, false)
	if !ok {
		c := a.client
		e = a.read(key, freshMeta, false, false, func(ctx context.Context, etag string) (shelf.Result, error) {
			list, et, notMod, err := c.Components(ctx, pkey, etag)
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
	if d, ok := a.decoded[key]; ok && d.rev == e.Rev && e.Rev > 0 {
		list, _ := d.val.([]string)
		return list
	}
	var list []string
	if len(e.Body) > 0 {
		_ = json.Unmarshal(e.Body, &list)
		if e.Rev > 0 {
			a.decoded[key] = decodedEntry{rev: e.Rev, val: list}
		}
	}
	return list
}
