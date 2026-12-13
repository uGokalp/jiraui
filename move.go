package main

import (
	"strings"

	"kite/internal/jira"
)

// move is an issue dropped in another column, shown there until the
// board read back from the site agrees.
type move struct {
	status, category string
}

// withMoves is issues as the board shows them: each one dropped in a
// column has that column's status, until the site has it too.
func (a *App) withMoves(issues []jira.Issue) ([]jira.Issue, bool) {
	if len(a.moves) == 0 {
		return issues, false
	}
	out := make([]jira.Issue, len(issues))
	copy(out, issues)
	for i := range out {
		m, ok := a.moves[out[i].Key]
		if !ok {
			continue
		}
		if strings.EqualFold(out[i].Status, m.status) && !a.moveSent[out[i].Key] {
			delete(a.moves, out[i].Key)
			continue
		}
		out[i].Status, out[i].StatusCategory = m.status, m.category
	}
	return out, true
}

// moveIssue moves an issue to the column it was dropped in, through the
// workflow's transition to that status. The board shows it there at
// once, and puts it back if the site says no.
func (a *App) moveIssue(iss jira.Issue, to column, from string) {
	if strings.EqualFold(iss.Status, to.name) || a.client == nil {
		return
	}
	if a.moves == nil {
		a.moves, a.moveSent = map[string]move{}, map[string]bool{}
	}
	key := iss.Key
	a.moves[key] = move{status: to.name, category: to.category}
	a.moveSent[key] = true
	a.changed()
	c, ctx := a.client, a.ctx
	go func() {
		err := func() error {
			trs, err := c.Transitions(ctx, key)
			if err != nil {
				return err
			}
			for _, t := range trs {
				if strings.EqualFold(t.To, to.name) {
					fields, ok := screenFields(t)
					if !ok {
						return errNeedsScreen{to: to.name}
					}
					return c.Transition(ctx, key, t.ID, fields)
				}
			}
			return errNoTransition{from: iss.Status, to: to.name}
		}()
		a.ui(func() {
			delete(a.moveSent, key)
			if err != nil {
				delete(a.moves, key)
				a.context().Toast("Could not move " + key + ": " + explainMove(err))
				return
			}
			a.context().Toast("Moved " + key + " to " + to.name)
			a.forcePath = from
		})
	}()
}

// screenFields fills what a transition's screen requires that a drop
// can answer: a resolution, Done if the site has it. A screen asking for
// more is not filled from a drop.
func screenFields(t jira.Transition) (map[string]any, bool) {
	fields := map[string]any{}
	for _, f := range t.Fields {
		if !f.Required || f.HasDefault {
			continue
		}
		if f.ID != "resolution" || len(f.Allowed) == 0 {
			return nil, false
		}
		pick := f.Allowed[0]
		for _, v := range f.Allowed {
			if strings.EqualFold(v, "Done") || strings.EqualFold(v, "Fixed") {
				pick = v
				break
			}
		}
		fields["resolution"] = map[string]string{"name": pick}
	}
	return fields, true
}

type errNeedsScreen struct{ to string }

func (e errNeedsScreen) Error() string {
	return "moving to " + e.to + " asks for fields; move it in Jira"
}

type errNoTransition struct{ from, to string }

func (e errNoTransition) Error() string {
	return "the workflow has no step from " + e.from + " to " + e.to
}

func explainMove(err error) string {
	switch err.(type) {
	case errNoTransition, errNeedsScreen:
		return err.Error()
	}
	return explain(err)
}
