package main

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	titleH = 48
	gap    = 10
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
	ui.Column(c).Fill().Children(func() {
		a.titleBar(c, k)
		body := ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch)
		body.Children(func() {
			a.sidePane(c, k)
			ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Background(k.canvas).Children(func() {
				a.header(c, k)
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

func (a *App) titleBar(c *ui.Context, k *colors) {
	bar := c.TitleBar()
	left := bar.Left
	if left == 0 {
		left = 14
	} else {
		left += 12
	}
	ui.Row(c).Height(titleH).Padding(0, 12, 0, left).Gap(10).AlignItems(ui.Center).DragWindow().Children(func() {
		a.tabStrip(c, k)
		ui.Spacer(c).MinWidth(24)
		ui.Row(c).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
			if iconButton(c, k, "command", "Command Palette", 30, 16).Tooltip("Command Palette  " + cmdPalette.Keys).Clicked() {
				a.openPalette()
			}
			if iconButton(c, k, "plus", "New Tab", 30, 16).Tooltip("New Tab  " + cmdNewTab.Keys).Clicked() {
				cur := "/work"
				if t := a.tab(); t != nil {
					cur = t.Router.Location()
				}
				a.addTab(cur)
			}
		})
		a.windowControls(c, k)
	})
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
		w = 52
	}
	pane := ui.Column(c).Width(w).MinHeight(0)
	pane.BorderWidth(0, 1, 0, 0).BorderColor(k.line)
	pane.Children(func() {
		if a.sideHidden {
			ui.Column(c).Padding(10, 0, 0, 0).AlignItems(ui.Center).Children(func() {
				if iconButton(c, k, "panel-left", "Show Sidebar", 32, 16).Clicked() {
					a.sideHidden = false
					a.save()
				}
			})
			return
		}
		a.sidebar(c, k)
	})
}

func (a *App) header(c *ui.Context, k *colors) {
	t := a.tab()
	ui.Column(c).BorderWidth(0, 0, 1, 0).BorderColor(k.line).Children(func() {
		ui.Row(c).Height(44).Padding(0, 14, 0, 8).Gap(8).AlignItems(ui.Center).Children(func() {
			if t != nil {
				ui.BackButton(c, t.Router)
				ui.ForwardButton(c, t.Router)
			}
			title := "Kite"
			if t != nil {
				title = a.titleFor(t.Router.Location())
			}
			ui.Text(c, title).FontSize(15).FontWeight(650).TextColor(k.text).SingleLine().Ellipsis("…").Shrink(1).MinWidth(40)
			ui.Spacer(c)
			if a.sample {
				ui.Text(c, "Sample").FontSize(12).TextColor(k.textFaint)
				if ui.Button(c, "Connect").Clicked() {
					a.openSettings()
				}
			}
			if iconButton(c, k, "refresh-cw", "Refresh", 28, 15).Tooltip("Refresh").Clicked() {
				a.refreshPage = true
			}
			field := ui.SearchField(c, &a.searchText).Width(220).Placeholder("Search")
			if a.focusSearch {
				field.Focus()
				a.focusSearch = false
			}
			if field.Submitted() {
				a.submitSearch()
			}
		})
		if a.dbNotice != "" {
			ui.Text(c, a.dbNotice).FontSize(12).TextColor(k.warn).Padding(0, 16, 8, 16)
		}
	})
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
