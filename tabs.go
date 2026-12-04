package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const tabH = 28

func (a *App) tabStrip(c *ui.Context, k *colors) {
	tabs := a.tabs
	if len(tabs) > 1 {
		tabs = append([]*Tab(nil), a.tabs...)
	}
	track := ui.Row(c).Grow(1).MinWidth(80).Height(tabH + 6).Padding(3).Radius((tabH + 6) / 2).
		Background(k.track).AlignItems(ui.Center).ClipX().
		DragWindow().Role(ui.RoleTabList).Label("Tabs")
	track.Children(func() {
		for i, t := range tabs {
			if i > 0 && i != a.active && i-1 != a.active {
				ui.Box(c).Size(1, 14).Shrink(0).Background(k.tabSep)
			}
			a.tabItem(c, k, i, t)
		}
	})
}

func (a *App) tabItem(c *ui.Context, k *colors, i int, t *Tab) {
	active := i == a.active
	title := a.titleFor(t.Router.Location())
	e := ui.Row(c.Key(t.ID)).Height(tabH).Grow(1).Basis(140).MaxWidth(220).MinWidth(72).
		Padding(0, 8, 0, 10).Gap(6).AlignItems(ui.Center).Radius(tabH / 2).
		Role(ui.RoleTab).Selected(active).Label(title)
	if active {
		e.Background(k.tabActive).Shadow(0, 1, 2, 0, k.shadow)
	} else if e.Hovered() {
		e.Background(k.hover)
	}
	e.Transition(ui.ElementTransition{Colors: true, Position: true, Duration: 140 * time.Millisecond})
	e.Drag(t)
	if dragged, ok := ui.Drop[*Tab](e); ok && dragged != t {
		a.moveTab(dragged, i)
	}
	if e.Clicked() && !active {
		a.selectTab(i)
	}
	hovered := e.Hovered()
	e.Children(func() {
		dot := k.accent
		if !active {
			dot = k.textFaint
		}
		ui.Box(c).Size(7, 7).Radius(4).Background(dot).Shrink(0)
		ui.Text(c, title).FontSize(12.5).FontWeight(550).TextColor(k.text).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if hovered && len(a.tabs) > 1 {
			x := iconButton(c, k, "x", "Close Tab", 18, 11)
			x.OnClick(func() { a.closeTab(t) })
		}
	})
}
