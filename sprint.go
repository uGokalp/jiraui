package main

import (
	"context"
	"encoding/json"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kite/internal/jira"
	"kite/internal/shelf"
)

type boardData struct {
	st      status
	shape   shape
	sprints []jira.Sprint
}

func (a *App) boardPage(r *ui.Route) {
	id, _ := strconv.Atoi(r.Param("id"))
	name := func() string {
		a.watch()
		if n := a.names["board:"+strconv.Itoa(id)]; n != "" {
			return n
		}
		return "Board"
	}
	r.Title(name)
	data := ui.NewMemoFunc(func() boardData {
		a.watch()
		sprints, e := a.sprints(id, a.forced(r.Path()))
		d := boardData{st: statusOf(e), sprints: sprints}
		switch {
		case len(sprints) == 0 && e.Refreshing:
			d.shape.kind = "loading"
		case len(sprints) == 0 && e.Err != nil:
			d.shape = shape{kind: "error", err: explain(e.Err)}
		default:
			d.shape.kind = "rows"
		}
		return d
	}, nil)
	a.freshBar(func() status { return data.Get().st })
	ui.Column().Style(s.Padding(16, 20, 0, 20), s.Gap(4)).Children(func() {
		ui.Text(name).Style(s.FontSize(20), s.FontWeight(680), s.TextColor(k.text))
		ui.Text("Sprints on this board. The active one is the board you usually want.").Style(s.FontSize(13), s.TextColor(k.textMuted))
	})
	ui.DynamicOn(func() shape { return data.Get().shape }, func(sh shape) {
		switch sh.kind {
		case "loading":
			skeletons(4)
			return
		case "error":
			a.errorState(sh.err)
			return
		}
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(8, 12, 20, 12)).Children(func() {
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.For(func() []jira.Sprint { return data.Get().sprints }, func(sp jira.Sprint) int { return sp.ID }, a.sprintRow)
			})
		})
	})
}

func (a *App) sprintRow(sp jira.Sprint) {
	ui.Row().Style(s.Padding(12, 14), s.Gap(12), s.Radius(12), s.Align(s.Center), s.Background(k.card),
		s.BorderWidth(1), s.BorderColor(k.cardBorder), s.Cursor(s.CursorPointer), quick,
		s.Hover(s.BorderColor(k.accent.Alpha(0.45)))).
		OnClick(a.act(func() { a.goTo("/sprint/" + strconv.Itoa(sp.ID)) })).
		Children(func() {
			ui.Icon(icon("kanban")).Style(s.Width(16), s.Height(16), s.TextColor(k.accent))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(sp.Name).Style(s.FontSize(14), s.FontWeight(640), s.TextColor(k.text))
				if sp.Goal != "" {
					ui.Text(sp.Goal).Style(s.FontSize(12), s.TextColor(k.textMuted), oneLine)
				}
			})
			fg, bg := statusColors(sprintCategory(sp.State), sp.State)
			lozenge(sprintLabel(sp.State), fg, bg)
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

type sprintData struct {
	name, goal, state string
	st                status
	shape             shape
	cols              []column
}

func (a *App) sprintPage(r *ui.Route) {
	id, _ := strconv.Atoi(r.Param("id"))
	data := ui.NewMemoFunc(func() sprintData {
		a.watch()
		force := a.forced(r.Path())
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
		d := sprintData{name: info.name, goal: info.goal, state: info.state}
		if d.name == "" {
			d.name = a.names["sprint:"+strconv.Itoa(id)]
		}
		if d.name == "" {
			d.name = "Sprint"
		}
		cs, e := a.loadSprintCached(id, 1, force)
		d.st, d.cols = statusOf(e), cs.cols
		switch {
		case len(cs.page.Issues) == 0 && e.Refreshing:
			d.shape.kind = "loading"
		case len(cs.page.Issues) == 0 && e.Err != nil:
			d.shape = shape{kind: "error", err: explain(e.Err)}
		default:
			d.shape = shape{kind: "board", page: e.Rev, size: len(cs.page.Issues)}
		}
		return d
	}, nil)
	r.Title(func() string { return data.Get().name })
	ui.Effect(func() {
		var keys []string
		for _, col := range data.Get().cols {
			for _, iss := range col.issues {
				keys = append(keys, iss.Key)
			}
		}
		a.lists[r.Path()] = keys
	})
	a.freshBar(func() status { return data.Get().st })
	ui.DynamicOn(func() [2]string { d := data.Get(); return [2]string{d.state, d.goal} }, func(v [2]string) {
		state, goal := v[0], v[1]
		if goal == "" && state == "" {
			return
		}
		ui.Row().Style(s.Padding(12, 16, 4, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
			if state != "" {
				fg, bg := statusColors(sprintCategory(state), state)
				lozenge(sprintLabel(state), fg, bg)
			}
			if goal != "" {
				ui.Text(goal).Style(s.FontSize(13), s.TextColor(k.textMuted), s.Shrink(1), s.MinWidth(0), oneLine)
			}
		})
	})
	ui.DynamicOn(func() shape { return data.Get().shape }, func(sh shape) {
		switch sh.kind {
		case "loading":
			skeletons(4)
		case "error":
			a.errorState(sh.err)
		default:
			a.boardColumns(data.Peek().cols)
		}
	})
}

func (a *App) knownBoards() []int {
	cb, _ := a.boardsCached(false)
	return cb.ids
}

func (a *App) sprintMeta(id int) (goal, state string) {
	info := a.sprintInfo[id]
	return info.goal, info.state
}

// boardColumns lays the columns across the page, each as wide as the
// room allows down to boardColumnMin, past which the board scrolls.
func (a *App) boardColumns(cols []column) {
	const padX, gapX = 12, 8
	scroll := ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1), s.MinHeight(0), s.Align(s.Stretch),
		s.Padding(8, padX, 16, padX), s.Gap(gapX))
	size := scroll.Size()
	width := s.Dynamic(func() s.Attr {
		w := float32(boardColumnWidth)
		if n := float32(len(cols)); n > 0 {
			if avail := size.Get().Width - 2*padX - gapX*(n-1); avail > 0 {
				w = max(avail/n, boardColumnMin)
			}
		}
		return s.Width(w)
	})
	scroll.Children(func() {
		for _, col := range cols {
			a.column(col, width)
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

func (a *App) column(col column, width s.Attr) {
	fg, _ := statusColors(col.category, col.name)
	ui.Column().Style(width, s.NoShrink(true), s.MinHeight(0),
		s.Radius(12), s.Background(k.well), s.Padding(8)).Children(func() {
		ui.Row().Style(s.Padding(2, 6, 8, 6), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(fg))
			ui.Text(col.name).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(k.text))
			ui.Text(strconv.Itoa(len(col.issues))).Style(s.FontSize(12), s.TextColor(k.textFaint))
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Gap(8)).Children(func() {
				if len(col.issues) == 0 {
					ui.Text("Nothing here").Style(s.FontSize(12), s.TextColor(k.textFaint), s.Padding(8, 6))
				}
				for _, iss := range col.issues {
					a.issueCard(iss)
				}
			})
		})
	})
}

func (a *App) issueCard(iss jira.Issue) {
	card := ui.Column().Style(s.Padding(10, 12), s.Gap(6), s.Radius(10), s.Background(k.card), s.Cursor(s.CursorPointer),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: k.shadow}),
		s.Hover(s.Shadow(s.BoxShadow{Y: 6, Blur: 16, Spread: -4, Color: s.RGBA(0, 0, 0, 0.18)})),
		ui.Animate(&ui.Transition{Shadow: true}))
	card.OnClick(a.act(func() { a.openIssue(iss.Key, newTabClick()) }))
	a.issueMenu(card, iss.Key, iss.Summary)
	card.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(typeIcon(iss.Type)).Style(s.Width(13), s.Height(13), s.TextColor(typeColor(iss.Type)))
			ui.Text(iss.Key).Style(s.FontSize(11), s.FontWeight(650), s.TextColor(k.textMuted))
			ui.Spacer()
			if iss.Priority != "" {
				ui.Icon(priorityIcon(iss.Priority)).Style(s.Width(13), s.Height(13), s.TextColor(priorityColor(iss.Priority)))
			}
		})
		ui.Text(iss.Summary).Style(s.FontSize(13), s.FontWeight(550), s.TextColor(k.text), s.MaxLines(3))
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			ui.Spacer()
			a.avatarOf(assigneeLabel(iss), iss.AssigneeAvatar, 0)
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
