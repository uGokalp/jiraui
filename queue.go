package main

import (
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kite/internal/catalog"
)

const queueW = 320

// queueRow is one issue of the queue, from the index on this machine.
type queueRow struct {
	key string
	it  catalog.Item
}

// queueFor is the list an issue at path was opened from, the issues of
// it this machine knows, so the queue shows beside the issue.
func (a *App) queueFor(base string) []queueRow {
	keys := a.lists[base]
	rows := make([]queueRow, 0, len(keys))
	for _, key := range keys {
		it, _ := a.cat.Get(key)
		if it.Summary == "" {
			it.Summary = key
		}
		rows = append(rows, queueRow{key: key, it: it})
	}
	return rows
}

func sameQueue(x, y []queueRow) bool {
	return slices.Equal(x, y)
}

// queue is the list an issue was opened from, kept beside it: the issue
// it shows is raised, and a click shows another in its place, as J and K
// do.
func (a *App) queue(base, key string) {
	if base == "/issue" || base == "" {
		return
	}
	rows := ui.NewMemoFunc(func() []queueRow { a.watch(); return a.queueFor(base) }, sameQueue)
	ui.Show(func() bool { return len(rows.Get()) > 1 }, func() {
		ui.Column().Role(ui.RoleNavigation).Label("Queue").
			Style(s.Width(queueW), s.NoShrink(true), s.MinHeight(0), s.Background(k.well), s.BorderWidth(0, 1, 0, 0), s.BorderColor(k.line)).
			Children(func() {
				ui.Row().Style(s.Height(48), s.Padding(0, 10, 0, 16), s.Gap(6), s.Align(s.Center), s.NoShrink(true),
					s.BorderWidth(0, 0, 1, 0), s.BorderColor(k.line)).Children(func() {
					ui.Text(func() string { a.watch(); return a.titleFor(base) }).
						Style(s.FontSize(15), s.FontWeight(600), s.TextColor(k.text), oneLine, s.Shrink(1), s.MinWidth(0))
					ui.Icon(icon("chevron-down")).Style(s.Width(13), s.Height(13), s.TextColor(k.textMuted), s.NoShrink(true))
					ui.Spacer()
					ui.Text(func() string { return strconv.Itoa(len(rows.Get())) }).Style(s.FontSize(12), s.TextColor(k.textFaint), s.FontFeatures("tnum"))
				})
				list := ui.List(rows.Get, func(r queueRow) string { return r.key }, func(r queueRow, _ ui.ListRow) {
					a.queueItem(base, r, r.key == key)
				})
				list.Style(s.Grow(1), s.MinHeight(0), s.Padding(6, 0))
				if i := slices.IndexFunc(rows.Peek(), func(r queueRow) bool { return r.key == key }); i > 0 {
					list.ScrollTo(i, 0)
				}
			})
	})
}

func (a *App) queueItem(base string, r queueRow, on bool) {
	it := r.it
	row := ui.Column().Style(s.Margin(1, 6), s.Padding(9, 10), s.Gap(4), s.Radius(9), s.Cursor(s.CursorPointer), quick)
	if on {
		row.Style(s.Background(k.card), s.BorderWidth(1), s.BorderColor(k.cardBorder), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: k.shadow}))
	} else {
		row.Style(s.BorderWidth(1), s.BorderColor(s.Transparent), s.Hover(s.Background(k.hover)))
	}
	a.issueMenu(row, r.key, it.Summary)
	row.OnClick(a.act(func() {
		if newTabClick() {
			a.openIssue(r.key, true)
			return
		}
		t := a.tab()
		if t == nil || on {
			return
		}
		t.issue = r.key
		a.noteRecent(r.key)
		t.Router.Replace(base + "/" + r.key)
		a.save()
	}))
	row.Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(typeIcon(it.Type)).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(typeColor(it.Type)))
			ui.Text(r.key).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(k.textFaint), s.FontFeatures("tnum"), s.NoShrink(true))
			ui.Spacer()
			if it.Status != "" {
				fg, bg := statusColors(it.Category, strings.ToLower(it.Status))
				ui.Text(it.Status).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(fg), s.Padding(1, 7), s.Radius(9), s.Background(bg), s.NoShrink(true))
			}
		})
		ui.Text(it.Summary).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(k.text), oneLine, s.Padding(0, 0, 0, 21))
		if !it.Updated.IsZero() {
			ui.Text("Updated "+relTime(it.Updated, time.Now())).Style(s.FontSize(12), s.TextColor(k.textFaint), oneLine, s.Padding(0, 0, 0, 21))
		}
	})
}
