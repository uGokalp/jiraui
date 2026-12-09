package main

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
)

type command struct {
	Title string
	Accel string
	Keys  string
	Run   func(*App)
}

var (
	cmdPalette = command{Title: "Command Palette", Accel: "CmdOrCtrl+K", Keys: "⌘K", Run: func(a *App) { a.openPalette() }}
	cmdNewTab  = command{Title: "New Tab", Accel: "CmdOrCtrl+T", Keys: "⌘T", Run: func(a *App) {
		path := "/work"
		if t := a.tab(); t != nil {
			path = t.Router.Location()
		}
		a.addTab(path)
	}}
	cmdCloseTab = command{Title: "Close Tab", Accel: "CmdOrCtrl+W", Keys: "⌘W", Run: func(a *App) {
		if t := a.tab(); t != nil {
			a.closeTab(t)
		}
	}}
	cmdRefresh = command{Title: "Refresh", Accel: "CmdOrCtrl+R", Keys: "⌘R", Run: func(a *App) { a.refresh() }}
	cmdBack    = command{Title: "Back", Accel: "CmdOrCtrl+[", Keys: "⌘[", Run: func(a *App) {
		if t := a.tab(); t != nil {
			t.Router.Back()
		}
	}}
	cmdForward = command{Title: "Forward", Accel: "CmdOrCtrl+]", Keys: "⌘]", Run: func(a *App) {
		if t := a.tab(); t != nil {
			t.Router.Forward()
		}
	}}
	cmdSearch  = command{Title: "Search Issues", Accel: "CmdOrCtrl+F", Keys: "⌘F", Run: func(a *App) { a.search.Focus() }}
	cmdSidebar = command{Title: "Toggle Sidebar", Accel: "CmdOrCtrl+\\", Keys: "⌘\\", Run: func(a *App) {
		a.sideHidden = !a.sideHidden
		a.save()
	}}
	cmdSettings = command{Title: "Settings", Accel: "CmdOrCtrl+,", Keys: "⌘,", Run: func(a *App) { a.openSettings() }}
	cmdWork     = command{Title: "Your Work", Run: func(a *App) {
		if t := a.tab(); t != nil {
			t.Router.Push("/work")
		}
	}}
	cmdUpdates = command{Title: "Check for Updates…", Run: func(a *App) { updater.CheckForUpdates() }}
	cmdSlow    = command{Title: "Simulate a Slow Site", Run: func(a *App) { a.toggleSlow() }}
	cmdLight   = command{Title: "Appearance: Light", Run: func(a *App) { a.setAppearance("light") }}
	cmdDark    = command{Title: "Appearance: Dark", Run: func(a *App) { a.setAppearance("dark") }}
	cmdSystem  = command{Title: "Appearance: System", Run: func(a *App) { a.setAppearance("") }}
	cmdNext    = command{Title: "Next Tab", Accel: "CmdOrCtrl+Shift+]", Keys: "⇧⌘]", Run: func(a *App) { a.cycleTab(1) }}
	cmdPrev    = command{Title: "Previous Tab", Accel: "CmdOrCtrl+Shift+[", Keys: "⇧⌘[", Run: func(a *App) { a.cycleTab(-1) }}
)

var paletteCommands = []*command{
	&cmdNewTab, &cmdCloseTab, &cmdRefresh, &cmdBack, &cmdForward, &cmdSearch,
	&cmdSidebar, &cmdSettings, &cmdWork, &cmdSlow, &cmdLight, &cmdDark, &cmdSystem,
	&cmdNext, &cmdPrev, &cmdUpdates, &cmdInstallCLI,
}

func init() {
	if runtime.GOOS == "darwin" {
		return
	}
	// Palette badges use the same letters as the menu. macOS keeps the
	// command glyph; other systems spell the control key.
	for _, cmd := range append(append([]*command{}, paletteCommands...), &cmdPalette) {
		if cmd.Accel != "" {
			cmd.Keys = strings.ReplaceAll(cmd.Accel, "CmdOrCtrl", "Ctrl")
		}
	}
}

func (a *App) menu() *mygo.Menu {
	item := func(cmd *command) *mygo.MenuItem {
		return &mygo.MenuItem{Label: cmd.Title, Accelerator: cmd.Accel, Click: func(*mygo.MenuItem, *mygo.Window) {
			a.ui(func() { cmd.Run(a) })
		}}
	}
	tabs := []*mygo.MenuItem{item(&cmdNext), item(&cmdPrev), mygo.Separator()}
	for i := 1; i <= 9; i++ {
		n := i
		tabs = append(tabs, &mygo.MenuItem{
			Label: fmt.Sprintf("Show Tab %d", n), Accelerator: fmt.Sprintf("CmdOrCtrl+%d", n),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.ui(func() { a.showTab(n) }) },
		})
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Kite", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout}, item(&cmdUpdates), item(&cmdInstallCLI), mygo.Separator(),
			item(&cmdSettings), mygo.Separator(),
			{Role: mygo.RoleServices}, mygo.Separator(),
			{Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide}, mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Label: "File", Submenu: []*mygo.MenuItem{
			item(&cmdNewTab), item(&cmdCloseTab),
		}},
		{Label: "Edit", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleUndo}, {Role: mygo.RoleRedo}, mygo.Separator(),
			{Role: mygo.RoleCut}, {Role: mygo.RoleCopy}, {Role: mygo.RolePaste}, {Role: mygo.RoleSelectAll},
		}},
		{Label: "View", Submenu: []*mygo.MenuItem{
			item(&cmdPalette), item(&cmdSearch), item(&cmdRefresh), mygo.Separator(),
			item(&cmdSidebar),
			{Label: "Appearance", Submenu: []*mygo.MenuItem{item(&cmdSystem), item(&cmdLight), item(&cmdDark)}},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Label: "Go", Submenu: []*mygo.MenuItem{item(&cmdBack), item(&cmdForward), mygo.Separator(), item(&cmdWork)}},
		{Label: "Tabs", Submenu: tabs},
		{Role: mygo.RoleWindowMenu},
	})
}

// shortcuts runs the commands from the keyboard. Menus own these on a
// real Mac; the view also listens so a tester, and a window whose menu did
// not take the key, still runs them.
func (a *App) shortcuts() {
	mod := ui.Cmd
	if runtime.GOOS != "darwin" {
		mod = ui.Ctrl
	}
	bind := func(mods ui.Modifiers, key ui.Key, cmd *command) {
		ui.Shortcut(mods, key, func() {
			if a.paletteOpen.Peek() {
				return
			}
			cmd.Run(a)
			a.changed()
		})
	}
	ui.Shortcut(mod, ui.KeyK, func() {
		if a.paletteOpen.Peek() {
			a.paletteOpen.Set(false)
			return
		}
		a.openPalette()
	})
	bind(mod, ui.KeyT, &cmdNewTab)
	bind(mod, ui.KeyW, &cmdCloseTab)
	bind(mod, ui.KeyR, &cmdRefresh)
	bind(mod, ui.KeyF, &cmdSearch)
	bind(mod, ui.KeyBackslash, &cmdSidebar)
	bind(mod, ui.KeyComma, &cmdSettings)
	// Every way browsers switch tabs: Ctrl+Tab, which macOS may keep to
	// move the focus, Shift with the brackets, and Option with the arrows.
	next, prev := a.act(func() { a.cycleTab(1) }), a.act(func() { a.cycleTab(-1) })
	ui.Shortcut(ui.Ctrl, ui.KeyTab, next)
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab, prev)
	ui.Shortcut(mod|ui.Shift, ui.KeyBracketRight, next)
	ui.Shortcut(mod|ui.Shift, ui.KeyBracketLeft, prev)
	ui.Shortcut(mod|ui.Alt, ui.KeyRight, next)
	ui.Shortcut(mod|ui.Alt, ui.KeyLeft, prev)
	digits := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}
	for i, key := range digits {
		ui.Shortcut(mod, key, a.act(func() { a.showTab(i + 1) }))
	}
}
