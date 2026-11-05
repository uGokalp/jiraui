package main

import (
	"context"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"kite/internal/jira"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	a := newApp(t.TempDir())
	a.useSample()
	a.addTab("/work")
	return a
}

func show(t *testing.T, tt *ui.Tester, a *App) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.shelf.Settle(ctx); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

func TestWorkListOpensIssueFromCache(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	if !tt.HasText("Pay invoice export stalls on large ledgers") {
		t.Fatalf("missing hero\n%s", strings.Join(tt.Texts(), "\n"))
	}
	if err := tt.Click("Pay invoice export stalls on large ledgers"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	if !tt.HasText("October ledger") {
		t.Fatalf("detail did not open\n%s", strings.Join(tt.Texts(), "\n"))
	}
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Your work") {
		t.Fatal(tt.Texts())
	}
}

func TestProjectPagination(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	if err := tt.Click("Platform Core"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	if tt.HasText("Zeta export checksum mismatch") {
		t.Fatal("page 2 issue is on page 1")
	}
	if err := tt.Click("Next page"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	if !tt.HasText("Zeta export checksum mismatch") {
		t.Fatalf("page 2\n%s", strings.Join(tt.Texts(), "\n"))
	}
	if err := tt.Click("Previous page"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	if !tt.HasText("Pay invoice export stalls on large ledgers") {
		t.Fatal("back to page 1 lost the newest issue")
	}
}

func TestRefreshKeepsThePage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	hold := make(chan struct{})
	a.client.SampleRT.Hold(hold)
	if err := tt.Click("Refresh"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Pay invoice export stalls on large ledgers") {
		t.Fatal("refresh cleared the list")
	}
	if !tt.HasText("Updating") {
		t.Fatalf("no updating label\n%s", strings.Join(tt.Texts(), "\n"))
	}
	close(hold)
	show(t, tt, a)
	if !tt.HasText("Pay invoice export stalls on large ledgers") {
		t.Fatal(tt.Texts())
	}
}

func TestCommandPaletteFindsCachedIssue(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Type("invoice")
	if !tt.HasText("PLAT-128") {
		t.Fatalf("palette\n%s", strings.Join(tt.Texts(), "\n"))
	}
	tt.Key(0, ui.KeyEnter)
	show(t, tt, a)
	if !tt.HasText("October ledger") {
		t.Fatalf("palette did not open the issue\n%s", strings.Join(tt.Texts(), "\n"))
	}
}

func TestSprintBoardShowsColumns(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1280, 800)
	show(t, tt, a)
	if err := tt.Click("Platform 42"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	tt.Advance(time.Second)
	if !tt.HasText("To Do") || !tt.HasText("Empty sprint should explain itself") {
		t.Fatalf("board\n%s", strings.Join(tt.Texts(), "\n"))
	}
}

func TestScreenshots(t *testing.T) {
	if os.Getenv("KITE_SHOT") == "" {
		t.Skip()
	}
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1280, 800)
	show(t, tt, a)
	tt.Advance(time.Second)
	saveShot(t, tt, "/tmp/kite-work.png")
	if err := tt.Click("Platform 42"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	tt.Advance(time.Second)
	saveShot(t, tt, "/tmp/kite-sprint.png")
	if err := tt.Click("Pay invoice export stalls on large ledgers"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	tt.Advance(time.Second)
	saveShot(t, tt, "/tmp/kite-issue.png")
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Advance(300 * time.Millisecond)
	saveShot(t, tt, "/tmp/kite-palette.png")
}

func saveShot(t *testing.T, tt *ui.Tester, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestListReadsTheIndexWhileJiraIsStuck(t *testing.T) {
	a := newTestApp(t)
	a.cat.Upsert([]jira.Issue{{
		Key: "PLAT-9", Summary: "Indexed before the network", Status: "To Do", StatusCategory: "new",
		Assignee: "mchen", ProjectKey: "PLAT",
	}})
	hold := make(chan struct{})
	a.client.SampleRT.Hold(hold)
	tt := ui.NewTester(a.view, 1200, 800)
	if !tt.HasText("Indexed before the network") {
		t.Fatalf("index did not paint\n%s", strings.Join(tt.Texts(), "\n"))
	}
	close(hold)
	show(t, tt, a)
	if !tt.HasText("Pay invoice export stalls on large ledgers") {
		t.Fatal("server page did not replace the index")
	}
}

func TestSprintColumnsStayOnScreen(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1280, 800)
	show(t, tt, a)
	if err := tt.Click("Platform 42"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	tt.Advance(time.Second)
	header, ok := tt.Find("To Do")
	if !ok || header.Y < 0 {
		t.Fatalf("column header %+v", header)
	}
	card, ok := tt.Find("PLAT-131")
	if !ok || card.Y < header.Y {
		t.Fatalf("first card %+v header %+v", card, header)
	}
}

func TestNewTabCanGoBack(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	if err := tt.ClickWith(ui.Ctrl, "Pay invoice export stalls on large ledgers"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	tt.Advance(time.Second)
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Open issues assigned to you.") {
		t.Fatalf("back from a new tab\n%s", strings.Join(tt.Texts(), "\n"))
	}
}

func TestSettingsKeepsADraft(t *testing.T) {
	a := newTestApp(t)
	a.drafting = true
	a.draftURL = "https://jira.example.com/browse/PLAT-1"
	a.draftSecret = "token"
	a.openSettings()
	if a.draftURL != "https://jira.example.com/browse/PLAT-1" || a.draftSecret != "token" {
		t.Fatalf("draft reset to %q %q", a.draftURL, a.draftSecret)
	}
}

func TestNewTab(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	if err := tt.Click("New Tab"); err != nil {
		t.Fatal(err)
	}
	if len(a.tabs) != 2 {
		t.Fatalf("tabs %d", len(a.tabs))
	}
}
