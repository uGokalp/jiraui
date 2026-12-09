package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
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

func (a *App) projectPage(r *ui.Route, pkey string) {
	r.Title(func() string {
		a.watch()
		if name := a.names["project:"+pkey]; name != "" {
			return name
		}
		return pkey
	})
	filter := func() projectFilter { a.watch(); return a.projectFilters[pkey] }
	look := func() string {
		f := filter()
		return strings.Join(f.Quick, ",") + "|" + f.Component + "|" + strings.Join(a.components(pkey), "\x00")
	}
	ui.DynamicOn(look, func(string) {
		f := a.projectFilters[pkey]
		ui.Row().Style(s.Padding(12, 16, 4, 16), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			for _, q := range quickFilters {
				on := slices.Contains(f.Quick, q.id)
				chip(q.label, on).OnClick(a.act(func() {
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
				}))
			}
			if comps := a.components(pkey); len(comps) > 0 {
				opts := append([]string{"Any component"}, comps...)
				chosen := f.Component
				if chosen == "" {
					chosen = opts[0]
				}
				sel := ui.NewSignal(chosen)
				ui.Select(sel, opts).Label("Component")
				ui.Watch(sel.Get, func(v, prev string) {
					if prev == "" || v == prev {
						return
					}
					next := f
					next.Component = v
					if v == opts[0] {
						next.Component = ""
					}
					a.setProjectFilter(pkey, next)
					a.changed()
				})
			}
			if len(f.Quick) > 0 || f.Component != "" {
				textButton("Clear").OnClick(a.act(func() { a.setProjectFilter(pkey, projectFilter{}) }))
			}
		})
	})
	a.listPage(r, "", func() string { return projectJQL(pkey, filter()) }, "/project/"+pkey)
}

func chip(label string, on bool) ui.Element {
	b := ui.Box().Role(ui.RoleCheckBox).Checked(on).Label(label).
		Style(s.Height(26), s.Padding(0, 10), s.Radius(13), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.BorderWidth(1), quick)
	if on {
		b.Style(s.Background(k.accent.Alpha(0.14)), s.BorderColor(k.accent.Alpha(0.35)), s.TextColor(k.accent))
	} else {
		b.Style(s.BorderColor(k.line), s.TextColor(k.textMuted), s.Hover(s.Background(k.hover), s.TextColor(k.text)))
	}
	return b.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(550))
	})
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
