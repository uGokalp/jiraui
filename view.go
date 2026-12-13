package main

import (
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	chromeH    = 52
	cardGap    = 8
	cardRadius = 12
	sideRail   = cardGap
	footerH    = 48
	gap        = 10
)

var (
	quick = ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}})
	// hoverable is a control that shades as the pointer is over it and
	// darker as it is pressed.
	hoverable = s.Of(s.Cursor(s.CursorPointer), s.Hover(s.Background(k.hover)), s.Pressed(s.Background(k.pressed)), quick)
)

func (a *App) view() {
	c := ui.Current()
	a.setContext(c)
	a.shortcuts()
	vibrancy := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrancy.Get() {
			return s.Background(k.veil)
		}
		return s.Background(k.chrome)
	}))
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		a.sidePane()
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(0, cardGap, cardGap, 0), sideSlide).Children(func() {
			a.chromeBar()
			a.toolbar()
			ui.Column().Ref(&a.content).Focusable().FocusRing(false).
				Style(s.Grow(1), s.MinHeight(0), s.Radius(cardRadius), s.Background(k.canvas), s.Overflow(s.Clip)).
				Children(func() {
					ui.Show(func() bool { a.watch(); return a.dbNotice != "" }, func() {
						ui.Text(func() string { a.watch(); return a.dbNotice }).
							Style(s.FontSize(12), s.TextColor(k.warn), s.Padding(8, 16, 0, 16))
					})
					a.page()
				})
		})
	})
	a.palette()
	ui.Effect(func() {
		a.watch()
		t := a.tab()
		if t == nil {
			return
		}
		title := a.titleFor(t.Router.Location())
		if title == "" || a.win == nil {
			return
		}
		if want := title + " — Kite"; want != a.lastTitle {
			a.lastTitle = want
			a.win.SetTitle(want)
		}
	})
	// A tab's router moves on its own, with Back and Forward, so the tabs
	// are saved as any of them moves.
	ui.Effect(func() {
		a.watch()
		for _, t := range a.tabs {
			t.Router.Location()
		}
		ui.Untrack(func() struct{} { a.save(); return struct{}{} })
	})
}

// tabID is the active tab, followed.
func (a *App) tabID() string {
	a.watch()
	if t := a.tab(); t != nil {
		return t.ID
	}
	return ""
}

// chromeLeft is the inset that keeps the history buttons clear of the
// traffic lights once the sidebar has collapsed to a rail. The lights are
// measured from the window edge, and the rail already covers the first
// sideRail of that.
func chromeLeft(bar ui.TitleBar) float32 {
	if bar.Left <= sideRail {
		return 8
	}
	return bar.Left - sideRail + 8
}

// controlTop places a control of the given height on the traffic lights'
// center, clear of the card below.
func controlTop(bar ui.TitleBar, size float32) float32 {
	mid := float32(chromeH) / 2
	if bar.Bottom > 0 {
		above := max(bar.Height-bar.Bottom, 0)
		mid = above + (bar.Bottom-above)/2
	}
	return max(mid-size/2, 0)
}

func (a *App) chromeBar() {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(s.Height(chromeH), s.Padding(0, 4, 0, 0), s.Align(s.End), s.ZIndex(1)).Children(func() {
		ui.Show(func() bool { return !a.sideRoom.Get() }, func() {
			ui.Row().Style(s.Height(chromeH), s.Align(s.Start), s.NoShrink(true), s.Gap(1), s.Dynamic(func() s.Attr {
				b := bar.Get()
				return s.Padding(controlTop(b, 28), 4, 0, chromeLeft(b))
			})).Children(func() {
				a.sideToggle()
				a.history()
			})
		}, func() {
			ui.Box().Style(s.Width(cardRadius), s.NoShrink(true))
		})
		a.tabStrip()
		ui.Box().Style(s.Width(8), s.NoShrink(true))
		ui.Row().Style(s.Height(chromeH), s.Align(s.Start), s.NoShrink(true), s.Gap(2), s.Dynamic(func() s.Attr {
			return s.Padding(controlTop(bar.Get(), 28), 0, 0, 0)
		})).Children(func() {
			a.searchCapsule()
			iconButton("command", "Command Palette", 28, 15).Tooltip("Command Palette  " + cmdPalette.Keys).OnClick(a.act(a.openPalette))
			a.windowControls()
		})
	})
}

// refresh reads the page shown again from the site.
func (a *App) refresh() {
	if t := a.tab(); t != nil {
		a.forcePath = t.Router.Path()
	}
}

// forced reports whether a refresh asked for the page at path, once.
func (a *App) forced(path string) bool {
	if a.forcePath == "" || a.forcePath != path {
		return false
	}
	a.forcePath = ""
	return true
}

var (
	iconBack = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 19-7-7 7-7"/><path d="M19 12H5"/></svg>`)
	iconFwd  = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 19 7-7-7-7"/><path d="M5 12h14"/></svg>`)
)

func mustSVG(src string) *ui.SVG {
	svg, err := ui.ParseSVG([]byte(src))
	if err != nil {
		panic(err)
	}
	return svg
}

// history is back and forward for the active tab.
func (a *App) history() {
	ui.DynamicOn(a.tabID, func(string) {
		t := a.tab()
		if t == nil {
			return
		}
		historyButton(t.Router, -1)
		historyButton(t.Router, 1)
	})
}

func historyButton(r *ui.Router, dir int) {
	label, glyph, can := "Back", iconBack, r.CanGoBack
	if dir > 0 {
		label, glyph, can = "Forward", iconFwd, r.CanGoForward
	}
	ui.ButtonBase().Label(label).Tooltip(label).
		Style(s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Dynamic(func() s.Attr {
			if !can() {
				return s.Opacity(0.4)
			}
			return hoverable
		})).
		OnClick(func() {
			if can() {
				r.Go(dir)
			}
		}).
		Children(func() {
			ui.Icon(glyph).Style(s.Width(16), s.Height(16), s.TextColor(k.textMuted))
		})
}

func (a *App) searchCapsule() {
	field := ui.Row().Role(ui.RoleSearch).Style(s.Height(28), s.Width(200), s.NoShrink(true), s.Gap(6), s.Padding(0, 8, 0, 10), s.Radius(14),
		s.Align(s.Center), s.Background(k.track), s.Cursor(s.CursorText), s.BorderWidth(1), s.BorderColor(s.Transparent),
		s.FocusWithin(s.BorderColor(k.accent), s.Shadow(s.BoxShadow{Spread: 2, Color: k.accent.Alpha(0.3)})))
	field.Children(func() {
		ui.Icon(icon("search")).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(k.textMuted))
		in := ui.TextInputBase(a.searchText).Placeholder("Search").Search()
		in.FocusRing(false).Ref(&a.search).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(k.text))
		in.OnSubmit(a.act(a.submitSearch))
		in.OnShortcut(0, ui.KeyEscape, func() { a.searchText.Set("") })
		ui.Show(func() bool { return a.searchText.Get() != "" }, func() {
			ui.Box().Role(ui.RoleButton).Label("Clear search").
				Style(s.Width(16), s.Height(16), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Background(k.textFaint), s.Cursor(s.CursorPointer)).
				OnClick(func() {
					a.searchText.Set("")
					a.search.Focus()
				}).
				Children(func() {
					ui.Icon(icon("x")).Style(s.Width(9), s.Height(9), s.TextColor(k.chrome))
				})
		})
	})
	field.OnClick(func() { a.search.Focus() })
}

func iconButton(name, label string, size, glyph float32) ui.Element {
	return ui.Box().Role(ui.RoleButton).Label(label).
		Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.NoShrink(true),
			s.TextColor(k.textMuted), hoverable, s.Hover(s.TextColor(k.text))).
		Children(func() {
			ui.Icon(icon(name)).Style(s.Width(glyph), s.Height(glyph))
		})
}

var ownControls = runtime.GOOS == "windows"

func (a *App) windowControls() {
	win := a.win
	if !ownControls || win == nil {
		return
	}
	ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		iconButton("minus", "Minimize", 30, 14).OnClick(win.Minimize)
		iconButton("square", "Maximize", 30, 13).OnClick(func() {
			if win.IsMaximized() {
				win.Unmaximize()
			} else {
				win.Maximize()
			}
		})
		ui.Box().Role(ui.RoleButton).Label("Close").
			Style(s.Width(30), s.Height(30), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Cursor(s.CursorPointer),
				s.TextColor(k.textMuted), s.Hover(s.Background(s.Hex("#c42b1c")), s.TextColor(s.Hex("#ffffff")))).
			OnClick(win.Close).
			Children(func() { ui.Icon(icon("x")).Style(s.Width(14), s.Height(14)) })
	})
}

// sideSlide moves the sidebar and the page together: the page is laid
// out once at its new width and glides to its new place beside the
// sidebar's edge, so nothing reflows while they move and no gap opens
// between them.
var sideSlide = ui.Animate(&ui.Transition{Position: true, Animation: ui.Animation{Duration: sideSlideTime, Ease: ui.EaseOut}})

const sideSlideTime = 240 * time.Millisecond

// sidePane is the sidebar, on a panel of its own that slides out past the
// window's edge. Its contents stay while it slides away, then go.
func (a *App) sidePane() {
	c := ui.Current()
	mounted := ui.NewSignal(!a.sideHidden)
	var done func()
	ui.Watch(func() bool { a.watch(); return a.sideHidden }, func(hidden, _ bool) {
		if done != nil {
			done()
			done = nil
		}
		a.sideRoom.Set(!hidden)
		if !hidden {
			mounted.Set(true)
			return
		}
		done = c.After(sideSlideTime+40*time.Millisecond, func() {
			done = nil
			if a.sideHidden {
				mounted.Set(false)
			}
		})
	})
	ui.Box().Style(s.NoShrink(true), s.Dynamic(func() s.Attr {
		if !a.sideRoom.Get() {
			return s.Width(sideRail)
		}
		a.watch()
		return s.Width(a.sideW)
	}))
	ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.ZIndex(5), s.MinHeight(0), sideSlide, s.Dynamic(func() s.Attr {
		a.watch()
		left := float32(0)
		if a.sideHidden {
			left = -a.sideW
		}
		return s.Of(s.Left(left), s.Width(a.sideW))
	})).Children(func() {
		ui.Show(mounted, func() {
			a.sideHeader()
			a.brand()
			// The same inset the card keeps, so the account row ends on the
			// card's bottom corner instead of running past the curve.
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 0, cardGap, 0)).Children(a.sidebar)
		})
	})
}

// brand names the app over the sidebar, with the ways to find what is
// not on it.
func (a *App) brand() {
	ui.Row().Style(s.Height(44), s.Padding(0, 8, 0, 18), s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Text(appName).Style(s.FontSize(21), s.FontWeight(700), s.TextColor(k.text))
		ui.Spacer()
		iconButton("search", "Search Issues", 28, 15).Tooltip("Search Issues  " + cmdPalette.Keys).OnClick(a.act(a.openPalette))
	})
}

// sideHeader holds back and forward beside the traffic lights. They share
// the lights' center, not the tab's: the tab sits on the card, lower than
// the lights.
func (a *App) sideHeader() {
	bar := ui.Current().TitleBar()
	const hist float32 = 28
	ui.Row().DragWindow().Style(s.Height(chromeH), s.NoShrink(true), s.Align(s.Start), s.Overflow(s.Clip), s.Dynamic(func() s.Attr {
		b := bar.Get()
		left := b.Left + 8
		if b.Left == 0 {
			left = 8
		}
		return s.Padding(controlTop(b, hist), 8, 0, left)
	})).Children(func() {
		a.sideToggle()
		ui.Spacer()
		ui.Row().Style(s.Height(hist), s.Align(s.Center), s.NoShrink(true), s.Gap(1)).Children(a.history)
	})
}

// sideToggle hides and shows the sidebar from beside the traffic lights,
// where it stays as the sidebar folds.
func (a *App) sideToggle() {
	ui.DynamicOn(func() bool { a.watch(); return a.sideHidden }, func(hidden bool) {
		label := "Hide Sidebar"
		if hidden {
			label = "Show Sidebar"
		}
		iconButton("panel-left", label, 28, 15).Tooltip(label + "  " + cmdSidebar.Keys).OnClick(a.act(func() { cmdSidebar.Run(a) }))
	})
}

// updateButton checks for a new version of Kite. Once a check has found
// one, it turns the accent color with a dot, so the update is one click.
func (a *App) updateButton() {
	ui.DynamicOn(func() string {
		a.watch()
		if !a.updatesOn {
			return "-"
		}
		return a.updateVersion
	}, func(version string) {
		if version == "-" {
			return
		}
		tip := "Check for Updates"
		if version != "" {
			tip = "Update to Kite " + version
		}
		b := iconButton("download", tip, 28, 15).Style(s.Margin(0, 8, 0, 0)).Tooltip(tip).OnClick(func() { cmdUpdates.Run(a) })
		if version != "" {
			b.Style(s.Background(k.accent.Alpha(0.14))).DrawOver(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X + r.W - 9, Y: r.Y + 4, W: 6, H: 6}, k.accent, 3)
			})
		}
	})
}

func textButton(label string) ui.Element {
	return ui.Box().Role(ui.RoleButton).Label(label).Style(s.Cursor(s.CursorPointer)).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(k.accent))
	})
}

func (a *App) submitSearch() {
	q := stringsTrim(a.searchText.Peek())
	t := a.tab()
	if q == "" || t == nil {
		return
	}
	if looksLikeKey(q) {
		a.openIssue(q, false)
		return
	}
	t.Router.Push("/search?q=" + urlQuery(q))
	a.save()
}

func (a *App) openSettings() {
	t := a.tab()
	if t == nil {
		return
	}
	if !a.drafting {
		a.prepareDrafts()
	}
	if t.Router.Path() != "/settings" {
		t.Router.Push("/settings")
		a.save()
	}
}

// page shows the active tab's pages. Each page is made once, as it first
// shows, and keeps its elements while the tab's history holds it.
func (a *App) page() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0)).Children(func() {
		ui.DynamicOn(a.tabID, func(string) {
			t := a.tab()
			if t == nil {
				return
			}
			t.Router.Animation = &ui.Snappy
			t.Router.View(a.route)
		})
	})
}

func (a *App) route(r *ui.Route) {
	switch {
	case r.Match("/settings"):
		r.Title("Settings")
		a.settingsPage()
	case r.Match("/work/{key}"), r.Match("/recent/{key}"), r.Match("/search/{key}"),
		r.Match("/project/{pkey}/{key}"), r.Match("/sprint/{id}/{key}"), r.Match("/issue/{key}"):
		a.issuePage(r, r.Param("key"))
	case r.Match("/work"):
		r.Title("Your work")
		a.listPage(r, "Open issues assigned to you.", func() string { return workJQL }, "/work")
	case r.Match("/recent"):
		r.Title("Recent")
		a.recentPage(r)
	case r.Match("/search"):
		a.searchPage(r)
	case r.Match("/project/{pkey}"):
		a.projectPage(r, r.Param("pkey"))
	case r.Match("/board/{id}"):
		a.boardPage(r)
	case r.Match("/sprint/{id}"):
		a.sprintPage(r)
	default:
		r.Title("Not found")
		ui.Text("That page is not in Kite.").Style(s.Padding(24), s.TextColor(k.textMuted))
	}
}

func stringsTrim(str string) string {
	return strings.Trim(str, " \n\t")
}

func urlQuery(str string) string {
	// Encode like a query value, without pulling the whole string into a URL.
	var b []byte
	for i := 0; i < len(str); i++ {
		c := str[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' {
			b = append(b, c)
			continue
		}
		if c == ' ' {
			b = append(b, '+')
			continue
		}
		b = append(b, '%', hex(c>>4), hex(c&15))
	}
	return string(b)
}

func hex(n byte) byte {
	if n < 10 {
		return '0' + n
	}
	return 'A' + n - 10
}
