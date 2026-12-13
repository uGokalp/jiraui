package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kite/internal/catalog"
)

type paletteItem struct {
	title, detail, keys, glyph string
	// key and kind are an issue's, shown as its tab shows it: the type's
	// icon and the key before the summary. section groups the rows.
	key, kind, section string
	run                func()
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
				title: it.Summary, key: it.Key, kind: it.Type, detail: it.Status, section: "Issues",
				run: func() { a.openIssue(it.Key, false) },
			})
		}
		if looksLikeKey(q) {
			key := strings.ToUpper(q)
			items = append([]paletteItem{{
				title: "Open " + key, glyph: "external-link", section: "Go to",
				run: func() { a.openIssue(key, false) },
			}}, items...)
		}
		items = append(items, paletteItem{
			title: "Search Jira for “" + q + "”", glyph: "search", section: "Search",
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
				title: it.Summary, key: it.Key, kind: it.Type, detail: it.Status, section: "Recent issues",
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
			title: cmd.Title, keys: cmd.Keys, glyph: "command", section: "Commands",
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
	key, kind, section         string
	// head is set on the first row of a section, which shows its name.
	head bool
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
			out[i] = paletteRow{i: i, title: it.title, detail: it.detail, keys: it.keys, glyph: it.glyph,
				key: it.key, kind: it.kind, section: it.section, head: i == 0 || list[i-1].section != it.section}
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
		backdrop.Style(s.Background(k.backdrop), s.Justify(s.Start), s.Padding(88, 0, 0, 0))
		panel.Style(s.Width(600), s.MaxHeight(480), s.Radius(14), s.Background(k.group), s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{Y: 24, Blur: 60, Spread: -16, Color: s.RGBA(0, 0, 0, 0.35)}))
		ui.Row().Style(s.Height(52), s.Padding(0, 18), s.Gap(12), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Icon(icon("search")).Style(s.Width(17), s.Height(17), s.TextColor(k.textMuted))
			in := ui.TextInputBase(a.paletteQuery).Placeholder("Search issues, or type a command")
			in.AutoFocus().FocusRing(false).Style(s.Grow(1), s.FontSize(16), s.TextColor(k.text))
			in.OnShortcut(0, ui.KeyDown, move(1))
			in.OnShortcut(0, ui.KeyUp, move(-1))
			in.OnSubmit(func() { run(max(min(a.paletteSel.Peek(), len(items.Peek())-1), 0)) })
			ui.Text("esc").Style(s.FontSize(11), s.FontWeight(550), s.TextColor(k.textFaint), s.Padding(2, 6), s.Radius(5), s.Background(k.track))
		})
		ui.Box().Style(s.Height(1), s.Background(k.line), s.NoShrink(true))
		ui.Watch(a.paletteQuery.Get, func(_, _ string) { a.paletteSel.Set(0) })
		ui.ScrollView().Style(s.MaxHeight(380), s.Padding(6, 8, 8, 8)).Children(func() {
			ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
				ui.Text("Nothing matches").Style(s.FontSize(13), s.TextColor(k.textFaint), s.Padding(14, 12))
			})
			ui.For(rows, func(r paletteRow) string {
				return r.section + "\x00" + r.glyph + "\x00" + r.key + "\x00" + r.title + "\x00" + r.detail + "\x00" + boolKey(r.head)
			}, func(r paletteRow) {
				on := func() bool { return sel.Get() == r.i }
				if r.head {
					ui.Text(r.section).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(k.textFaint), s.Padding(10, 10, 4, 10))
				}
				var row ui.Element
				ui.Row().Ref(&row).Style(s.Height(38), s.Margin(0, 0, 3, 0), s.Padding(0, 10), s.Gap(10), s.Radius(8), s.Align(s.Center), s.Cursor(s.CursorPointer),
					s.Dynamic(func() s.Attr {
						if on() {
							return s.Background(k.panelSel)
						}
						return s.Hover(s.Background(k.hover))
					})).
					OnClick(func() { run(r.i) }).
					Children(func() {
						if r.key != "" {
							ui.Icon(typeIcon(r.kind)).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(typeColor(r.kind)))
							ui.Text(r.key).Style(s.FontSize(12.5), s.FontWeight(550), s.TextColor(k.textFaint), s.FontFeatures("tnum"), s.NoShrink(true))
						} else {
							ui.Icon(icon(r.glyph)).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(k.textMuted))
						}
						ui.Text(r.title).Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(k.text), oneLine, s.Shrink(1), s.MinWidth(0))
						ui.Spacer()
						if r.detail != "" {
							ui.Text(r.detail).Style(s.FontSize(12), s.TextColor(k.textFaint), oneLine, s.NoShrink(true))
						}
						if r.keys != "" {
							ui.Text(r.keys).Style(s.FontSize(11), s.FontWeight(550), s.TextColor(k.textMuted), s.Padding(2, 6), s.Radius(5), s.Background(k.track), s.NoShrink(true))
						}
					})
				ui.Watch(on, func(v, _ bool) {
					if v {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{})
					}
				})
			})
		})
		ui.Row().Style(s.Height(34), s.Padding(0, 16), s.Gap(16), s.Align(s.Center), s.NoShrink(true), s.BorderWidth(1, 0, 0, 0), s.BorderColor(k.line)).Children(func() {
			hint := func(keys, what string) {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(keys).Style(s.FontSize(11), s.FontWeight(550), s.TextColor(k.textMuted), s.Padding(1, 5), s.Radius(4), s.Background(k.track))
					ui.Text(what).Style(s.FontSize(11.5), s.TextColor(k.textFaint))
				})
			}
			hint("↑↓", "Move")
			hint("↩", "Open")
			hint("⌘↩", "Open in a new tab")
		})
	})
}

func boolKey(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
