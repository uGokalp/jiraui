package main

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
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

func (a *App) tabStrip() {
	bar := ui.Current().TitleBar()
	ui.Row().Role(ui.RoleTabList).Label("Tabs").
		Style(s.Grow(1), s.MinWidth(80), s.Height(chromeH), s.Align(s.Start), s.Gap(tabGap), s.Overflow(s.ClipX), s.Dynamic(func() s.Attr {
			return s.Padding(controlTop(bar.Get(), tabH), 0, 0, 0)
		})).
		Children(func() {
			ui.For(func() []*Tab { a.watch(); return slices.Clone(a.tabs) }, func(t *Tab) string { return t.ID }, a.tabItem)
		})
}

func (a *App) indexOf(t *Tab) int { return slices.Index(a.tabs, t) }

// tabItem is one tab: a pill while it is active or the pointer is over
// it, and a line before it otherwise, unless the tab before is a pill.
func (a *App) tabItem(t *Tab) {
	hovered := ui.NewSignal(false)
	active := func() bool { a.watch(); return a.tab() == t }
	closable := func() bool { a.watch(); return len(a.tabs) > 1 }
	title := func() string { a.watch(); return a.titleFor(t.Router.Location()) }
	row := ui.Row().Style(s.Height(tabH), s.Grow(1), s.Shrink(1), s.Basis(tabBasis), s.MaxWidth(tabMax), s.Radius(tabRadius), s.Align(s.Center),
		ui.Animate(&ui.Transition{Colors: true, Position: true, Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}}),
		s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.MinWidth(tabActiveMin), s.Background(k.tabActive), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: k.shadow}))
			}
			return s.Of(s.MinWidth(tabMin), s.Hover(s.Background(k.hover)))
		}))
	row.OnHover(hovered.Set)
	row.Drag(t)
	row.OnDrop(func(dragged *Tab, _ ui.Point) {
		if dragged != t {
			a.moveTab(dragged, a.indexOf(t))
			a.changed()
		}
	})
	row.Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Left(-tabGap/2-0.5), s.Top((tabH-14)/2), s.Width(1), s.Height(14), s.Background(k.tabSep),
			s.Dynamic(func() s.Attr {
				a.watch()
				i := a.indexOf(t)
				if i <= 0 || active() || hovered.Get() || a.active == i-1 {
					return s.Opacity(0)
				}
				return s.Opacity(1)
			}))
		ui.ButtonBase().Role(ui.RoleTab).Checked(active).Label(title).
			Style(s.Grow(1), s.MinWidth(0), s.Height(tabH), s.Align(s.Center), s.Justify(s.Start), s.Background(s.Transparent),
				s.Dynamic(func() s.Attr {
					right := float32(tabPad)
					if closable() {
						right = tabCloseInset + tabClose + 2
					}
					return s.Padding(0, right, 0, tabPad)
				})).
			OnClick(a.act(func() { a.selectTab(a.indexOf(t)) })).
			Children(func() {
				ui.Text(title).Style(s.FontSize(13), oneLine, s.MinWidth(0), s.Shrink(1), s.Dynamic(func() s.Attr {
					if active() {
						return s.Of(s.TextColor(k.text), s.FontWeight(600))
					}
					return s.Of(s.TextColor(k.textMuted), s.FontWeight(500))
				}))
			})
		ui.Show(func() bool { return closable() && (active() || hovered.Get()) }, func() {
			iconButton("x", "Close Tab", tabClose, 10).
				Style(s.Position(s.Absolute), s.Right(tabCloseInset), s.Top((tabH-tabClose)/2)).
				OnClick(a.act(func() { a.closeTab(t) }))
		})
	})
}
