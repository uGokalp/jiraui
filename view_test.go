package main

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"slices"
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
	a.changed()
	tt.Frame()
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("signals read once where they change: %v", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Fatalf("effects that never run again: %v", e)
	}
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
	tt.Key(ui.Cmd, ui.KeyK)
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

func TestManyTabsFit(t *testing.T) {
	a := newTestApp(t)
	for _, path := range []string{"/issue/PLAT-128", "/issue/BILL-20", "/issue/PLAT-136", "/issue/PLAT-151"} {
		a.addTab(path)
	}
	tt := ui.NewTester(a.view, 1100, 280)
	show(t, tt, a)
	for _, title := range []string{"Your work", "PLAT-128", "BILL-20", "PLAT-136", "PLAT-151"} {
		if !tt.HasText(title) {
			t.Fatalf("tab %q missing\n%s", title, strings.Join(tt.Texts(), "\n"))
		}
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
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Advance(300 * time.Millisecond)
	saveShot(t, tt, "/tmp/kite-palette.png")
	tt.Key(0, ui.KeyEscape)

	wide := ui.NewTester(a.view, 1920, 1080)
	show(t, wide, a)
	wide.Advance(time.Second)
	saveShot(t, wide, "/tmp/kite-issue-wide.png")
	hold := make(chan struct{})
	a.client.SampleRT.Hold(hold)
	defer close(hold)
	a.tab().Router.Push("/work")
	cmdRefresh.Run(a)
	a.changed()
	wide.Advance(200 * time.Millisecond)
	saveShot(t, wide, "/tmp/kite-updating.png")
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
	tt.HoldModifiers(ui.Ctrl)
	if err := tt.Click("Pay invoice export stalls on large ledgers"); err != nil {
		t.Fatal(err)
	}
	tt.HoldModifiers(0)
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
	a.draftURL.Set("https://jira.example.com/browse/PLAT-1")
	a.draftSecret.Set("token")
	a.openSettings()
	if a.draftURL.Peek() != "https://jira.example.com/browse/PLAT-1" || a.draftSecret.Peek() != "token" {
		t.Fatalf("draft reset to %q %q", a.draftURL.Peek(), a.draftSecret.Peek())
	}
}

func TestChromeLinesUp(t *testing.T) {
	a := newTestApp(t)
	const winH = 800
	tt := ui.NewTester(a.view, 1280, winH)
	tt.SetDark(true)
	tt.SetTitleBar(ui.TitleBar{Height: 46, Left: 78, Bottom: 30})
	show(t, tt, a)

	back, ok := tt.Find("Back")
	if !ok {
		t.Fatal("no back button")
	}
	if back.X < 78 {
		t.Fatalf("back sits under the traffic lights: %+v", back)
	}
	if back.X+back.W > a.sideW+1 {
		t.Fatalf("back is in the tab strip: %+v sidebar %v", back, a.sideW)
	}
	fwd, ok := tt.Find("Forward")
	if !ok || fwd.X < back.X || fwd.X+fwd.W > a.sideW+1 {
		t.Fatalf("forward %+v", fwd)
	}

	tab := buttonNamed(t, tt, "Your work", a.sideW)
	if tab.H < tabH-3 {
		t.Fatalf("tab bounds %+v", tab)
	}
	if tab.X < a.sideW+cardRadius-2 || tab.X > a.sideW+cardRadius+48 {
		t.Fatalf("tab should start at the card corner, got %+v", tab)
	}
	// Title bar in this test: height 46, lights end at 30, so their center is 23.
	if d := center(back) - 23; d < -2 || d > 2 {
		t.Fatalf("back %+v is not centered on the traffic lights", back)
	}
	if d := center(fwd) - center(back); d < -1 || d > 1 {
		t.Fatalf("forward %+v is not level with back %+v", fwd, back)
	}
	search, ok := tt.AccessByRole(ui.RoleSearch, "")
	if !ok {
		t.Fatal("no search field")
	}
	if d := center(search.Bounds) - center(back); d < -2 || d > 2 {
		t.Fatalf("search %+v is not on the traffic-light line with back %+v", search.Bounds, back)
	}
	// The card starts 2px into the chrome. The toolbar has to clear that.
	if bottom := search.Bounds.Y + search.Bounds.H; bottom > chromeH-2-8 {
		t.Fatalf("toolbar sits on the card: search %+v", search.Bounds)
	}

	account, ok := tt.AccessNamed("Mira Chen")
	if !ok {
		t.Fatal("no account row")
	}
	// The row is the button. Its text is inside it and is also named
	// Mira Chen, so take the taller box.
	if account.Bounds.H < footerH-1 {
		for _, info := range tt.AccessAll() {
			if info.Name == "Mira Chen" && info.Bounds.H > account.Bounds.H {
				account = info
			}
		}
	}
	bottom := float32(winH) - cardGap
	if d := (account.Bounds.Y + account.Bounds.H) - bottom; d < -1 || d > 1 {
		t.Fatalf("account bottom %v, card bottom %v", account.Bounds.Y+account.Bounds.H, bottom)
	}
	if d := (account.Bounds.X + account.Bounds.W) - a.sideW; d < -1 || d > 1 {
		t.Fatalf("account right %v, sidebar %v", account.Bounds.X+account.Bounds.W, a.sideW)
	}
	pager, ok := tt.Find("1–8 of 8")
	if !ok {
		t.Fatalf("pager\n%s", strings.Join(tt.Texts(), "\n"))
	}
	if d := center(pager) - (account.Bounds.Y + account.Bounds.H/2); d < -6 || d > 6 {
		t.Fatalf("pager %+v account %+v", pager, account.Bounds)
	}

	plat, ok := tt.Find("Pay invoice export stalls on large ledgers")
	bill, ok2 := tt.Find("Tax lines double on credit notes")
	if !ok || !ok2 || plat.X != bill.X {
		t.Fatalf("summaries do not share a column: %+v %+v", plat, bill)
	}

	a.addTab("/issue/PLAT-128")
	a.changed()
	tt.Frame()
	work := tabButton(t, tt, "Your work")
	plat = tabButton(t, tt, "PLAT-128 Pay invoice export stalls on large ledgers")
	if d := center(work) - center(plat); d < -4 || d > 4 {
		t.Fatalf("tab titles are not on one line: %+v %+v", work, plat)
	}
	if gap := plat.X - (work.X + work.W); gap < 0 || gap > 64 {
		t.Fatalf("tabs left a hole: work %+v plat %+v gap %v", work, plat, gap)
	}

	a.sideHidden = true
	a.changed()
	tt.Frame()
	tt.Advance(sideSlideTime + 50*time.Millisecond)
	tt.Frame()
	toggle, ok := tt.Find("Show Sidebar")
	if !ok || toggle.X < 78-1 {
		t.Fatalf("collapsed sidebar toggle %+v", toggle)
	}
	if toggle.X > 78+16 {
		t.Fatalf("collapsed sidebar toggle is further right than the lights need: %+v", toggle)
	}
	back, ok = tt.Find("Back")
	if !ok || back.X < toggle.X+toggle.W {
		t.Fatalf("collapsed back %+v should follow the toggle %+v", back, toggle)
	}
}

func buttonNamed(t *testing.T, tt *ui.Tester, name string, side float32) ui.Rect {
	t.Helper()
	r := tabButton(t, tt, name)
	if r.X < side {
		t.Fatalf("%q tab is in the sidebar: %+v", name, r)
	}
	return r
}

func tabButton(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	var found ui.Rect
	for _, info := range tt.AccessAll() {
		if (info.Role != ui.RoleButton && info.Role != ui.RoleTab) || info.Name != name {
			continue
		}
		if info.Bounds.H > 48 || info.Bounds.H < 20 || info.Bounds.Y > chromeH {
			continue
		}
		if found.H == 0 || info.Bounds.X < found.X {
			found = info.Bounds
		}
	}
	if found.H == 0 {
		t.Fatalf("no %q tab", name)
	}
	return found
}

func center(r ui.Rect) float32 { return r.Y + r.H/2 }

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

func TestSidebarHidesChosenItems(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	for _, name := range []string{"Billing", "Billing November", "In review"} {
		if !tt.HasText(name) {
			t.Fatalf("%q missing before hiding\n%s", name, strings.Join(tt.Texts(), "\n"))
		}
	}
	a.setHidden(hiddenItems{Projects: []string{"BILL"}, Filters: []string{"2"}})
	show(t, tt, a)
	for _, name := range []string{"Billing", "In review"} {
		if slices.Contains(tt.Texts(), name) {
			t.Fatalf("%q still in the sidebar", name)
		}
	}
	if !tt.HasText("Billing November") {
		t.Fatal("a sprint of my own went missing with its project")
	}
	if !tt.HasText("Platform Core") || !tt.HasText("Platform 42") || !tt.HasText("Open bugs") {
		t.Fatalf("kept items went missing\n%s", strings.Join(tt.Texts(), "\n"))
	}
}

func TestIssueShowsDetailsAndActivity(t *testing.T) {
	a := newTestApp(t)
	a.addTab("/issue/PLAT-128")
	tt := ui.NewTester(a.view, 1280, 1400)
	show(t, tt, a)
	tt.Advance(time.Second)
	show(t, tt, a)
	for _, want := range []string{"Reporter", "Owen Blake", "Story points", "PLAT-100", "Platform 42", "Requirement Status", "NOK", "Components", "Exports, Workers", "Time tracking", "Activity", "Linked issues", "is blocked by", "Steps to reproduce"} {
		if !tt.HasText(want) {
			t.Fatalf("%q missing\n%s", want, strings.Join(tt.Texts(), "\n"))
		}
	}
	if tt.HasText("h3. Steps to reproduce") || tt.HasText("{code:go}") {
		t.Fatal("wiki markup shown raw")
	}
}

func TestIssueKeyInDescriptionOpensIssue(t *testing.T) {
	a := newTestApp(t)
	a.addTab("/issue/PLAT-128")
	tt := ui.NewTester(a.view, 1280, 1600)
	show(t, tt, a)
	tt.Advance(time.Second)
	show(t, tt, a)
	if !tt.HasText("Export runbook") || !tt.HasText("Web links") {
		t.Fatalf("web links missing\n%s", strings.Join(tt.Texts(), "\n"))
	}
	a.followLink("/issue/PLAT-131")
	show(t, tt, a)
	if got := a.tab().Router.Location(); !strings.HasSuffix(got, "PLAT-131") {
		t.Fatalf("link went to %q", got)
	}
}

func TestHiddenFieldStaysHidden(t *testing.T) {
	a := newTestApp(t)
	a.addTab("/issue/PLAT-128")
	tt := ui.NewTester(a.view, 1280, 1600)
	show(t, tt, a)
	tt.Advance(time.Second)
	show(t, tt, a)
	if !tt.HasText("Team") {
		t.Fatal("no Team field")
	}
	a.hiddenFields = toggled(a.hiddenFields, "Team", true)
	a.folded = toggled(a.folded, "Dates", true)
	show(t, tt, a)
	if slices.Contains(tt.Texts(), "Team") || tt.HasText("Due") || !tt.HasText("1 hidden") {
		t.Fatalf("hidden field or folded card still shows\n%s", strings.Join(tt.Texts(), "\n"))
	}
	var s settings
	if err := json.Unmarshal(a.marshalSettings(), &s); err != nil || !slices.Contains(s.HiddenFields, "Team") || !slices.Contains(s.Folded, "Dates") {
		t.Fatalf("not saved: %+v %v", s, err)
	}
}

func TestProjectQuickFilters(t *testing.T) {
	a := newTestApp(t)
	a.addTab("/project/PLAT")
	tt := ui.NewTester(a.view, 1280, 1400)
	show(t, tt, a)
	if !tt.HasText("Avatar initials collide for similar names") {
		t.Fatalf("project list\n%s", strings.Join(tt.Texts(), "\n"))
	}
	if err := tt.Click("Assigned to me"); err != nil {
		t.Fatal(err)
	}
	show(t, tt, a)
	if tt.HasText("Avatar initials collide for similar names") || !tt.HasText("Webhook retries drop the third attempt") {
		t.Fatalf("filter did not apply\n%s", strings.Join(tt.Texts(), "\n"))
	}
	if !slices.Contains(a.projectFilters["PLAT"].Quick, "mine") {
		t.Fatal("filter not remembered")
	}
}

func TestAvatarsDownloadOnceAndSkipStockPictures(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	show(t, tt, a)
	owen := "https://jira.kite.test/secure/useravatar?ownerId=oblake"
	if a.avatar(owen) != nil {
		t.Fatal("picture before it downloaded")
	}
	show(t, tt, a)
	bm := a.avatar(owen)
	if bm == nil {
		t.Fatal("no picture after download")
	}
	if w, _ := bm.Size(); w == 0 {
		t.Fatal("empty picture")
	}
	if a.avatar(owen) != bm {
		t.Fatal("picture decoded again")
	}
	if a.avatar("https://jira.kite.test/secure/useravatar?avatarId=10122") != nil {
		t.Fatal("stock picture used instead of initials")
	}
}

func TestSprintShowsGoalWithoutFollowingItsBoard(t *testing.T) {
	a := newTestApp(t)
	a.addTab("/sprint/42")
	tt := ui.NewTester(a.view, 1280, 800)
	show(t, tt, a)
	show(t, tt, a)
	if !tt.HasText("Ship the ledger export without the blank screen.") {
		t.Fatalf("no goal\n%s", strings.Join(tt.Texts(), "\n"))
	}
}
