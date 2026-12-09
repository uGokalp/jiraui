package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func texts(tt *ui.Tester) string { return strings.Join(tt.Texts(), "\n") }

func TestTabsSwitchAndClose(t *testing.T) {
	a := newTestApp(t)
	a.addTab("/issue/PLAT-128")
	tt := ui.NewTester(a.view, 1280, 800)
	show(t, tt, a)
	if !tt.HasText("Pay invoice export stalls on large ledgers") || !tt.HasText("Details") {
		t.Fatalf("second tab should show the issue\n%s", texts(tt))
	}
	tab := tabButton(t, tt, "Your work")
	tt.ClickAt(ui.Point{X: tab.X + tab.W/2, Y: tab.Y + tab.H/2})
	show(t, tt, a)
	if a.active != 0 || !tt.HasText("Open issues assigned to you.") {
		t.Fatalf("first tab did not come back: active %d\n%s", a.active, texts(tt))
	}
	tt.Key(ui.Cmd, ui.KeyW)
	show(t, tt, a)
	if len(a.tabs) != 1 || !tt.HasText("Details") {
		t.Fatalf("closing the tab left %d tabs\n%s", len(a.tabs), texts(tt))
	}
}

func TestPaletteMovesWithArrows(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Type("new tab")
	// Searching Jira comes first, then New Tab, the last item: Down stops
	// there, and Up goes back.
	for range 3 {
		tt.Key(0, ui.KeyDown)
	}
	if a.paletteSel.Peek() != 1 {
		t.Fatalf("down chose %d", a.paletteSel.Peek())
	}
	tt.Key(0, ui.KeyUp)
	if a.paletteSel.Peek() != 0 {
		t.Fatalf("up chose %d", a.paletteSel.Peek())
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	show(t, tt, a)
	if a.paletteOpen.Peek() || len(a.tabs) != 2 {
		t.Fatalf("New Tab did not run: open %v, %d tabs, at %q", a.paletteOpen.Peek(), len(a.tabs), a.tab().Router.Location())
	}
}

func TestSearchFieldOpensResults(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("ledger")
	tt.Key(0, ui.KeyEnter)
	show(t, tt, a)
	if got := a.tab().Router.Location(); got != "/search?q=ledger" {
		t.Fatalf("search went to %q", got)
	}
	if !tt.HasText("Matching summary, description and key.") {
		t.Fatalf("no results page\n%s", texts(tt))
	}
	if err := tt.Click("Clear search"); err != nil {
		t.Fatal(err)
	}
	if a.searchText.Peek() != "" {
		t.Fatalf("search kept %q", a.searchText.Peek())
	}
}

func TestRowMenuOpensInNewTab(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	if err := tt.RightClick("Tax lines double on credit notes"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Open in New Tab"); err != nil {
		t.Fatalf("%v: menu %v", err, tt.Menu())
	}
	show(t, tt, a)
	if len(a.tabs) != 2 || !strings.HasSuffix(a.tab().Router.Location(), "BILL-20") {
		t.Fatalf("%d tabs, at %q", len(a.tabs), a.tab().Router.Location())
	}
	if !tt.HasText("BILL-20") {
		t.Fatalf("no tab for the issue\n%s", texts(tt))
	}
}

func TestSelectedRowFollowsTheOpenIssue(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	if err := tt.Click("Tax lines double on credit notes"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	if a.tab().issue != "BILL-20" {
		t.Fatalf("selected %q", a.tab().issue)
	}
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("Tax lines double on credit notes") {
		t.Fatalf("list gone after back\n%s", texts(tt))
	}
}

func TestSettingsSwitchesSignIn(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 1000)
	show(t, tt, a)
	if err := tt.Click("Mira Chen"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	if !tt.HasText("Personal access token") || slices.Contains(tt.Texts(), "Username") {
		t.Fatalf("token form\n%s", texts(tt))
	}
	if err := tt.Click("Username and password"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tt.Texts(), "Username") || !slices.Contains(tt.Texts(), "Password") {
		t.Fatalf("password form\n%s", texts(tt))
	}
	before := a.draftLanes
	if err := tt.Click("More requests"); err != nil {
		t.Fatal(err)
	}
	if a.draftLanes != before+1 || !tt.HasText(fmtInt(before+1)) {
		t.Fatalf("lanes %d → %d", before, a.draftLanes)
	}
}

func TestSidebarHidesAndComesBack(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	tt.Key(ui.Cmd, ui.KeyBackslash)
	show(t, tt, a)
	if !a.sideHidden || tt.HasText("Platform Core") {
		t.Fatalf("sidebar still shows\n%s", texts(tt))
	}
	if err := tt.Click("Show Sidebar"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	if a.sideHidden || !tt.HasText("Platform Core") {
		t.Fatalf("sidebar did not come back\n%s", texts(tt))
	}
}

func TestHideFieldFromItsRow(t *testing.T) {
	a := newTestApp(t)
	a.addTab("/issue/PLAT-128")
	tt := ui.NewTester(a.view, 1280, 1600)
	show(t, tt, a)
	if err := tt.Hover("Story points"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Hide Story points"); err != nil {
		t.Fatalf("%v\n%s", err, texts(tt))
	}
	show(t, tt, a)
	if !slices.Contains(a.hiddenFields, "Story points") || slices.Contains(tt.Texts(), "Story points") || !tt.HasText("1 hidden") {
		t.Fatalf("field still shows\n%s", texts(tt))
	}
	if err := tt.Click("Planning"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(a.folded, "Planning") || tt.HasText("Sprint") {
		t.Fatalf("card did not fold\n%s", texts(tt))
	}
}
