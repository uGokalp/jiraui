package main

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"kite/internal/jira"
	"kite/internal/shelf"
)

func (a *App) boardPage(c *ui.Context, k *colors, r *ui.Route) {
	id, _ := strconv.Atoi(r.Param("id"))
	force := a.refreshPage
	a.refreshPage = false
	sprints, e := a.sprints(id, force)
	name := a.names["board:"+strconv.Itoa(id)]
	if name == "" {
		name = "Board"
	}
	r.Title(name)
	a.freshBar(c, k, e)
	ui.Column(c).Padding(16, 20, 0, 20).Gap(4).Children(func() {
		ui.Text(c, name).FontSize(20).FontWeight(680).TextColor(k.text)
		ui.Text(c, "Sprints on this board. The active one is the board you usually want.").FontSize(13).TextColor(k.textMuted)
	})
	if len(sprints) == 0 && e.Refreshing {
		skeletons(c, k, 4)
		return
	}
	if len(sprints) == 0 && e.Err != nil {
		a.errorState(c, k, e.Err)
		return
	}
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(8, 12, 20, 12).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			for _, s := range sprints {
				a.sprintRow(c, k, s)
			}
		})
	})
}

func (a *App) sprintRow(c *ui.Context, k *colors, s jira.Sprint) {
	row := ui.Row(c.Key(s.ID)).Padding(12, 14).Gap(12).Radius(12).AlignItems(ui.Center).
		Background(k.card).Border(1, k.cardBorder).Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(k.card.Alpha(1))
		row.Border(1, k.accent.Alpha(0.45))
	}
	row.Transition(ui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})
	if row.Clicked() {
		if t := a.tab(); t != nil {
			t.Router.Push("/sprint/" + strconv.Itoa(s.ID))
			a.save()
		}
	}
	row.Children(func() {
		ui.Icon(c, icon("kanban")).Size(16, 16).TextColor(k.accent)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, s.Name).FontSize(14).FontWeight(640).TextColor(k.text)
			if s.Goal != "" {
				ui.Text(c, s.Goal).FontSize(12).TextColor(k.textMuted).SingleLine().Ellipsis("…")
			}
		})
		fg, bg := statusColors(k, sprintCategory(s.State), s.State)
		lozenge(c, sprintLabel(s.State), fg, bg)
	})
}

func sprintCategory(state string) string {
	switch state {
	case "active":
		return "indeterminate"
	case "closed":
		return "done"
	default:
		return "new"
	}
}

func sprintLabel(state string) string {
	switch state {
	case "active":
		return "Active"
	case "closed":
		return "Closed"
	case "future":
		return "Future"
	default:
		return state
	}
}

func (a *App) sprintPage(c *ui.Context, k *colors, r *ui.Route) {
	id, _ := strconv.Atoi(r.Param("id"))
	force := a.refreshPage
	a.refreshPage = false
	// Warm the sprint list so the title and goal are on hand. The board id
	// is unknown until a board fetch has run; the sidebar already asks for it.
	cb, _ := a.boardsCached(false)
	for i, bid := range cb.ids {
		if a.boardFollowed(bid) {
			a.sprintsByKey(bid, cb.sprintKeys[i], force)
		}
	}
	a.mySprintsCached(force)
	a.sprintMetaCached(id, force)
	info := a.sprintInfo[id]
	name := info.name
	if name == "" {
		name = a.names["sprint:"+strconv.Itoa(id)]
	}
	if name == "" {
		name = "Sprint"
	}
	r.Title(name)
	goal, state := info.goal, info.state
	cs, e := a.loadSprintCached(id, 1, force)
	a.freshBar(c, k, e)
	if goal != "" || state != "" {
		ui.Row(c).Padding(12, 16, 4, 16).Gap(8).AlignItems(ui.Center).Children(func() {
			if state != "" {
				fg, bg := statusColors(k, sprintCategory(state), state)
				lozenge(c, sprintLabel(state), fg, bg)
			}
			if goal != "" {
				ui.Text(c, goal).FontSize(13).TextColor(k.textMuted).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
			}
		})
	}
	if len(cs.page.Issues) == 0 && e.Refreshing {
		skeletons(c, k, 4)
		return
	}
	if len(cs.page.Issues) == 0 && e.Err != nil {
		a.errorState(c, k, e.Err)
		return
	}
	a.boardColumns(c, k, cs.cols)
}

func (a *App) knownBoards() []int {
	cb, _ := a.boardsCached(false)
	return cb.ids
}

func (a *App) sprintMeta(id int) (goal, state string) {
	info := a.sprintInfo[id]
	return info.goal, info.state
}

func (a *App) board(c *ui.Context, k *colors, issues []jira.Issue) {
	a.boardColumns(c, k, groupIssues(issues))
}

func (a *App) boardColumns(c *ui.Context, k *colors, cols []column) {
	// Stretch the columns to the viewport. A horizontal scroll centers a
	// child that is taller than it, which hid the column titles above the
	// window and left the cards with nothing to scroll.
	const padX, gapX = 12, 8
	scroll := ui.ScrollHorizontal(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Padding(8, padX, 16, padX).Gap(gapX)
	width := float32(boardColumnWidth)
	if n := float32(len(cols)); n > 0 {
		if avail := scroll.Bounds().W - 2*padX - gapX*(n-1); avail > 0 {
			width = max(avail/n, boardColumnMin)
		}
	}
	scroll.Children(func() {
		for _, col := range cols {
			a.column(c, k, col.name, col.category, col.issues, width)
		}
	})
}

type column struct {
	name, category string
	issues         []jira.Issue
}

const (
	boardColumnMin   = 220
	boardColumnWidth = 272
)

var boardColumnOrder = [...]string{"To Do", "In Progress", "In Review", "Done"}

func groupIssues(issues []jira.Issue) []column {
	if len(issues) == 0 {
		return nil
	}
	counts := make(map[string]int, 6)
	extra := make([]string, 0, 4)
	for i := range issues {
		name := issues[i].Status
		if name == "" {
			name = "No status"
		}
		if _, ok := counts[name]; !ok {
			if name != "To Do" && name != "In Progress" && name != "In Review" && name != "Done" {
				extra = append(extra, name)
			}
		}
		counts[name]++
	}
	cols := make([]column, 0, len(counts))
	idx := make(map[string]int, len(counts))
	for _, n := range boardColumnOrder {
		if cnt := counts[n]; cnt > 0 {
			idx[n] = len(cols)
			cols = append(cols, column{name: n, issues: make([]jira.Issue, 0, cnt)})
		}
	}
	for _, n := range extra {
		idx[n] = len(cols)
		cols = append(cols, column{name: n, issues: make([]jira.Issue, 0, counts[n])})
	}
	for i := range issues {
		iss := issues[i]
		name := iss.Status
		if name == "" {
			name = "No status"
		}
		col := &cols[idx[name]]
		col.issues = append(col.issues, iss)
		col.category = iss.StatusCategory
	}
	return cols
}

func (a *App) column(c *ui.Context, k *colors, name, category string, issues []jira.Issue, width float32) {
	col := ui.Column(c.Key(name)).Width(width).Shrink(0).MinHeight(0).Radius(12).Background(k.well).Padding(8)
	fg, _ := statusColors(k, category, name)
	col.Children(func() {
		ui.Row(c).Padding(2, 6, 8, 6).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(7, 7).Radius(4).Background(fg)
			ui.Text(c, name).FontSize(12).FontWeight(650).TextColor(k.text)
			ui.Text(c, strconv.Itoa(len(issues))).FontSize(12).TextColor(k.textFaint)
		})
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Gap(8).Children(func() {
				if len(issues) == 0 {
					ui.Text(c, "Nothing here").FontSize(12).TextColor(k.textFaint).Padding(8, 6)
				}
				for i := range issues {
					a.issueCard(c, k, issues[i])
				}
			})
		})
	})
}

func (a *App) issueCard(c *ui.Context, k *colors, iss jira.Issue) {
	card := ui.Column(c.Key(iss.Key)).Padding(10, 12).Gap(6).Radius(10).Background(k.card).Cursor(ui.CursorPointer)
	if card.Hovered() {
		card.Shadow(0, 6, 16, -4, ui.RGBA(0, 0, 0, 0.18))
	} else {
		card.Shadow(0, 1, 2, 0, k.shadow)
	}
	if card.Clicked() {
		a.openIssue(iss.Key, card.ClickModifiers()&(ui.Cmd|ui.Ctrl) != 0)
	}
	card.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, typeIcon(iss.Type)).Size(13, 13).TextColor(typeColor(k, iss.Type))
			ui.Text(c, iss.Key).FontSize(11).FontWeight(650).TextColor(k.textMuted)
			ui.Spacer(c)
			if iss.Priority != "" {
				ui.Icon(c, priorityIcon(iss.Priority)).Size(13, 13).TextColor(priorityColor(k, iss.Priority))
			}
		})
		ui.Text(c, iss.Summary).FontSize(13).FontWeight(550).TextColor(k.text).Lines(1, 3)
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			ui.Avatar(c, assigneeLabel(iss), a.avatar(iss.AssigneeAvatar))
		})
	})
}

// sprintMetaCached reads a sprint's own name, state and goal, for a sprint
// whose board Kite does not ask about.
func (a *App) sprintMetaCached(id int, force bool) {
	key := "sprint:" + strconv.Itoa(id) + ":meta"
	e, ok := a.fastRead(key, freshMeta, force)
	if !ok {
		c := a.client
		e = a.read(key, freshMeta, false, force, func(ctx context.Context, etag string) (shelf.Result, error) {
			s, et, notMod, err := c.Sprint(ctx, id, etag)
			if err != nil {
				return shelf.Result{}, err
			}
			if notMod {
				return shelf.Result{NotModified: true, ETag: et}, nil
			}
			b, err := json.Marshal(s)
			return shelf.Result{Body: b, ETag: et}, err
		})
	}
	if len(e.Body) == 0 {
		return
	}
	if d, ok := a.decoded[key]; ok && d.rev == e.Rev && e.Rev > 0 {
		return
	}
	var s jira.Sprint
	if json.Unmarshal(e.Body, &s) != nil || s.ID == 0 {
		return
	}
	a.names["sprint:"+strconv.Itoa(s.ID)] = s.Name
	a.sprintInfo[s.ID] = sprintMetaInfo{name: s.Name, goal: s.Goal, state: s.State}
	if e.Rev > 0 {
		a.decoded[key] = decodedEntry{rev: e.Rev, val: s}
	}
}
