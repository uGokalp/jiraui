package main

import (
	"strings"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"kite/internal/catalog"
)

type paletteItem struct {
	title, detail, keys, glyph string
	run                        func()
}

func (a *App) paletteItems() []paletteItem {
	q := strings.TrimSpace(a.paletteQuery)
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

func (a *App) palette(c *ui.Context, k *colors) {
	if !a.paletteOpen {
		return
	}
	items := a.paletteItems()
	if len(items) == 0 {
		a.paletteSel = 0
	} else if a.paletteSel >= len(items) {
		a.paletteSel = len(items) - 1
	}
	if a.paletteSel < 0 {
		a.paletteSel = 0
	}
	reveal := false
	ui.DialogBase(c, &a.paletteOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(k.backdrop).Justify(ui.Start).Padding(72, 0, 0, 0)
		panel.Width(520).MaxHeight(440).Radius(14).
			Material(glass.Glass{Style: glass.Regular, Tint: k.glassTint}).
			Border(1, k.panelBorder).
			Shadow(0, 18, 50, -12, ui.RGBA(0, 0, 0, 0.22))
		ui.Row(c).Padding(12, 16).Gap(10).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(k.panelBorder).Children(func() {
			ui.Icon(c, icon("search")).Size(16, 16).TextColor(k.textFaint)
			in := ui.TextInputBase(c, &a.paletteQuery).Grow(1).FontSize(15).Placeholder("Issues, sprints, commands").AutoFocus()
			if in.Changed() {
				a.paletteSel = 0
				reveal = true
			}
			if in.Shortcut(0, ui.KeyDown) {
				a.paletteSel++
				reveal = true
			}
			if in.Shortcut(0, ui.KeyUp) {
				a.paletteSel--
				reveal = true
			}
			if a.paletteSel >= len(items) {
				a.paletteSel = max(len(items)-1, 0)
			}
			if a.paletteSel < 0 {
				a.paletteSel = 0
			}
			if in.Submitted() && len(items) > 0 {
				a.paletteOpen = false
				items[a.paletteSel].run()
			}
		})
		ui.Scroll(c).MaxHeight(380).Padding(6).Children(func() {
			if len(items) == 0 {
				ui.Text(c, "No matches").FontSize(13).TextColor(k.textFaint).Padding(12)
			}
			for i, it := range items {
				row := ui.Row(c.Key(i)).Height(36).Padding(0, 10).Gap(10).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if i == a.paletteSel {
					row.Background(k.panelSel)
					if reveal {
						row.ScrollIntoView()
					}
				} else if row.Hovered() {
					row.Background(k.hover)
				}
				if row.Clicked() {
					a.paletteOpen = false
					it.run()
				}
				row.Children(func() {
					ui.Icon(c, icon(it.glyph)).Size(15, 15).TextColor(k.textMuted)
					ui.Text(c, it.title).FontSize(13.5).FontWeight(550).TextColor(k.text).SingleLine().Ellipsis("…").Shrink(0)
					if it.detail != "" {
						ui.Text(c, it.detail).FontSize(13).TextColor(k.textFaint).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					} else {
						ui.Spacer(c)
					}
					if it.keys != "" {
						ui.Text(c, it.keys).FontSize(11).TextColor(k.textFaint).Padding(2, 6).Radius(5).Background(k.hover).Shrink(0)
					}
				})
			}
		})
	})
}
