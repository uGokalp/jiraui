package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	tabH          = 28
	tabRadius     = tabH / 2
	tabGap        = 4
	tabPad        = 12
	tabClose      = 18
	tabCloseInset = 5
	tabMin        = 48
	tabActiveMin  = 112
	tabBasis      = 180
	tabMax        = 220
)

func (a *App) tabStrip(c *ui.Context, k *colors) {
	tabs := a.tabs
	if len(tabs) > 1 {
		tabs = append([]*Tab(nil), a.tabs...)
	}
	ui.Row(c).Grow(1).MinWidth(80).Height(chromeH).Padding(controlTop(c, tabH), 0, 0, 0).AlignItems(ui.Start).Gap(tabGap).ClipX().
		Role(ui.RoleTabList).Label("Tabs").Children(func() {
		prevHot := false
		for i, t := range tabs {
			prevHot = a.tabItem(c, k, i, t, prevHot)
		}
	})
}

// tabItem draws one tab and reports whether it shows a pill, so the next
// tab knows to drop the separator between them.
func (a *App) tabItem(c *ui.Context, k *colors, i int, t *Tab, prevHot bool) bool {
	active := i == a.active
	closable := len(a.tabs) > 1
	title := a.titleFor(t.Router.Location())

	row := ui.Row(c.Key(t.ID)).Height(tabH).Grow(1).Shrink(1).Basis(tabBasis).MaxWidth(tabMax).
		Radius(tabRadius).AlignItems(ui.Center)
	if active {
		row.MinWidth(tabActiveMin)
	} else {
		row.MinWidth(tabMin)
	}
	hovered := row.Hovered()
	hot := active || hovered
	switch {
	case active:
		row.Background(k.tabActive).Shadow(0, 1, 2, 0, k.shadow)
	case hovered:
		row.Background(k.hover)
	}
	if i > 0 && !hot && !prevHot {
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X - tabGap/2 - 0.5, Y: r.Y + (r.H-14)/2, W: 1, H: 14}, k.tabSep, 0)
		})
	}
	row.Transition(ui.ElementTransition{Colors: true, Position: true, Duration: 140 * time.Millisecond})
	row.Drag(t)
	if dragged, ok := ui.Drop[*Tab](row); ok && dragged != t {
		a.moveTab(dragged, i)
	}

	right := float32(tabPad)
	if closable {
		right = tabCloseInset + tabClose + 2
	}
	row.Children(func() {
		b := ui.ButtonBase(c).Grow(1).MinWidth(0).Height(tabH).Padding(0, right, 0, tabPad).AlignItems(ui.Center).Justify(ui.Start).
			Role(ui.RoleTab).Selected(active).Label(title).Background(ui.Transparent)
		if !active {
			b.OnClick(func() { a.selectTab(i) })
		}
		ink, weight := k.textMuted, 500
		if active {
			ink, weight = k.text, 600
		}
		b.Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(weight).TextColor(ink).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
		})
		if closable && hot {
			iconButton(c, k, "x", "Close Tab", tabClose, 10).Absolute().Right(tabCloseInset).Top((tabH - tabClose) / 2).
				OnClick(func() { a.closeTab(t) })
		}
	})
	return hot
}
