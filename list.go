package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kite/internal/jira"
	"kite/internal/shelf"
)

// status is what a page tells of its data: whether it is on its way,
// whether the site failed, and whether a copy shows meanwhile.
type status struct {
	refreshing bool
	err        string
	saved      bool
}

func statusOf(e shelf.Entry) status {
	st := status{refreshing: e.Refreshing, saved: len(e.Body) > 0}
	if e.Err != nil {
		st.err = explain(e.Err)
	}
	return st
}

// shape is what a page shows besides its rows: rows, nothing yet, or an
// error, with a note above the rows and the pager's numbers. A page is
// made again only when its shape changes; its rows update in place.
type shape struct {
	kind              string
	err, note         string
	page, total, size int
}

// listRow is an issue row, or the header of a group of them, as plain
// values, so a row is made again only when what it shows changes.
type listRow struct {
	key, header, category    string
	count                    int
	summary, priority        string
	assignee, assigneeAvatar string
	kind, status             string
}

func issueRows(groups []issueGroup) []listRow {
	var rows []listRow
	for _, g := range groups {
		if len(groups) > 1 {
			rows = append(rows, listRow{key: g.headerKey, header: g.name, category: g.category, count: len(g.issues)})
		}
		for _, iss := range g.issues {
			rows = append(rows, listRow{key: iss.Key, category: iss.StatusCategory, summary: iss.Summary, priority: iss.Priority,
				assignee: assigneeLabel(iss), assigneeAvatar: iss.AssigneeAvatar, kind: iss.Type, status: iss.Status})
		}
	}
	return rows
}

type listData struct {
	st    status
	shape shape
	rows  []listRow
}

var (
	blurbStyle = s.Of(s.FontSize(13), s.TextColor(k.textMuted), s.Padding(0, 28, 8, 28))
	emptyStyle = s.Of(s.FontSize(13), s.TextColor(k.textMuted), s.Padding(18, 16))
)

func (a *App) listPage(r *ui.Route, blurb string, jql func() string, path string) {
	data := ui.NewMemoFunc(func() listData {
		a.watch()
		q := jql()
		page := pageNum(r.Query("page"))
		cp, e := a.loadSearchCached(q, page, true, a.forced(r.Path()))
		groups := cp.groups
		issues := cp.page.Issues
		local := false
		if len(e.Body) == 0 {
			issues, groups = a.issuesFromIndexCached(q)
			local = len(issues) > 0
		}
		d := listData{st: statusOf(e), rows: issueRows(groups)}
		switch {
		case len(issues) == 0 && e.Refreshing:
			d.shape.kind = "loading"
		case len(issues) == 0 && e.Err != nil:
			d.shape = shape{kind: "error", err: explain(e.Err)}
		default:
			d.shape.kind = "rows"
			if local && e.Err != nil && !e.Refreshing {
				d.shape.note = "Showing saved issues. " + explain(e.Err)
			}
			if len(e.Body) > 0 {
				d.shape.page, d.shape.total, d.shape.size = page, cp.page.Total, len(cp.page.Issues)
			}
		}
		return d
	}, nil)
	mine := func() bool { return path == "/work" || strings.Contains(jql(), "assignee = currentUser()") }
	a.freshBar(func() status { return data.Get().st })
	ui.DynamicOn(func() shape { return data.Get().shape }, func(sh shape) {
		switch sh.kind {
		case "loading":
			skeletons(7)
			return
		case "error":
			a.errorState(sh.err)
			return
		}
		pageHead(func() string { a.watch(); return a.titleFor(path) }, blurb)
		if sh.note != "" {
			ui.Text(sh.note).Style(s.FontSize(12), s.TextColor(k.warn), s.Padding(4, 16, 0, 16))
		}
		a.issueList(r.Path(), func() []listRow { return data.Get().rows }, !ui.Untrack(mine))
		if sh.total > 0 || sh.size > 0 {
			a.pager(path, sh.page, sh.total, sh.size)
		}
	})
}

func (a *App) searchPage(r *ui.Route) {
	r.Title(func() string {
		if q := r.Query("q"); q != "" && r.Query("jql") == "" {
			return q
		}
		return "Search"
	})
	ui.DynamicOn(func() [2]string { return [2]string{r.Query("q"), r.Query("jql")} }, func(q [2]string) {
		text, jql := q[0], q[1]
		blurb := "Issues matching this filter."
		loc := "/search?jql=" + urlQuery(jql)
		if jql == "" {
			if text == "" {
				ui.Column().Style(s.Padding(28, 24), s.Gap(8)).Children(func() {
					ui.Text("Search Jira").Style(s.FontSize(22), s.FontWeight(600), s.TextColor(k.text))
					ui.Text("Type in the field above, or press "+cmdPalette.Keys+" to jump to an issue you have already opened.").
						Style(s.FontSize(13), s.TextColor(k.textMuted), s.MaxWidth(460))
				})
				return
			}
			jql = textJQL(text)
			blurb = "Matching summary, description and key."
			loc = "/search?q=" + urlQuery(text)
		}
		a.listPage(r, blurb, func() string { return jql }, loc)
	})
}

func (a *App) recentPage(r *ui.Route) {
	data := ui.NewMemoFunc(func() listData {
		a.watch()
		force := a.forced(r.Path())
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
		return listData{st: statusOf(entry), rows: issueRows(statusGroups(issues))}
	}, nil)
	a.freshBar(func() status { return data.Get().st })
	pageHead("Recent", "Issues you opened on this computer, newest first.")
	ui.Show(func() bool { return len(data.Get().rows) > 0 }, func() {
		a.issueList(r.Path(), func() []listRow { return data.Get().rows }, true)
	}, func() {
		ui.Text("Nothing recent yet. Open an issue and it stays here.").Style(s.FontSize(13), s.TextColor(k.textMuted), s.Padding(18, 20))
	})
}

// pageHead names a list page, large, with what it lists under it.
func pageHead[V ui.StringValue](title V, blurb string) {
	ui.Column().Style(s.Padding(22, 28, 6, 28), s.Gap(4), s.NoShrink(true)).Children(func() {
		ui.Text(title).Style(s.FontSize(22), s.FontWeight(650), s.TextColor(k.text), oneLine)
		if blurb != "" {
			ui.Text(blurb).Style(s.FontSize(13), s.TextColor(k.textMuted))
		}
	})
}

func (a *App) issueList(path string, rows func() []listRow, assignee bool) {
	selected := ui.NewMemo(func() string {
		a.watch()
		if t := a.tab(); t != nil {
			return t.issue
		}
		return ""
	})
	ui.Effect(func() {
		rs := rows()
		keys := make([]string, 0, len(rs))
		for _, r := range rs {
			if r.header == "" {
				keys = append(keys, r.key)
			}
		}
		a.lists[path] = keys
	})
	ui.Show(func() bool { return len(rows()) > 0 }, func() {
		list := ui.List(rows, func(r listRow) string { return r.key }, func(r listRow, _ ui.ListRow) {
			if r.header != "" {
				ui.Row().Style(s.Height(40), s.Padding(14, 28, 4, 28), s.Gap(8), s.Align(s.Center)).Children(func() {
					statusMark(r.category, nil)
					ui.Text(r.header).Style(s.FontSize(12.5), s.FontWeight(650), s.TextColor(k.text))
					ui.Text(strconv.Itoa(r.count)).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(k.textMuted), s.Padding(0, 6), s.Radius(8), s.Background(k.track))
					ui.Box().Style(s.Grow(1), s.Height(1), s.Background(k.line), s.Margin(0, 0, 0, 6))
				})
				return
			}
			a.issueRow(r, assignee, func() bool { return selected.Get() == r.key })
		})
		list.Style(s.Grow(1), s.MinHeight(0))
		a.listKeys(list, rows)
	}, func() {
		ui.Text("No issues.").Style(emptyStyle)
	})
}

// listKeys moves the chosen issue of a list with the arrow keys, and J
// and K, and opens it with Enter or O.
func (a *App) listKeys(list *ui.ListElement[listRow, string], rows func() []listRow) {
	move := func(d int) {
		t := a.tab()
		if t == nil {
			return
		}
		rs := rows()
		at := slices.IndexFunc(rs, func(r listRow) bool { return r.header == "" && r.key == t.issue })
		i := at
		for {
			switch {
			case i < 0 && d > 0:
				i = 0
			case i < 0:
				i = len(rs) - 1
			default:
				i += d
			}
			if i < 0 || i >= len(rs) {
				return
			}
			if rs[i].header == "" {
				break
			}
		}
		t.issue = rs[i].key
		list.ScrollTo(i, 0)
		a.changed()
	}
	open := func() {
		t := a.tab()
		if t == nil || t.issue == "" {
			return
		}
		if slices.ContainsFunc(rows(), func(r listRow) bool { return r.header == "" && r.key == t.issue }) {
			a.openIssue(t.issue, false)
			a.changed()
		}
	}
	for _, key := range []ui.Key{ui.KeyDown, ui.KeyJ} {
		ui.Shortcut(0, key, func() { move(1) })
	}
	for _, key := range []ui.Key{ui.KeyUp, ui.KeyK} {
		ui.Shortcut(0, key, func() { move(-1) })
	}
	for _, key := range []ui.Key{ui.KeyEnter, ui.KeyO} {
		ui.Shortcut(0, key, open)
	}
}

// issueRow is one issue of a list: its type and key, its summary, then
// its status, priority and who has it. The chosen row is a shade.
func (a *App) issueRow(r listRow, assignee bool, on func() bool) {
	row := ui.Row().Style(s.Height(42), s.Margin(1, 16), s.Padding(0, 12), s.Gap(12), s.Radius(9), s.Align(s.Center),
		s.Cursor(s.CursorPointer), quick, s.TextColor(k.text), s.Dynamic(func() s.Attr {
			if on() {
				return s.Of(s.Background(k.panelSel), s.Hover(s.Background(k.panelSel)))
			}
			return s.Hover(s.Background(k.hover))
		}))
	a.issueMenu(row, r.key, r.summary)
	row.OnClick(a.act(func() { a.openIssue(r.key, newTabClick()) }))
	row.Children(func() {
		ui.Icon(typeIcon(r.kind)).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(typeColor(r.kind)))
		ui.Text(r.key).Style(s.FontSize(12.5), s.FontWeight(500), s.NoShrink(true), s.MinWidth(70), s.FontFeatures("tnum"), s.TextColor(k.textFaint))
		ui.Text(r.summary).Style(s.FontSize(13.5), s.FontWeight(500), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
		if r.status != "" {
			fg, bg := statusColors(r.category, r.status)
			ui.Text(r.status).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(fg), s.Padding(2, 8), s.Radius(9), s.Background(bg), s.NoShrink(true))
		}
		if r.priority != "" {
			ui.Icon(priorityIcon(r.priority)).Style(s.Width(13), s.Height(13), s.TextColor(priorityColor(r.priority)), s.NoShrink(true))
		}
		if assignee {
			a.avatarOf(r.assignee, r.assigneeAvatar, 22)
		}
	})
}

// issueMenu is the context menu of an element showing an issue.
func (a *App) issueMenu(el ui.Element, key, summary string) {
	el.ContextMenu(func(m *ui.Menu) {
		m.Item("Open").OnClick(a.act(func() { a.openIssue(key, false) }))
		m.Item("Open in New Tab").OnClick(a.act(func() { a.openIssue(key, true) }))
		m.Separator()
		m.Item("Copy Key").OnClick(func() { a.writeClipboard(key) })
		if summary != "" {
			m.Item("Copy Summary").OnClick(func() { a.writeClipboard(summary) })
		}
	})
}

// newTabClick reports whether the click going on asks for a new tab.
func newTabClick() bool {
	return ui.Current().Modifiers()&(ui.Cmd|ui.Ctrl) != 0
}

// avatarOf is a person's picture, or their initials until it downloads.
func (a *App) avatarOf(name, raw string, size float32) {
	ui.DynamicOn(func() *ui.Bitmap { a.watch(); return a.avatar(raw) }, func(bm *ui.Bitmap) {
		av := ui.Avatar(name, bm).Style(s.NoShrink(true))
		if size > 0 {
			av.Style(s.Width(size), s.Height(size), s.Radius(size/2))
		}
	})
}

// statusMark is the small circle a list uses for a status: an outline
// while it is waiting, a ring with a core while it is underway, filled
// when it is done. ink, when set, colors it in place of the status.
func statusMark(category string, ink func() s.Color) {
	mark := ui.Box().Style(s.Width(14), s.Height(14), s.NoShrink(true))
	mark.Draw(func(p *ui.Painter, r ui.Rect) {
		fg, _ := statusColors(category, "")
		if ink != nil {
			if c := ui.Untrack(ink); c.IsSet() {
				fg = c
			}
		}
		inset := float32(1.25)
		box := ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}
		rad := box.W / 2
		switch category {
		case "done":
			p.Fill(box, fg, rad)
		case "indeterminate":
			p.Border(box, fg, 1.4, rad)
			core := box.W * 0.42
			p.Fill(ui.Rect{X: box.X + (box.W-core)/2, Y: box.Y + (box.H-core)/2, W: core, H: core}, fg, core/2)
		default:
			p.Border(box, fg, 1.4, rad)
		}
	})
	if ink != nil {
		ui.Effect(func() {
			ink()
			mark.Repaint()
		})
	}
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

func lozenge(text string, fg, bg s.Color) {
	if text == "" {
		return
	}
	ui.Text(text).Style(s.FontSize(11), s.FontWeight(650), s.TextColor(fg), s.Padding(3, 8), s.Radius(10), s.Background(bg), s.NoShrink(true))
}

// freshBar says a page is updating, or that it shows a saved copy because
// the site failed.
func (a *App) freshBar(st func() status) {
	ui.DynamicOn(st, func(st status) {
		if !st.refreshing && st.err == "" {
			return
		}
		label, col := "Updating", k.accent
		if !st.refreshing {
			if !st.saved {
				return
			}
			label, col = "Showing saved copy", k.warn
		}
		// Over the page, not above it, so the page does not move as it
		// comes and goes.
		ui.Row().Style(s.Position(s.Absolute), s.Top(8), s.Right(12), s.ZIndex(10), s.MaxWidth(420), s.Height(24), s.Padding(0, 10),
			s.Gap(6), s.Align(s.Center), s.Radius(12), s.Background(k.card), s.BorderWidth(1), s.BorderColor(k.line),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: k.shadow})).Children(func() {
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(col))
			ui.Text(label).Style(s.FontSize(12), s.TextColor(k.textFaint))
			if st.err != "" && !st.refreshing {
				ui.Text(st.err).Style(s.FontSize(12), s.TextColor(k.textMuted), s.Shrink(1), s.SingleLine(true), s.Ellipsis("…"))
			}
		})
	})
}

func skeletons(n int) {
	pulse := ui.Loop(900*time.Millisecond, ui.EaseInOut)
	ui.Column().Style(s.Padding(8, 18), s.Gap(14)).Children(func() {
		for range n {
			ui.Box().Style(s.Height(14), s.Radius(7), s.MaxWidth(420), s.Width(s.Fill), s.Dynamic(func() s.Attr {
				return s.Background(k.textFaint.Alpha(0.25 + 0.2*pulse.Get()))
			}))
		}
	})
}

func (a *App) errorState(msg string) {
	ui.Column().Style(s.Padding(28, 24), s.Gap(10)).Children(func() {
		ui.Text("Couldn't reach Jira").Style(s.FontSize(18), s.FontWeight(650), s.TextColor(k.text))
		ui.Text(msg).Style(s.FontSize(13), s.TextColor(k.textMuted), s.MaxWidth(480))
		ui.Button("Try again").OnClick(a.act(a.refresh))
	})
}

func (a *App) pager(path string, page, total, issueCount int) {
	pages := 1
	if total > 0 {
		pages = (total + pageSize - 1) / pageSize
	}
	from, to := (page-1)*pageSize+1, min(page*pageSize, total)
	if total == 0 {
		from, to = 0, 0
	}
	ui.Row().Style(s.Height(footerH), s.NoShrink(true), s.Padding(0, 16), s.Gap(8), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(k.line)).Children(func() {
		ui.Text(fmt.Sprintf("%d–%d of %d", from, to, total)).Style(s.FontSize(12), s.TextColor(k.textMuted), s.Grow(1))
		if pages <= 1 {
			return
		}
		ui.Button("Previous page").Disabled(page <= 1).OnClick(a.act(func() { a.pushPage(path, page-1) }))
		ui.Button("Next page").Disabled(page >= pages).OnClick(a.act(func() { a.pushPage(path, page+1) }))
	})
}

func (a *App) pushPage(path string, page int) {
	if t := a.tab(); t != nil {
		t.Router.Push(withPage(path, page))
		a.save()
	}
}
