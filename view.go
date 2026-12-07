package main

import (
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	chromeH    = 52
	cardGap    = 8
	cardRadius = 12
	sideRail   = 52
	footerH    = 48
	gap        = 10
)

func (a *App) view(c *ui.Context) {
	a.setServices(c.Services())
	k := colorsOf(c)
	a.shortcuts(c)
	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(k.chrome)
	}
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.sidePane(c, k)
		ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Padding(0, cardGap, cardGap, 0).Children(func() {
			a.chromeBar(c, k)
			card := ui.Column(c).Grow(1).MinHeight(0).Radius(cardRadius).Background(k.canvas).Clip().
				Shadow(0, 1, 2, 0, k.shadow).Focusable().FocusRing(false)
			if a.focusContent {
				a.focusContent = false
				card.Focus(ui.FocusOptions{PreventScroll: true})
			}
			card.Children(func() {
				if a.dbNotice != "" {
					ui.Text(c, a.dbNotice).FontSize(12).TextColor(k.warn).Padding(8, 16, 0, 16)
				}
				a.page(c, k)
			})
		})
	})
	a.palette(c, k)
	if t := a.tab(); t != nil && a.win != nil {
		title := a.titleFor(t.Router.Location())
		if title != "" {
			want := title + " — Kite"
			if want != a.lastTitle {
				a.lastTitle = want
				a.win.SetTitle(want)
			}
		}
	}
}

// chromeLeft is the inset that keeps the history buttons clear of the
// traffic lights once the sidebar has collapsed to a rail. The lights are
// measured from the window edge, and the rail already covers the first
// sideRail of that.
func (a *App) chromeLeft(c *ui.Context) float32 {
	left := c.TitleBar().Left
	if left <= sideRail {
		return 8
	}
	return left - sideRail + 8
}

// controlTop places a control of the given height on the traffic lights'
// center, clear of the card below.
func controlTop(c *ui.Context, size float32) float32 {
	bar := c.TitleBar()
	mid := float32(chromeH) / 2
	if bar.Bottom > 0 {
		above := bar.Height - bar.Bottom
		if above < 0 {
			above = 0
		}
		mid = above + (bar.Bottom-above)/2
	}
	top := mid - size/2
	if top < 0 {
		return 0
	}
	return top
}

func (a *App) chromeBar(c *ui.Context, k *colors) {
	ui.Row(c).Height(chromeH).Padding(0, 4, 0, 0).AlignItems(ui.End).ZIndex(1).DragWindow().Children(func() {
		if a.sideHidden {
			ui.Row(c).Height(chromeH).Padding(controlTop(c, 28), 4, 0, a.chromeLeft(c)).AlignItems(ui.Start).Shrink(0).Gap(1).Children(func() {
				a.history(c, k)
			})
		} else {
			ui.Box(c).Width(cardRadius).Shrink(0)
		}
		a.tabStrip(c, k)
		ui.Box(c).Width(8).Shrink(0)
		ui.Row(c).Height(chromeH).Padding(controlTop(c, 28), 0, 0, 0).AlignItems(ui.Start).Shrink(0).Gap(2).Children(func() {
			if iconButton(c, k, "command", "Command Palette", 28, 15).Tooltip("Command Palette  " + cmdPalette.Keys).Clicked() {
				a.openPalette()
			}
			if iconButton(c, k, "plus", "New Tab", 28, 15).Tooltip("New Tab  " + cmdNewTab.Keys).Clicked() {
				cur := "/work"
				if t := a.tab(); t != nil {
					cur = t.Router.Location()
				}
				a.addTab(cur)
			}
			if iconButton(c, k, "refresh-cw", "Refresh", 28, 15).Tooltip("Refresh").Clicked() {
				a.refreshPage = true
			}
			if key := a.currentIssueKey(); key != "" {
				if iconButton(c, k, "copy", "Copy key", 28, 14).Tooltip("Copy key").Clicked() {
					a.services.WriteClipboard(key)
					c.Toast("Copied " + key)
				}
				if !a.sample && a.baseURL != "" && iconButton(c, k, "external-link", "Open in browser", 28, 14).Tooltip("Open in browser").Clicked() {
					a.services.OpenURL(strings.TrimRight(a.baseURL, "/") + "/browse/" + key)
				}
			}
			a.searchCapsule(c, k)
			a.windowControls(c, k)
		})
	})
}

var (
	iconBack = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 19-7-7 7-7"/><path d="M19 12H5"/></svg>`)
	iconFwd  = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 19 7-7-7-7"/><path d="M5 12h14"/></svg>`)
)

func mustSVG(s string) *ui.SVG {
	svg, err := ui.ParseSVG([]byte(s))
	if err != nil {
		panic(err)
	}
	return svg
}

func (a *App) history(c *ui.Context, k *colors) {
	t := a.tab()
	if t == nil {
		return
	}
	a.historyButton(c, k, t.Router, -1)
	a.historyButton(c, k, t.Router, 1)
}

func (a *App) historyButton(c *ui.Context, k *colors, r *ui.Router, dir int) {
	label, glyph, can := "Back", iconBack, r.CanGoBack()
	if dir > 0 {
		label, glyph, can = "Forward", iconFwd, r.CanGoForward()
	}
	b := ui.ButtonBase(c).Size(28, 28).Radius(6).Center().Label(label).Tooltip(label)
	if !can {
		b.Opacity(0.4)
	} else if b.Pressed() {
		b.Background(k.pressed)
	} else if b.Hovered() {
		b.Background(k.hover)
	}
	b.OnClick(func() {
		if can {
			r.Go(dir)
		}
	})
	b.Children(func() {
		ui.Icon(c, glyph).Size(16, 16).TextColor(k.textMuted)
	})
}

func (a *App) searchCapsule(c *ui.Context, k *colors) {
	var in ui.Element
	field := ui.Row(c).Height(28).Width(200).Shrink(0).Gap(6).Padding(0, 8, 0, 10).Radius(14).
		AlignItems(ui.Center).Background(k.track).Cursor(ui.CursorText).Role(ui.RoleSearch)
	field.Children(func() {
		ui.Icon(c, icon("search")).Size(13, 13).Shrink(0).TextColor(k.textMuted)
		in = ui.TextInputBase(c, &a.searchText).Grow(1).MinWidth(0).FontSize(13).TextColor(k.text).
			Placeholder("Search").FocusRing(false).Search()
		if a.focusSearch {
			in.Focus()
			a.focusSearch = false
		}
		if in.Submitted() {
			a.submitSearch()
		}
		if a.searchText == "" {
			return
		}
		clear := ui.Box(c).Size(16, 16).Radius(8).Center().Background(k.textFaint).Role(ui.RoleButton).Label("Clear search")
		clear.Children(func() { ui.Icon(c, icon("x")).Size(9, 9).TextColor(k.chrome) })
		if clear.Clicked() || in.Shortcut(0, ui.KeyEscape) {
			a.searchText = ""
			in.Focus()
		}
	})
	if in.Focused() {
		field.Border(1, k.accent).Shadow(0, 0, 0, 2, k.accent.Alpha(0.3))
	}
	if field.Clicked() {
		in.Focus()
	}
}

func iconButton(c *ui.Context, k *colors, name, label string, size, glyph float32) ui.Element {
	b := ui.Box(c).Size(size, size).Center().Radius(8).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
	if b.Pressed() {
		b.Background(k.pressed)
	} else if b.Hovered() {
		b.Background(k.hover)
	}
	b.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
	col := k.textMuted
	if b.Hovered() {
		col = k.text
	}
	b.Children(func() {
		ui.Icon(c, icon(name)).Size(glyph, glyph).TextColor(col)
	})
	return b
}

var ownControls = runtime.GOOS == "windows"

func (a *App) windowControls(c *ui.Context, k *colors) {
	win := a.win
	if !ownControls || win == nil || win.IsFullScreen() {
		return
	}
	maximized := win.IsMaximized()
	ui.Row(c).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
		if iconButton(c, k, "minus", "Minimize", 30, 14).Clicked() {
			win.Minimize()
		}
		glyph, label := "square", "Maximize"
		if maximized {
			glyph, label = "copy", "Restore"
		}
		if iconButton(c, k, glyph, label, 30, 13).Clicked() {
			if maximized {
				win.Unmaximize()
			} else {
				win.Maximize()
			}
		}
		b := ui.Box(c).Size(30, 30).Center().Radius(8).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label("Close")
		col := k.textMuted
		if b.Hovered() {
			b.Background(ui.Hex("#c42b1c"))
			col = ui.Hex("#ffffff")
		}
		b.Children(func() { ui.Icon(c, icon("x")).Size(14, 14).TextColor(col) })
		if b.Clicked() {
			win.Close()
		}
	})
}

func (a *App) sidePane(c *ui.Context, k *colors) {
	w := a.sideW
	if a.sideHidden {
		w = sideRail
	}
	pane := ui.Column(c).Width(w).MinHeight(0)
	pane.Children(func() {
		if a.sideHidden {
			ui.Row(c).Height(chromeH).Shrink(0).DragWindow()
			ui.Column(c).Padding(10, 0, 0, 0).AlignItems(ui.Center).Children(func() {
				if iconButton(c, k, "panel-left", "Show Sidebar", 32, 16).Clicked() {
					a.sideHidden = false
					a.save()
				}
			})
			return
		}
		a.sideHeader(c, k)
		// The same inset the card keeps, so the account row ends on the
		// card's bottom corner instead of running past the curve.
		ui.Column(c).Grow(1).MinHeight(0).Padding(0, 0, cardGap, 0).Children(func() {
			a.sidebar(c, k)
		})
	})
}

// sideHeader holds back and forward beside the traffic lights. They share
// the lights' center, not the tab's: the tab sits on the card, lower than
// the lights.
func (a *App) sideHeader(c *ui.Context, k *colors) {
	bar := c.TitleBar()
	left := bar.Left
	if left == 0 {
		left = 8
	} else {
		left += 8
	}
	const hist float32 = 28
	ui.Row(c).Height(chromeH).Shrink(0).Padding(controlTop(c, hist), 8, 0, left).AlignItems(ui.Start).Clip().DragWindow().Children(func() {
		ui.Row(c).Height(hist).AlignItems(ui.Center).Shrink(0).Gap(1).Children(func() {
			a.history(c, k)
		})
		ui.Spacer(c)
		a.updateButton(c, k)
	})
}

// updateButton checks for a new version of Kite. Once a check has found
// one, it turns the accent color with a dot, so the update is one click.
func (a *App) updateButton(c *ui.Context, k *colors) {
	if !a.updatesOn {
		return
	}
	tip := "Check for Updates"
	if a.updateVersion != "" {
		tip = "Update to Kite " + a.updateVersion
	}
	b := iconButton(c, k, "download", tip, 28, 15).Tooltip(tip)
	if a.updateVersion != "" {
		b.Background(k.accent.Alpha(0.14))
		b.DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + r.W - 9, Y: r.Y + 4, W: 6, H: 6}, k.accent, 3)
		})
	}
	if b.Clicked() {
		cmdUpdates.Run(a)
	}
}

func textButton(c *ui.Context, k *colors, label string) ui.Element {
	b := ui.Box(c).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
	b.Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(k.accent)
	})
	return b
}

func (a *App) submitSearch() {
	q := stringsTrim(a.searchText)
	if q == "" {
		return
	}
	t := a.tab()
	if t == nil {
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

func (a *App) page(c *ui.Context, k *colors) {
	t := a.tab()
	if t == nil {
		return
	}
	t.Router.Animation = &ui.Snappy
	host := ui.Column(c).Grow(1).MinHeight(0).MinWidth(0)
	host.Children(func() {
		t.Router.View(c, func(r *ui.Route) {
			switch {
			case r.Match("/settings"):
				r.Title("Settings")
				a.settingsPage(c, k)
			case r.Match("/work/{key}"):
				a.issuePage(c, k, r, r.Param("key"))
			case r.Match("/work"):
				r.Title("Your work")
				a.listPage(c, k, r, "Open issues assigned to you.", "assignee = currentUser() AND resolution = Unresolved ORDER BY updated DESC", "/work")
			case r.Match("/recent/{key}"):
				a.issuePage(c, k, r, r.Param("key"))
			case r.Match("/recent"):
				r.Title("Recent")
				a.recentPage(c, k)
			case r.Match("/search/{key}"):
				a.issuePage(c, k, r, r.Param("key"))
			case r.Match("/search"):
				a.searchPage(c, k, r)
			case r.Match("/project/{pkey}/{key}"):
				a.issuePage(c, k, r, r.Param("key"))
			case r.Match("/project/{pkey}"):
				name := a.names["project:"+r.Param("pkey")]
				if name == "" {
					name = r.Param("pkey")
				}
				r.Title(name)
				a.listPage(c, k, r, "Newest in "+r.Param("pkey")+".", "project = "+r.Param("pkey")+" ORDER BY updated DESC", "/project/"+r.Param("pkey"))
			case r.Match("/board/{id}"):
				a.boardPage(c, k, r)
			case r.Match("/sprint/{id}/{key}"):
				a.issuePage(c, k, r, r.Param("key"))
			case r.Match("/sprint/{id}"):
				a.sprintPage(c, k, r)
			case r.Match("/issue/{key}"):
				a.issuePage(c, k, r, r.Param("key"))
			default:
				r.Title("Not found")
				ui.Text(c, "That page is not in Kite.").Padding(24).TextColor(k.textMuted)
			}
		})
	})
}

func stringsTrim(s string) string {
	i, j := 0, len(s)
	for i < j && (s[i] == ' ' || s[i] == '\n' || s[i] == '\t') {
		i++
	}
	for j > i && (s[j-1] == ' ' || s[j-1] == '\n' || s[j-1] == '\t') {
		j--
	}
	return s[i:j]
}

func urlQuery(s string) string {
	// Encode like a query value, without pulling the whole string into a URL.
	var b []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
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
