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
	a.services = c.Services()
	if t := a.tab(); t == nil || t.Router.Path() != "/settings" {
		a.drafting = false
	}
	k := colorsOf(c)
	a.shortcuts(c)
	c.Root().Background(k.bgBottom)
	ui.Column(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) { paintBackground(p, r, k) }).Children(func() {
		a.titleBar(c, k)
		body := ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch)
		body.Children(func() {
			a.sidePane(c, k)
			ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
				a.header(c, k)
				a.page(c, k)
			})
		})
	})
	a.palette(c, k)
	if t := a.tab(); t != nil && a.win != nil {
		title := a.titleFor(t.Router.Location())
		if title != "" {
			a.win.SetTitle(title + " — Kite")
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
	ui.Row(c).Height(titleH).Padding(0, 12, 0, left).Gap(12).AlignItems(ui.Center).DragWindow().Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			mark := ui.Box(c).Size(22, 22).Radius(6).Background(k.accent).Center()
			mark.Children(func() {
				ui.Icon(c, icon("zap")).Size(14, 14).TextColor(ui.Hex("#ffffff"))
			})
			ui.Text(c, "Kite").FontSize(14).FontWeight(650).TextColor(k.text)
		})
		a.tabStrip(c, k)
		ui.Spacer(c).MinWidth(24)
		ui.Row(c).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
			if iconButton(c, k, "command", "Command Palette", 30, 16).Tooltip("Command Palette  ⌘K").Clicked() {
				a.openPalette()
			}
			if iconButton(c, k, "plus", "New Tab", 30, 16).Tooltip("New Tab  ⌘T").Clicked() {
				cur := "/work"
				if t := a.tab(); t != nil {
					cur = listPath(t.Router.Path())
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
	pane := ui.Column(c).Width(w).MinHeight(0).Background(k.card.Alpha(0.55)).Border(0, k.line)
	pane.BorderWidth(0, 1, 0, 0)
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
	ui.Column(c).Background(k.card.Alpha(0.72)).BorderWidth(0, 0, 1, 0).BorderColor(k.line).Children(func() {
		ui.Row(c).Height(48).Padding(0, 14, 0, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			if t != nil {
				ui.BackButton(c, t.Router)
				ui.ForwardButton(c, t.Router)
			}
			title := "Kite"
			if t != nil {
				title = a.titleFor(t.Router.Location())
			}
			ui.Text(c, title).FontSize(16).FontWeight(650).TextColor(k.text).SingleLine().Ellipsis("…").Shrink(1).MinWidth(40)
			ui.Spacer(c)
			if iconButton(c, k, "refresh-cw", "Refresh", 30, 15).Tooltip("Refresh  ⌘R").Clicked() {
				a.refreshPage = true
			}
			field := ui.SearchField(c, &a.searchText).Width(240).Placeholder("Search issues")
			if a.focusSearch {
				field.Focus()
				a.focusSearch = false
			}
			if field.Submitted() {
				a.submitSearch()
			}
		})
		if a.sample {
			ui.Row(c).Padding(0, 14, 8, 14).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icon("sparkles")).Size(14, 14).TextColor(k.accent)
				ui.Text(c, "Sample site").FontSize(12).FontWeight(600).TextColor(k.text)
				ui.Text(c, "Mira Chen, on data that stays on this computer. Connect your Jira when you want the real one.").FontSize(12).TextColor(k.textMuted).Shrink(1)
				if ui.Button(c, "Connect").Clicked() {
					a.openSettings()
				}
			})
		}
		if a.dbNotice != "" {
			ui.Text(c, a.dbNotice).FontSize(12).TextColor(k.warn).Padding(0, 14, 8, 14)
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
	if t := a.tab(); t != nil {
		a.prepareDrafts()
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
				a.listPage(c, k, r, "Your work", "Issues assigned to you that are still open.", "assignee = currentUser() AND resolution = Unresolved ORDER BY updated DESC", "/work")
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
				a.listPage(c, k, r, name, "Newest issues in "+r.Param("pkey")+".", "project = "+r.Param("pkey")+" ORDER BY updated DESC", "/project/"+r.Param("pkey"))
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
