package main

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	tabH          = 32
	tabRadius     = 9
	tabPad        = 11
	tabClose      = 18
	tabCloseInset = 7
	tabMin        = 52
	tabActiveMin  = 150
	tabBasis      = 196
	tabMax        = 240
	tabGlyph      = 14
)

var (
	fadeInk = s.RGB(0, 0, 0)
	// tabFade lets a label run out under the tab's end instead of cutting
	// it with an ellipsis.
	tabFade = ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: fadeInk, At: 0}, {Color: fadeInk, At: 0.78}, {Color: s.Transparent, At: 1},
	}}
)

func (a *App) tabStrip() {
	bar := ui.Current().TitleBar()
	ui.Row().Role(ui.RoleTabList).Label("Tabs").
		Style(s.Grow(1), s.Shrink(1), s.MinWidth(80), s.Height(chromeH), s.Align(s.Start), s.Overflow(s.ClipX), s.Dynamic(func() s.Attr {
			return s.Padding(controlTop(bar.Get(), tabH), 0, 0, 0)
		})).
		Children(func() {
			ui.For(func() []*Tab { a.watch(); return slices.Clone(a.tabs) }, func(t *Tab) string { return t.ID }, a.tabItem)
			ui.Box().Style(s.Padding(2, 0, 0, 4), s.NoShrink(true)).Children(func() {
				iconButton("plus", "New Tab", 28, 15).Tooltip("New Tab  " + cmdNewTab.Keys).OnClick(a.act(func() { cmdNewTab.Run(a) }))
			})
		})
}

func (a *App) indexOf(t *Tab) int { return slices.Index(a.tabs, t) }

// tabFace is what a tab shows of the page it is on: an issue's type and
// key beside its summary, or a list's icon beside its name.
type tabFace struct {
	glyph      *ui.SVG
	tint       s.Color
	key, title string
	tinted     bool
}

func (a *App) faceOf(loc string) tabFace {
	path, _, _ := strings.Cut(loc, "?")
	if key := issueKeyOf(path); key != "" {
		f := tabFace{glyph: icon("bookmark"), tint: k.accent, tinted: true, key: key}
		if it, ok := a.cat.Get(key); ok {
			f.glyph, f.tint, f.title = typeIcon(it.Type), typeColor(it.Type), it.Summary
		}
		return f
	}
	name := "inbox"
	first, _, _ := strings.Cut(strings.Trim(path, "/"), "/")
	switch first {
	case "recent":
		name = "clock"
	case "search":
		name = "search"
	case "settings":
		name = "settings"
	case "project":
		name = "folder"
	case "board", "sprint":
		name = "kanban"
	}
	return tabFace{glyph: icon(name), title: a.titleFor(loc)}
}

// tabItem is one tab: a raised card while it is active, a shade while
// the pointer is over it, and otherwise a hairline before it, unless the
// tab before is raised or shaded.
func (a *App) tabItem(t *Tab) {
	hovered := ui.NewSignal(false)
	active := func() bool { a.watch(); return a.tab() == t }
	closable := func() bool { a.watch(); return len(a.tabs) > 1 }
	face := ui.NewMemo(func() tabFace { a.watch(); return a.faceOf(t.Router.Location()) })
	label := func() string {
		f := face.Get()
		if f.key != "" && f.title != "" {
			return f.key + " " + f.title
		}
		if f.key != "" {
			return f.key
		}
		return f.title
	}
	row := ui.Row().Style(s.Height(tabH), s.Grow(0), s.Shrink(1), s.Basis(tabBasis), s.Radius(tabRadius), s.Align(s.Center),
		ui.Animate(&ui.Transition{Colors: true, Position: true, Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}}),
		s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.NoShrink(true), s.Basis(s.Auto), s.MinWidth(tabActiveMin), s.MaxWidth(tabMax), s.Background(k.tabActive),
					s.BorderWidth(1), s.BorderColor(k.cardBorder), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: k.shadow}))
			}
			return s.Of(s.MinWidth(tabMin), s.MaxWidth(tabBasis), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Hover(s.Background(k.hover)))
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
		ui.Box().Style(s.Position(s.Absolute), s.Left(-1), s.Top((tabH-14)/2-1), s.Width(1), s.Height(14), s.Background(k.tabSep),
			s.Dynamic(func() s.Attr {
				a.watch()
				i := a.indexOf(t)
				if i <= 0 || active() || hovered.Get() || a.active == i-1 {
					return s.Opacity(0)
				}
				return s.Opacity(1)
			}))
		ui.ButtonBase().Role(ui.RoleTab).Checked(active).Label(label).
			Style(s.Grow(1), s.MinWidth(0), s.Height(tabH-2), s.Gap(8), s.Align(s.Center), s.Justify(s.Start), s.Background(s.Transparent),
				s.Dynamic(func() s.Attr {
					right := float32(tabPad)
					if closable() && (active() || hovered.Get()) {
						right = tabCloseInset + tabClose + 4
					}
					return s.Padding(0, right, 0, tabPad)
				})).
			OnClick(a.act(func() { a.selectTab(a.indexOf(t)) })).
			Children(func() {
				ui.DynamicOn(func() *ui.SVG { return face.Get().glyph }, func(g *ui.SVG) {
					ui.Icon(g).Style(s.Width(tabGlyph), s.Height(tabGlyph), s.NoShrink(true), s.Dynamic(func() s.Attr {
						f := face.Get()
						switch {
						case f.tinted || f.key != "":
							return s.TextColor(f.tint)
						case active():
							return s.TextColor(k.text)
						}
						return s.TextColor(k.textMuted)
					}))
				})
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center), s.Overflow(s.ClipX)).Mask(ui.Mask{Image: tabFade}).Children(func() {
					ui.Show(func() bool { return face.Get().key != "" }, func() {
						ui.Text(func() string { return face.Get().key }).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true), s.NoShrink(true),
							s.FontFeatures("tnum"), s.Dynamic(func() s.Attr {
								if active() {
									return s.TextColor(k.textMuted)
								}
								return s.TextColor(k.textFaint)
							}))
					})
					ui.Text(func() string { return face.Get().title }).Style(s.FontSize(13), s.SingleLine(true), s.NoShrink(true), s.Dynamic(func() s.Attr {
						if active() {
							return s.Of(s.TextColor(k.text), s.FontWeight(550))
						}
						return s.Of(s.TextColor(k.textMuted), s.FontWeight(500))
					}))
				})
			})
		ui.Show(func() bool { return closable() && (active() || hovered.Get()) }, func() {
			iconButton("x", "Close Tab", tabClose, 10).
				Style(s.Position(s.Absolute), s.Right(tabCloseInset), s.Top((tabH-2-tabClose)/2), s.Radius(5)).
				OnClick(a.act(func() { a.closeTab(t) }))
		})
	})
}
