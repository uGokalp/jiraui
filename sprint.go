package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"kite/internal/jira"
)

func (a *App) boardPage(c *ui.Context, k *colors, r *ui.Route) {
	id, _ := strconv.Atoi(r.Param("id"))
	force := a.refreshPage
	a.refreshPage = false
	sprints, e := a.sprints(id, force)
	name := a.names[fmt.Sprintf("board:%d", id)]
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
	a.boards(false)
	for _, b := range a.knownBoards() {
		a.sprints(b, force)
	}
	name := a.names[fmt.Sprintf("sprint:%d", id)]
	if name == "" {
		name = "Sprint"
	}
	r.Title(name)
	goal, state := a.sprintMeta(id)
	page, e := a.loadSprint(id, 1, force)
	a.freshBar(c, k, e)
	ui.Column(c).Padding(14, 16, 8, 16).Gap(2).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, name).FontSize(20).FontWeight(680).TextColor(k.text)
			if state != "" {
				fg, bg := statusColors(k, sprintCategory(state), state)
				lozenge(c, sprintLabel(state), fg, bg)
			}
		})
		if goal != "" {
			ui.Text(c, goal).FontSize(13).TextColor(k.textMuted)
		}
	})
	if len(page.Issues) == 0 && e.Refreshing {
		skeletons(c, k, 4)
		return
	}
	if len(page.Issues) == 0 && e.Err != nil {
		a.errorState(c, k, e.Err)
		return
	}
	a.board(c, k, page.Issues)
}

func (a *App) knownBoards() []int {
	if a.shelf == nil {
		return nil
	}
	e := a.shelf.Peek("boards")
	if len(e.Body) == 0 {
		return nil
	}
	var boards []jira.Board
	if err := json.Unmarshal(e.Body, &boards); err != nil {
		return nil
	}
	ids := make([]int, len(boards))
	for i, b := range boards {
		ids[i] = b.ID
	}
	return ids
}

func (a *App) sprintMeta(id int) (goal, state string) {
	for _, b := range a.knownBoards() {
		e := a.shelf.Peek(fmt.Sprintf("board:%d:sprints", b))
		var list []jira.Sprint
		if json.Unmarshal(e.Body, &list) != nil {
			continue
		}
		for _, s := range list {
			if s.ID == id {
				return s.Goal, s.State
			}
		}
	}
	return "", ""
}

func (a *App) board(c *ui.Context, k *colors, issues []jira.Issue) {
	cols := groupIssues(issues)
	// Stretch the columns to the viewport. A horizontal scroll centers a
	// child that is taller than it, which hid the column titles above the
	// window and left the cards with nothing to scroll.
	ui.ScrollHorizontal(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Padding(8, 12, 16, 12).Children(func() {
		for _, col := range cols {
			a.column(c, k, col.name, col.category, col.issues)
		}
	})
}

type column struct {
	name, category string
	issues         []jira.Issue
}

func groupIssues(issues []jira.Issue) []column {
	order := []string{"To Do", "In Progress", "In Review", "Done"}
	seen := map[string]bool{}
	var names []string
	for _, iss := range issues {
		name := iss.Status
		if name == "" {
			name = "No status"
		}
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	var ordered []string
	used := map[string]bool{}
	for _, n := range order {
		if seen[n] {
			ordered = append(ordered, n)
			used[n] = true
		}
	}
	for _, n := range names {
		if !used[n] {
			ordered = append(ordered, n)
		}
	}
	names = ordered
	cols := make([]column, len(names))
	for i, n := range names {
		cols[i] = column{name: n}
	}
	for _, iss := range issues {
		name := iss.Status
		if name == "" {
			name = "No status"
		}
		for i := range cols {
			if cols[i].name == name {
				cols[i].issues = append(cols[i].issues, iss)
				cols[i].category = iss.StatusCategory
				break
			}
		}
	}
	return cols
}

func (a *App) column(c *ui.Context, k *colors, name, category string, issues []jira.Issue) {
	col := ui.Column(c.Key(name)).Width(272).Grow(1).MinHeight(0).Radius(12).Background(k.well).Padding(8)
	fg, _ := statusColors(k, category, name)
	col.Children(func() {
		ui.Row(c).Padding(2, 6, 8, 6).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(7, 7).Radius(4).Background(fg)
			ui.Text(c, name).FontSize(12).FontWeight(650).TextColor(k.text)
			ui.Text(c, fmt.Sprintf("%d", len(issues))).FontSize(12).TextColor(k.textFaint)
		})
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Gap(8).Children(func() {
				if len(issues) == 0 {
					ui.Text(c, "Nothing here").FontSize(12).TextColor(k.textFaint).Padding(8, 6)
				}
				for _, iss := range issues {
					a.card(c, k, iss)
				}
			})
		})
	})
}

func (a *App) card(c *ui.Context, k *colors, iss jira.Issue) {
	card := ui.Column(c.Key(iss.Key)).Padding(10, 12).Gap(6).Radius(8).Background(k.card).Border(1, k.cardBorder).Cursor(ui.CursorPointer)
	if card.Hovered() {
		card.Background(k.hover)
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
			ui.Avatar(c, assigneeLabel(iss), nil)
		})
	})
}
