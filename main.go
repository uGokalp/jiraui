// Kite is a native Jira Data Center client. It shows the last copy of a
// page at once and refreshes it behind that, because the site is usually
// slow and the page usually has not changed.
package main

import (
	"context"
	"log"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"

	"kite/internal/skill"
)

func main() {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	a := newApp(dir)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.OnSecondInstance(func([]string, string) {
		if a.win != nil {
			a.win.Restore()
			a.win.Focus()
		}
	})
	mygo.Use(native.Plugin)
	a.updatesOn = true
	mygo.App.SetMenu(a.menu())
	go skill.Refresh(skill.Roots())
	mygo.App.WhenReady(func() {
		updater.OnChange(func() {
			a.updateVersion = updater.AvailableVersion()
			if a.win != nil {
				a.win.Invalidate()
			}
		})
		a.open()
	})
	mygo.App.OnActivate(func(hasVisible bool) {
		if !hasVisible && a.win == nil {
			a.open()
		}
	})
	mygo.App.OnWindowAllClosed(func() {
		if runtime.GOOS != "darwin" {
			mygo.App.Quit()
		}
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.saveNow()
		a.cancel()
		if a.shelf != nil {
			a.shelf.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = a.shelf.Settle(ctx)
			cancel()
		}
		if a.db != nil {
			_ = a.db.Close()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *App) open() {
	if a.shelf == nil {
		a.load()
	}
	opts := mygo.WindowOptions{
		Title:                "Kite",
		Width:                1180,
		Height:               760,
		MinWidth:             860,
		MinHeight:            560,
		StateKey:             "main",
		TitleBarStyle:        mygo.TitleBarHidden,
		TrafficLightPosition: &mygo.Point{X: 16, Y: 16},
		BackgroundColor:      "light-dark(#ececef, #1c1c1e)",
		Vibrancy:             mygo.VibrancySidebar,
		Content:              ui.View(a.view),
	}
	if ownControls {
		opts.TitleBarStyle = mygo.TitleBarDefault
		opts.Frameless = true
	}
	a.win = mygo.NewWindow(opts)
	a.win.OnClosed(func() {
		a.saveNow()
		a.win = nil
	})
}
