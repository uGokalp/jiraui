package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// commentDraft is the comment being written on key. It outlives the
// page, so a refresh that makes the issue again keeps what was typed.
func (a *App) commentDraft(key string) *ui.Signal[string] {
	if d, ok := a.drafts[key]; ok {
		return d
	}
	if a.drafts == nil {
		a.drafts = map[string]*ui.Signal[string]{}
	}
	d := ui.NewSignal("")
	a.drafts[key] = d
	return d
}

// composer writes a comment on the issue. Cmd+Return posts it, and the
// issue is read again so the comment shows where Jira put it.
func (a *App) composer(key string) {
	draft := a.commentDraft(key)
	sending := ui.NewSignal(false)
	var area ui.Element
	post := func() {
		body := strings.TrimSpace(draft.Peek())
		if body == "" || sending.Peek() || a.client == nil {
			return
		}
		sending.Set(true)
		c, ctx := a.client, a.ctx
		go func() {
			_, err := c.AddComment(ctx, key, body)
			a.ui(func() {
				sending.Set(false)
				if err != nil {
					ui.Current().Toast("Could not comment: " + explain(err))
					return
				}
				draft.Set("")
				ui.Current().Toast("Commented on " + key)
				if t := a.tab(); t != nil && issueKeyOf(t.Router.Path()) == key {
					a.forcePath = t.Router.Path()
				}
			})
		}()
	}
	box := ui.Column().Style(s.Margin(18, 0, 0, 0), s.Padding(10, 10, 8, 14), s.Gap(6), s.Radius(12), s.Background(k.card),
		s.BorderWidth(1), s.BorderColor(k.cardBorder), s.Cursor(s.CursorText),
		s.FocusWithin(s.BorderColor(k.accent), s.Shadow(s.BoxShadow{Spread: 2, Color: k.accent.Alpha(0.25)})))
	box.OnClick(func() { area.Focus() })
	box.Children(func() {
		in := ui.TextAreaBase(draft).Placeholder("Add a comment…").Lines(1, 8).OnSubmit(a.act(post))
		in.FocusRing(false).Ref(&area).Style(s.FontSize(13.5), s.TextColor(k.text))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spacer()
			ui.Text(func() string {
				if sending.Get() {
					return "Posting…"
				}
				return ""
			}).Style(s.FontSize(12), s.TextColor(k.textFaint))
			ui.ButtonBase().Label("Comment").Tooltip("Comment  ⌘↩").
				Style(s.Height(26), s.Padding(0, 10), s.Gap(6), s.Radius(7), s.Align(s.Center), s.Dynamic(func() s.Attr {
					if strings.TrimSpace(draft.Get()) == "" || sending.Get() {
						return s.Of(s.Background(k.track), s.Opacity(0.6))
					}
					return s.Of(s.Background(k.text), s.Cursor(s.CursorPointer))
				})).
				OnClick(a.act(post)).
				Children(func() {
					ui.Icon(icon("message-square")).Style(s.Width(12), s.Height(12), s.TextColor(k.canvas))
					ui.Text("⌘↩").Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(k.canvas))
				})
		})
	})
}
