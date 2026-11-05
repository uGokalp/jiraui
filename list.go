package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"kite/internal/jira"
	"kite/internal/shelf"
)

func (a *App) listPage(c *ui.Context, k *colors, r *ui.Route, title, blurb, jql, path string) {
	page := pageNum(r.Query("page"))
	force := a.refreshPage
	a.refreshPage = false
	p, e := a.loadSearch(jql, page, true, force)
	a.freshBar(c, k, e)
	ui.Column(c).Padding(14, 18, 0, 18).Gap(2).Children(func() {
		ui.Text(c, title).FontSize(20).FontWeight(680).TextColor(k.text)
		ui.Text(c, blurb).FontSize(13).TextColor(k.textMuted)
	})
	if len(e.Body) == 0 && e.Refreshing {
		skeletons(c, k, 7)
		return
	}
	if len(e.Body) == 0 && e.Err != nil {
		a.errorState(c, k, e.Err)
		return
	}
	a.issueList(c, k, path+":"+strconv.Itoa(page), p.Issues)
	a.pager(c, k, path, page, p.Total, e)
}

func (a *App) searchPage(c *ui.Context, k *colors, r *ui.Route) {
	jql := r.Query("jql")
	title := "Search"
	blurb := "Issues matching this filter."
	if jql == "" {
		q := r.Query("q")
		if q == "" {
			r.Title("Search")
			ui.Column(c).Padding(28, 24).Gap(8).Children(func() {
				ui.Text(c, "Search Jira").FontSize(20).FontWeight(680).TextColor(k.text)
				ui.Text(c, "Type in the field above, or press ⌘K to jump to an issue you have already opened.").FontSize(13).TextColor(k.textMuted).MaxWidth(460)
			})
			return
		}
		jql = textJQL(q)
		title = q
		blurb = "Matching summary, description and key."
	}
	r.Title(title)
	loc := "/search?q=" + urlQuery(r.Query("q"))
	if r.Query("jql") != "" {
		loc = "/search?jql=" + urlQuery(r.Query("jql"))
	}
	a.listPage(c, k, r, title, blurb, jql, loc)
}

func (a *App) recentPage(c *ui.Context, k *colors) {
	force := a.refreshPage
	a.refreshPage = false
	var issues []jira.Issue
	var entry shelf.Entry
	for _, key := range a.recent {
		iss, e := a.issue(key, force)
		if entry.Key == "" {
			entry = e
		}
		if iss.Key == "" {
			iss.Key = key
			iss.Summary = "Opening " + key
		}
		issues = append(issues, iss)
	}
	a.freshBar(c, k, entry)
	ui.Column(c).Padding(14, 18, 0, 18).Gap(2).Children(func() {
		ui.Text(c, "Recent").FontSize(20).FontWeight(680).TextColor(k.text)
		ui.Text(c, "Issues you opened on this Mac, newest first.").FontSize(13).TextColor(k.textMuted)
	})
	if len(issues) == 0 {
		ui.Text(c, "Nothing recent yet. Open an issue and it stays here.").FontSize(13).TextColor(k.textMuted).Padding(18, 20)
		return
	}
	a.issueList(c, k, "recent", issues)
}

func (a *App) issueList(c *ui.Context, k *colors, id string, issues []jira.Issue) {
	if len(issues) == 0 {
		ui.Text(c, "No issues.").FontSize(13).TextColor(k.textMuted).Padding(18, 20)
		return
	}
	st := a.listState(id)
	ui.List(c, st, len(issues), func(i int) {
		a.issueRow(c, k, issues[i])
	}).Grow(1).MinHeight(0)
}

func (a *App) listState(id string) *ui.ListState {
	st := a.lists[id]
	if st == nil {
		st = &ui.ListState{}
		a.lists[id] = st
	}
	return st
}

func (a *App) issueRow(c *ui.Context, k *colors, iss jira.Issue) {
	row := ui.Row(c.Key(iss.Key)).Height(48).Padding(0, 16, 0, 16).Gap(10).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(k.hover)
	}
	row.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item("Open").Chosen() {
			a.openIssue(iss.Key, false)
		}
		if m.Item("Open in New Tab").Chosen() {
			a.openIssue(iss.Key, true)
		}
		if m.Item("Copy Key").Chosen() {
			a.services.WriteClipboard(iss.Key)
		}
	})
	mods := row.ClickModifiers()
	if row.Clicked() {
		newTab := mods&ui.Cmd != 0 || mods&ui.Ctrl != 0
		a.openIssue(iss.Key, newTab)
	}
	fg, bg := statusColors(k, iss.StatusCategory, iss.Status)
	row.Children(func() {
		badge := ui.Box(c).Size(18, 18).Radius(4).Background(typeColor(k, iss.Type)).Center().Shrink(0)
		badge.Children(func() {
			ui.Icon(c, typeIcon(iss.Type)).Size(12, 12).TextColor(ui.Hex("#ffffff"))
		})
		ui.Text(c, iss.Key).FontSize(12).FontWeight(650).TextColor(k.textMuted).Shrink(0)
		ui.Text(c, iss.Summary).FontSize(13.5).TextColor(k.text).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if iss.Priority != "" {
			ui.Icon(c, priorityIcon(iss.Priority)).Size(14, 14).TextColor(priorityColor(k, iss.Priority)).Shrink(0)
		}
		lozenge(c, iss.Status, fg, bg)
		ui.Avatar(c, assigneeLabel(iss), nil).Shrink(0)
	})
}

func typeIcon(kind string) *ui.SVG {
	switch kind {
	case "Bug":
		return icon("bug")
	case "Story":
		return icon("bookmark")
	default:
		return icon("check")
	}
}

func priorityIcon(p string) *ui.SVG {
	switch p {
	case "Highest", "High":
		return icon("arrow-up")
	case "Low", "Lowest":
		return icon("arrow-down")
	default:
		return icon("minus")
	}
}

func lozenge(c *ui.Context, text string, fg, bg ui.Color) {
	if text == "" {
		return
	}
	ui.Text(c, text).FontSize(11).FontWeight(650).TextColor(fg).Padding(3, 8).Radius(10).Background(bg).Shrink(0)
}

func (a *App) freshBar(c *ui.Context, k *colors, e shelf.Entry) {
	bar := ui.Box(c).Height(2)
	if e.Refreshing {
		x := bar.Loop("slide", 1100*time.Millisecond, ui.EaseInOut)
		bar.Draw(func(p *ui.Painter, r ui.Rect) {
			w := r.W * 0.28
			p.Fill(ui.Rect{X: r.X + (r.W+w)*x - w, Y: r.Y, W: w, H: r.H}, k.accent, 1)
		})
	}
	label := freshLabel(e, time.Now())
	if label == "" && e.Err == nil {
		return
	}
	ui.Row(c).Padding(6, 18, 0, 18).Gap(8).AlignItems(ui.Center).Children(func() {
		if e.Refreshing {
			ui.Spinner(c)
		}
		if label != "" {
			ui.Text(c, label).FontSize(12).TextColor(k.textFaint)
		}
		if e.Err != nil && len(e.Body) > 0 {
			ui.Text(c, explain(e.Err)).FontSize(12).TextColor(k.bad).Shrink(1).SingleLine().Ellipsis("…")
		}
	})
}

func skeletons(c *ui.Context, k *colors, n int) {
	ui.Column(c).Padding(8, 18).Gap(14).Children(func() {
		for i := 0; i < n; i++ {
			bar := ui.Box(c.Key(i)).Height(14).Radius(7).MaxWidth(420)
			pulse := float32(0.25 + 0.2*bar.Loop("pulse", 900*time.Millisecond, ui.EaseInOut))
			bar.Background(k.textFaint.Alpha(pulse))
		}
	})
}

func (a *App) errorState(c *ui.Context, k *colors, err error) {
	ui.Column(c).Padding(28, 24).Gap(10).Children(func() {
		ui.Text(c, "Couldn't reach Jira").FontSize(18).FontWeight(650).TextColor(k.text)
		ui.Text(c, explain(err)).FontSize(13).TextColor(k.textMuted).MaxWidth(480)
		if ui.Button(c, "Try again").Clicked() {
			a.refreshPage = true
		}
	})
}

func (a *App) pager(c *ui.Context, k *colors, path string, page, total int, e shelf.Entry) {
	if total <= 0 && len(decodePage(e).Issues) == 0 {
		return
	}
	pages := 1
	if total > 0 {
		pages = (total + pageSize - 1) / pageSize
	}
	from := (page-1)*pageSize + 1
	to := page * pageSize
	if to > total {
		to = total
	}
	if total == 0 {
		from, to = 0, 0
	}
	ui.Row(c).Height(48).Padding(0, 16).Gap(8).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(k.line).Children(func() {
		ui.Text(c, fmt.Sprintf("%d–%d of %d", from, to, total)).FontSize(12).TextColor(k.textMuted).Grow(1)
		if ui.Button(c, "Previous page").Disabled(page <= 1).Clicked() {
			a.pushPage(path, page-1)
		}
		if ui.Button(c, "Next page").Disabled(page >= pages).Clicked() {
			a.pushPage(path, page+1)
		}
	})
}

func (a *App) pushPage(path string, page int) {
	t := a.tab()
	if t == nil {
		return
	}
	t.Router.Push(withPage(path, page))
	a.save()
}
