package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"kite/internal/jira"
	"kite/internal/shelf"
)

func (a *App) listPage(c *ui.Context, k *colors, r *ui.Route, blurb, jql, path string) {
	mine := path == "/work" || strings.Contains(jql, "assignee = currentUser()")
	page := pageNum(r.Query("page"))
	force := a.refreshPage
	a.refreshPage = false
	cp, e := a.loadSearchCached(jql, page, true, force)
	a.freshBar(c, k, e)
	issues := cp.page.Issues
	groups := cp.groups
	local := false
	if len(e.Body) == 0 {
		issues, groups = a.issuesFromIndexCached(jql)
		local = len(issues) > 0
	}
	if blurb != "" && len(issues) > 0 {
		ui.Text(c, blurb).FontSize(11).FontWeight(600).TextColor(k.textFaint).Padding(12, 16, 4, 16)
	}
	if len(issues) == 0 && e.Refreshing {
		skeletons(c, k, 7)
		return
	}
	if len(issues) == 0 && e.Err != nil {
		a.errorState(c, k, e.Err)
		return
	}
	if local && e.Err != nil && !e.Refreshing {
		ui.Text(c, "Showing saved issues. "+explain(e.Err)).FontSize(12).TextColor(k.warn).Padding(4, 16, 0, 16)
	}
	a.groupedListGroups(c, k, groups, !mine)
	if len(e.Body) > 0 {
		a.pager(c, k, path, page, cp.page.Total, len(cp.page.Issues))
	}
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
				ui.Text(c, "Search Jira").FontSize(22).FontWeight(600).TextColor(k.text)
				ui.Text(c, "Type in the field above, or press "+cmdPalette.Keys+" to jump to an issue you have already opened.").FontSize(13).TextColor(k.textMuted).MaxWidth(460)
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
	a.listPage(c, k, r, blurb, jql, loc)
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
	ui.Text(c, "Issues you opened on this computer, newest first.").FontSize(11).FontWeight(600).TextColor(k.textFaint).Padding(12, 16, 4, 16)
	if len(issues) == 0 {
		ui.Text(c, "Nothing recent yet. Open an issue and it stays here.").FontSize(13).TextColor(k.textMuted).Padding(18, 20)
		return
	}
	a.groupedList(c, k, issues)
}

func (a *App) groupedList(c *ui.Context, k *colors, issues []jira.Issue) {
	a.groupedListGroups(c, k, statusGroups(issues), true)
}

func (a *App) groupedListGroups(c *ui.Context, k *colors, groups []issueGroup, assignee bool) {
	if len(groups) == 0 {
		ui.Text(c, "No issues.").FontSize(13).TextColor(k.textMuted).Padding(18, 16)
		return
	}
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		for _, g := range groups {
			if len(groups) > 1 {
				ui.Row(c.Key(g.headerKey)).Height(32).Padding(8, 16, 0, 16).Gap(8).AlignItems(ui.Center).Children(func() {
					statusMark(c, k, g.category, ui.Color{})
					ui.Text(c, g.name).FontSize(12).FontWeight(600).TextColor(k.textMuted)
					ui.Text(c, strconv.Itoa(len(g.issues))).FontSize(12).TextColor(k.textFaint)
				})
			}
			for i := range g.issues {
				a.issueRow(c, k, g.issues[i], assignee)
			}
		}
	})
}

func (a *App) issueRow(c *ui.Context, k *colors, iss jira.Issue, assignee bool) {
	on := false
	if t := a.tab(); t != nil && t.issue == iss.Key {
		on = true
	}
	row := ui.Row(c.Key(iss.Key)).Height(36).Margin(1, 8).Padding(0, 8).Gap(8).Radius(7).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	ink, faint := k.text, k.textFaint
	markInk := ui.Color{}
	if on {
		row.Background(k.accent)
		ink = c.Theme().AccentText
		faint = ink.Alpha(0.82)
		markInk = ink
	} else if row.Hovered() {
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
	row.Children(func() {
		statusMark(c, k, iss.StatusCategory, markInk)
		ui.Text(c, iss.Key).FontSize(12).FontWeight(500).TextColor(faint).Shrink(0).MinWidth(72).FontFeatures("tnum")
		ui.Text(c, iss.Summary).FontSize(13).TextColor(ink).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if iss.Priority != "" {
			ui.Icon(c, priorityIcon(iss.Priority)).Size(13, 13).TextColor(priorityColor(k, iss.Priority)).Shrink(0)
		}
		if assignee {
			ui.Avatar(c, assigneeLabel(iss), a.avatar(iss.AssigneeAvatar)).Shrink(0)
		}
	})
}

// statusMark is the small circle a list uses for a status: an outline
// while it is waiting, a ring with a core while it is underway, filled
// when it is done.
func statusMark(c *ui.Context, k *colors, category string, ink ui.Color) {
	fg, _ := statusColors(k, category, "")
	if ink.A != 0 {
		fg = ink
	}
	mark := ui.Box(c).Size(14, 14).Shrink(0)
	mark.Draw(func(p *ui.Painter, r ui.Rect) {
		inset := float32(1.25)
		box := ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}
		rad := box.W / 2
		switch category {
		case "done":
			p.Fill(box, fg, rad)
		case "indeterminate":
			p.Stroke(box, fg, rad, 1.4)
			core := box.W * 0.42
			p.Fill(ui.Rect{X: box.X + (box.W-core)/2, Y: box.Y + (box.H-core)/2, W: core, H: core}, fg, core/2)
		default:
			p.Stroke(box, fg, rad, 1.4)
		}
	})
}

func typeIcon(kind string) *ui.SVG {
	switch kind {
	case "Bug":
		return icon("bug")
	case "Story":
		return icon("bookmark")
	case "Epic":
		return icon("zap")
	case "Sub-task", "Subtask":
		return icon("layers")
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
	if !e.Refreshing && e.Err == nil {
		return
	}
	label := "Updating"
	col := k.accent
	if !e.Refreshing {
		label = "Showing saved copy"
		col = k.warn
		if len(e.Body) == 0 {
			return
		}
	}
	ui.Row(c).Height(22).Padding(4, 16, 0, 16).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(col)
		ui.Text(c, label).FontSize(12).TextColor(k.textFaint)
		if e.Err != nil && e.Refreshing == false {
			ui.Text(c, explain(e.Err)).FontSize(12).TextColor(k.textMuted).Shrink(1).SingleLine().Ellipsis("…")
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

func (a *App) pager(c *ui.Context, k *colors, path string, page, total, issueCount int) {
	if total <= 0 && issueCount == 0 {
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
	ui.Row(c).Height(footerH).Padding(0, 16).Gap(8).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(k.line).Children(func() {
		ui.Text(c, fmt.Sprintf("%d–%d of %d", from, to, total)).FontSize(12).TextColor(k.textMuted).Grow(1)
		if pages <= 1 {
			return
		}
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
