package main

import (
	"strings"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kite/internal/catalog"
)

type paletteItem struct {
	title, detail, keys, glyph string
	run                        func()
}

func (a *App) paletteItems() []paletteItem {
	q := strings.TrimSpace(a.paletteQuery.Peek())
	var catVer uint64
	if a.cat != nil {
		catVer = a.cat.Version()
	}
	if a.paletteCache.valid && a.paletteCache.query == q && a.paletteCache.catVer == catVer {
		return a.paletteCache.items
	}
	var items []paletteItem
	if q != "" && a.cat != nil {
		for _, it := range a.cat.Search(q, 8) {
			it := it
			items = append(items, paletteItem{
				title: it.Key, detail: it.Summary, glyph: "hash",
				run: func() { a.openIssue(it.Key, false) },
			})
		}
		if looksLikeKey(q) {
			key := strings.ToUpper(q)
			items = append([]paletteItem{{
				title: "Open " + key, glyph: "arrow-up",
				run: func() { a.openIssue(key, false) },
			}}, items...)
		}
		items = append(items, paletteItem{
			title: "Search Jira for “" + q + "”", glyph: "search",
			run: func() {
				if t := a.tab(); t != nil {
					t.Router.Push("/search?q=" + urlQuery(q))
					a.save()
				}
			},
		})
	} else if a.cat != nil {
		for _, it := range a.cat.Search("", 5) {
			it := it
			items = append(items, paletteItem{
				title: it.Key, detail: it.Summary, keys: "Recent", glyph: "clock",
				run: func() { a.openIssue(it.Key, false) },
			})
		}
	}
	for _, cmd := range paletteCommands {
		if q != "" && !catalog.Fuzzy(cmd.Title, q) && !containsFold(cmd.Title, q) {
			continue
		}
		cmd := cmd
		items = append(items, paletteItem{
			title: cmd.Title, keys: cmd.Keys, glyph: "command",
			run: func() { cmd.Run(a) },
		})
	}
	a.paletteCache = paletteCacheEntry{query: q, catVer: catVer, valid: true, items: items}
	return items
}

// paletteRow is a row of the palette, as plain values: its run is the
// item's of the same index.
type paletteRow struct {
	i                          int
	title, detail, keys, glyph string
}

func (a *App) palette() {
	items := ui.NewMemoFunc(func() []paletteItem {
		a.watch()
		a.paletteQuery.Get()
		return a.paletteItems()
	}, nil)
	rows := ui.NewMemoFunc(func() []paletteRow {
		list := items.Get()
		out := make([]paletteRow, len(list))
		for i, it := range list {
			out[i] = paletteRow{i: i, title: it.title, detail: it.detail, keys: it.keys, glyph: it.glyph}
		}
		return out
	}, nil)
	sel := ui.NewMemo(func() int {
		return max(min(a.paletteSel.Get(), len(items.Get())-1), 0)
	})
	run := func(i int) {
		list := items.Peek()
		if i < 0 || i >= len(list) {
			return
		}
		a.paletteOpen.Set(false)
		list[i].run()
		a.changed()
	}
	move := func(d int) func() {
		return func() {
			n := len(items.Peek())
			cur := max(min(a.paletteSel.Peek(), n-1), 0)
			a.paletteSel.Set(max(min(cur+d, n-1), 0))
		}
	}
	ui.DialogBase(a.paletteOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(k.backdrop), s.Justify(s.Start), s.Padding(72, 0, 0, 0))
		panel.Material(glass.Glass{Style: glass.Regular, Tint: k.glassTint}).
			Style(s.Width(520), s.MaxHeight(440), s.Radius(14), s.BorderWidth(1), s.BorderColor(k.panelBorder),
				s.Shadow(s.BoxShadow{Y: 18, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, 0.22)}))
		ui.Row().Style(s.Padding(12, 16), s.Gap(10), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(k.panelBorder)).Children(func() {
			ui.Icon(icon("search")).Style(s.Width(16), s.Height(16), s.TextColor(k.textFaint))
			in := ui.TextInputBase(a.paletteQuery).Placeholder("Issues, sprints, commands")
			in.AutoFocus().Style(s.Grow(1), s.FontSize(15))
			in.OnShortcut(0, ui.KeyDown, move(1))
			in.OnShortcut(0, ui.KeyUp, move(-1))
			in.OnSubmit(func() { run(max(min(a.paletteSel.Peek(), len(items.Peek())-1), 0)) })
		})
		ui.Watch(a.paletteQuery.Get, func(_, _ string) { a.paletteSel.Set(0) })
		ui.ScrollView().Style(s.MaxHeight(380), s.Padding(6)).Children(func() {
			ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
				ui.Text("No matches").Style(s.FontSize(13), s.TextColor(k.textFaint), s.Padding(12))
			})
			ui.For(rows, func(r paletteRow) string { return r.glyph + "\x00" + r.title + "\x00" + r.detail }, func(r paletteRow) {
				on := func() bool { return sel.Get() == r.i }
				var row ui.Element
				ui.Row().Ref(&row).Style(s.Height(36), s.Padding(0, 10), s.Gap(10), s.Radius(8), s.Align(s.Center), s.Cursor(s.CursorPointer),
					s.Dynamic(func() s.Attr {
						if on() {
							return s.Background(k.panelSel)
						}
						return s.Hover(s.Background(k.hover))
					})).
					OnClick(func() { run(r.i) }).
					Children(func() {
						ui.Icon(icon(r.glyph)).Style(s.Width(15), s.Height(15), s.TextColor(k.textMuted))
						ui.Text(r.title).Style(s.FontSize(13.5), s.FontWeight(550), s.TextColor(k.text), oneLine, s.NoShrink(true))
						if r.detail != "" {
							ui.Text(r.detail).Style(s.FontSize(13), s.TextColor(k.textFaint), oneLine, s.Grow(1), s.MinWidth(0))
						} else {
							ui.Spacer()
						}
						if r.keys != "" {
							ui.Text(r.keys).Style(s.FontSize(11), s.TextColor(k.textFaint), s.Padding(2, 6), s.Radius(5), s.Background(k.hover), s.NoShrink(true))
						}
					})
				ui.Watch(on, func(v, _ bool) {
					if v {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{})
					}
				})
			})
		})
	})
}
