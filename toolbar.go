package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	toolH      = 36
	toolRadius = 10
)

// crumb is one step of the path to the page shown: a page to go back up
// to, or the page itself, last.
type crumb struct {
	label, path string
}

// crumbsFor is where the page at loc sits: the list an issue was opened
// from, its project and epic, then the issue.
func (a *App) crumbsFor(loc string) []crumb {
	path, _, _ := strings.Cut(loc, "?")
	key := issueKeyOf(path)
	if key == "" {
		return []crumb{{label: a.titleFor(loc)}}
	}
	var out []crumb
	base := path[:strings.LastIndex(path, "/")]
	if base != "/issue" && base != "" {
		out = append(out, crumb{label: a.titleFor(base), path: base})
	}
	ci, _ := a.issueCached(key, false)
	iss := ci.iss
	if iss.ProjectKey != "" && !strings.HasPrefix(base, "/project/") {
		out = append(out, crumb{label: projectLabel(iss), path: "/project/" + iss.ProjectKey})
	}
	if iss.EpicKey != "" {
		out = append(out, crumb{label: iss.EpicKey, path: issueURL(path, iss.EpicKey)})
	}
	if iss.Parent != nil {
		out = append(out, crumb{label: iss.Parent.Key, path: issueURL(path, iss.Parent.Key)})
	}
	return append(out, crumb{label: key})
}

func crumbKey(list []crumb) string {
	var b strings.Builder
	for _, c := range list {
		b.WriteString(c.label)
		b.WriteByte(0)
		b.WriteString(c.path)
		b.WriteByte(0)
	}
	return b.String()
}

func sameCrumbs(x, y []crumb) bool {
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// toolbar runs under the tabs, over the page: where the page sits, and
// what can be done with it.
func (a *App) toolbar() {
	ui.Row().Style(s.Height(toolH+10), s.Padding(0, 0, 10, 0), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		a.crumbBar()
		toolGroup(func() {
			iconButton("refresh-cw", "Refresh", 30, 15).Tooltip("Refresh  " + cmdRefresh.Keys).OnClick(a.act(a.refresh))
		})
		ui.Show(func() bool { a.watch(); return a.currentIssueKey() != "" }, func() {
			toolGroup(func() {
				iconButton("copy", "Copy key", 30, 15).Tooltip("Copy key").OnClick(func() {
					if key := a.currentIssueKey(); key != "" {
						a.writeClipboard(key)
						ui.Current().Toast("Copied " + key)
					}
				})
			})
			ui.Show(func() bool { a.watch(); return !a.sample && a.baseURL != "" }, a.openInJira, func() {
				ui.Box()
			})
		})
	})
}

func toolGroup(body func()) {
	ui.Row().Style(s.Height(toolH), s.Padding(0, 3), s.Gap(2), s.Align(s.Center), s.Radius(toolRadius), s.NoShrink(true),
		s.Background(k.card), s.BorderWidth(1), s.BorderColor(k.cardBorder)).Children(body)
}

func (a *App) crumbBar() {
	crumbs := ui.NewMemoFunc(func() []crumb {
		a.watch()
		if t := a.tab(); t != nil {
			return a.crumbsFor(t.Router.Location())
		}
		return nil
	}, sameCrumbs)
	ui.Row().Role(ui.RoleNavigation).Label("Path").
		Style(s.Grow(1), s.MinWidth(0), s.Height(toolH), s.Padding(0, 14), s.Gap(7), s.Align(s.Center), s.Radius(toolRadius),
			s.Background(k.card), s.BorderWidth(1), s.BorderColor(k.cardBorder), s.Overflow(s.ClipX)).
		Children(func() {
			ui.DynamicOn(func() string { return crumbKey(crumbs.Get()) }, func(string) {
				list := crumbs.Peek()
				for i, c := range list {
					if i > 0 {
						ui.Text("/").Style(s.FontSize(13), s.TextColor(k.textFaint), s.NoShrink(true))
					}
					if i == len(list)-1 {
						ui.Text(c.label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(k.text), oneLine, s.NoShrink(true))
						continue
					}
					path := c.path
					ui.Box().Role(ui.RoleLink).Label(c.label).Style(s.MinWidth(0), s.Shrink(1), s.Cursor(s.CursorPointer),
						s.TextColor(k.textMuted), s.Hover(s.TextColor(k.text)), quick).
						OnClick(a.act(func() { a.goTo(path) })).
						Children(func() {
							ui.Text(c.label).Style(s.FontSize(13), s.FontWeight(500), oneLine)
						})
				}
			})
		})
}

// openInJira opens the issue shown on the site, in the browser.
func (a *App) openInJira() {
	ui.ButtonBase().Label("Open in Jira").Tooltip("Open in browser").
		Style(s.Height(toolH), s.Padding(0, 12, 0, 8), s.Gap(8), s.Align(s.Center), s.Radius(toolRadius), s.NoShrink(true),
			s.Background(k.card), s.BorderWidth(1), s.BorderColor(k.cardBorder), hoverable).
		OnClick(func() {
			if key := a.currentIssueKey(); key != "" {
				a.openURL(strings.TrimRight(a.baseURL, "/") + "/browse/" + key)
			}
		}).
		Children(func() {
			ui.Box().Style(s.Width(20), s.Height(20), s.Radius(5), s.Align(s.Center), s.Justify(s.Center), s.Background(k.accent)).Children(func() {
				ui.Icon(icon("external-link")).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.AccentText))
			})
			ui.Text("Open in Jira").Style(s.FontSize(13), s.FontWeight(550), s.TextColor(k.text))
		})
}
