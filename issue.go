package main

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"kite/internal/jira"
)

const sidePanelW = 300

func (a *App) issuePage(c *ui.Context, k *colors, r *ui.Route, key string) {
	key = strings.ToUpper(key)
	r.Title(key)
	force := a.refreshPage
	a.refreshPage = false
	ci, e := a.issueCached(key, force)
	iss := ci.iss
	a.noteRecent(key)
	a.freshBar(c, k, e)
	if iss.Key == "" && e.Refreshing {
		skeletons(c, k, 6)
		return
	}
	if iss.Key == "" && e.Err != nil {
		a.errorState(c, k, e.Err)
		return
	}
	if iss.Key == "" {
		iss.Key = key
	}
	ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
			ui.Column(c).Padding(22, 40, 64, 40).MaxWidth(820).Selectable().Children(func() {
				a.breadcrumb(c, k, iss)
				ui.Text(c, iss.Summary).FontSize(22).FontWeight(650).TextColor(k.text).Padding(6, 0, 0, 0)
				section(c, k, "Description", "", func() {
					if strings.TrimSpace(ci.desc) == "" {
						ui.Text(c, "No description.").FontSize(13.5).TextColor(k.textFaint)
						return
					}
					a.prose(c, ci.desc)
				})
				if iss.Environment != "" {
					section(c, k, "Environment", "", func() { a.prose(c, ci.env) })
				}
				if len(iss.Subtasks) > 0 {
					section(c, k, "Subtasks", fmtInt(len(iss.Subtasks)), func() {
						a.refList(c, k, iss.Subtasks, nil)
					})
				}
				if len(iss.Links) > 0 {
					section(c, k, "Linked issues", fmtInt(len(iss.Links)), func() {
						a.linkList(c, k, iss.Links)
					})
				}
				if len(iss.WebLinks) > 0 {
					section(c, k, "Web links", fmtInt(len(iss.WebLinks)), func() {
						a.webLinks(c, k, iss.WebLinks)
					})
				}
				a.activity(c, k, iss, ci.comments)
			})
		})
		a.properties(c, k, iss)
	})
}

func (a *App) prose(c *ui.Context, md string) {
	if a.md == nil {
		a.md = &markdown.Options{Theme: &markdown.Theme{FontSize: 14}, OnLink: a.followLink}
	}
	markdown.View(c, md, a.md)
}

// followLink opens issue keys and links to this site's issues in Kite,
// and everything else in the browser.
func (a *App) followLink(u string) {
	if key, ok := strings.CutPrefix(u, "/issue/"); ok {
		a.openIssue(key, false)
		return
	}
	if base := strings.TrimRight(a.baseURL, "/"); base != "" {
		if rest, ok := strings.CutPrefix(u, base+"/browse/"); ok {
			key, _, _ := strings.Cut(rest, "?")
			if looksLikeKey(key) {
				a.openIssue(key, false)
				return
			}
		}
	}
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "mailto:") {
		a.services.OpenURL(u)
	}
}

func (a *App) webLinks(c *ui.Context, k *colors, links []jira.WebLink) {
	ui.Column(c).Radius(10).Border(1, k.line).Clip().Children(func() {
		for i, l := range links {
			row := ui.Row(c.Key(l.URL+"#"+fmtInt(i))).Height(38).Padding(0, 12).Gap(10).AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Role(ui.RoleLink).Label(l.Title).Tooltip(l.URL)
			if i > 0 {
				row.BorderWidth(1, 0, 0, 0).BorderColor(k.line)
			}
			if row.Hovered() {
				row.Background(k.hover)
			}
			if row.Clicked() {
				a.followLink(l.URL)
			}
			row.ContextMenu(func(m *ui.Menu) {
				if m.Item("Open Link").Chosen() {
					a.followLink(l.URL)
				}
				if m.Item("Copy Link").Chosen() {
					a.services.WriteClipboard(l.URL)
				}
			})
			row.Children(func() {
				if l.Relation != "" {
					ui.Text(c, l.Relation).FontSize(12).TextColor(k.textFaint).Width(96).Shrink(0).SingleLine().Ellipsis("…")
				}
				ui.Icon(c, icon("globe")).Size(13, 13).TextColor(k.textMuted)
				ui.Text(c, l.Title).FontSize(13).TextColor(k.accent).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if l.Source != "" {
					ui.Text(c, l.Source).FontSize(12).TextColor(k.textFaint).Shrink(0)
				}
			})
		}
	})
}

func section(c *ui.Context, k *colors, title, count string, body func()) {
	ui.Column(c.Key(title)).Gap(10).Padding(26, 0, 0, 0).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(14).FontWeight(650).TextColor(k.text)
			if count != "" {
				ui.Text(c, count).FontSize(12).FontWeight(600).TextColor(k.textMuted).Padding(1, 7).Radius(9).Background(k.well)
			}
		})
		body()
	})
}

func (a *App) breadcrumb(c *ui.Context, k *colors, iss jira.Issue) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		sep := func() { ui.Text(c, "/").FontSize(12).TextColor(k.textFaint) }
		if name := projectLabel(iss); name != "" {
			if textLink(c, k, name, 12).Clicked() && iss.ProjectKey != "" {
				a.goTo("/project/" + iss.ProjectKey)
			}
			sep()
		}
		if iss.EpicKey != "" {
			if textLink(c, k, iss.EpicKey, 12).Clicked() {
				a.openIssue(iss.EpicKey, false)
			}
			sep()
		}
		if iss.Parent != nil {
			if textLink(c, k, iss.Parent.Key, 12).Clicked() {
				a.openIssue(iss.Parent.Key, false)
			}
			sep()
		}
		ui.Icon(c, typeIcon(iss.Type)).Size(13, 13).TextColor(typeColor(k, iss.Type))
		ui.Text(c, iss.Key).FontSize(12).FontWeight(600).TextColor(k.textMuted)
	})
}

func projectLabel(iss jira.Issue) string {
	if iss.ProjectName != "" {
		return iss.ProjectName
	}
	return iss.ProjectKey
}

func (a *App) goTo(path string) {
	if t := a.tab(); t != nil {
		t.Router.Push(path)
		a.save()
	}
}

func textLink(c *ui.Context, k *colors, label string, size float32) ui.Element {
	b := ui.Box(c).Cursor(ui.CursorPointer).Role(ui.RoleLink).Label(label)
	ink := k.textMuted
	if b.Hovered() {
		ink = k.accent
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(size).FontWeight(550).TextColor(ink)
	})
	return b
}

func (a *App) refList(c *ui.Context, k *colors, refs []jira.IssueRef, relation []string) {
	ui.Column(c).Radius(10).Border(1, k.line).Clip().Children(func() {
		for i, r := range refs {
			row := ui.Row(c.Key(r.Key+"#"+fmtInt(i))).Height(38).Padding(0, 12).Gap(10).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if i > 0 {
				row.BorderWidth(1, 0, 0, 0).BorderColor(k.line)
			}
			if row.Hovered() {
				row.Background(k.hover)
			}
			if row.Clicked() {
				a.openIssue(r.Key, row.ClickModifiers()&(ui.Cmd|ui.Ctrl) != 0)
			}
			row.Children(func() {
				if relation != nil {
					ui.Text(c, relation[i]).FontSize(12).TextColor(k.textFaint).Width(96).Shrink(0).SingleLine().Ellipsis("…")
				}
				ui.Icon(c, typeIcon(r.Type)).Size(13, 13).TextColor(typeColor(k, r.Type))
				ui.Text(c, r.Key).FontSize(12).FontWeight(600).TextColor(k.textMuted).Shrink(0).FontFeatures("tnum")
				ui.Text(c, r.Summary).FontSize(13).TextColor(k.text).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if r.Status != "" {
					fg, bg := statusColors(k, r.StatusCategory, r.Status)
					lozenge(c, r.Status, fg, bg)
				}
			})
		}
	})
}

func (a *App) linkList(c *ui.Context, k *colors, links []jira.IssueLink) {
	refs := make([]jira.IssueRef, len(links))
	rel := make([]string, len(links))
	for i, l := range links {
		refs[i], rel[i] = l.IssueRef, l.Relation
	}
	a.refList(c, k, refs, rel)
}

func (a *App) activity(c *ui.Context, k *colors, iss jira.Issue, bodies []string) {
	count := ""
	if iss.CommentTotal > 0 {
		count = fmtInt(iss.CommentTotal)
	}
	ui.Box(c).Height(1).Background(k.line).Margin(32, 0, 0, 0)
	section(c, k, "Activity", count, func() {
		if len(iss.Comments) == 0 {
			ui.Text(c, "No comments yet.").FontSize(13).TextColor(k.textFaint)
			return
		}
		ui.Column(c).Gap(22).Padding(6, 0, 0, 0).Children(func() {
			for i, com := range iss.Comments {
				body := ""
				if i < len(bodies) {
					body = bodies[i]
				}
				ui.Row(c.Key(com.ID)).Gap(12).AlignItems(ui.Start).Children(func() {
					ui.Avatar(c, com.Author, a.avatar(com.Avatar)).Size(30, 30).Radius(15).Shrink(0)
					ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, com.Author).FontSize(13).FontWeight(650).TextColor(k.text)
							ui.Text(c, relTime(com.Created, time.Now())).FontSize(12).TextColor(k.textFaint).Tooltip(com.Created.Local().Format("2 Jan 2006, 15:04"))
						})
						a.prose(c, body)
					})
				})
			}
		})
	})
}

func (a *App) properties(c *ui.Context, k *colors, iss jira.Issue) {
	ui.Scroll(c).Width(sidePanelW).Shrink(0).MinHeight(0).Background(k.well).Children(func() {
		ui.Column(c).Padding(16).Gap(14).Selectable().Children(func() {
			a.card(c, k, "Details", func(prop propFn) {
				prop("Type", func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, typeIcon(iss.Type)).Size(14, 14).TextColor(typeColor(k, iss.Type))
						value(c, k, iss.Type)
					})
				})
				prop("Status", func() {
					fg, bg := statusColors(k, iss.StatusCategory, iss.Status)
					lozenge(c, iss.Status, fg, bg)
				})
				if iss.Priority != "" {
					prop("Priority", func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, priorityIcon(iss.Priority)).Size(14, 14).TextColor(priorityColor(k, iss.Priority))
							value(c, k, iss.Priority)
						})
					})
				}
				resolution := iss.Resolution
				if resolution == "" && iss.StatusCategory != "done" {
					resolution = "Unresolved"
				}
				if resolution != "" {
					prop("Resolution", func() { value(c, k, resolution) })
				}
				listProp(c, k, prop, "Components", iss.Components)
				listProp(c, k, prop, "Fix versions", iss.FixVersions)
				listProp(c, k, prop, "Affects", iss.Versions)
				if len(iss.Labels) > 0 {
					prop("Labels", func() { chips(c, k, iss.Labels) })
				}
			})
			a.card(c, k, "People", func(prop propFn) {
				a.person(c, k, prop, "Assignee", assigneeLabel(iss), iss.AssigneeAvatar)
				if iss.Reporter != "" {
					a.person(c, k, prop, "Reporter", iss.Reporter, iss.ReporterAvatar)
				}
			})
			if iss.EpicKey != "" || iss.EpicName != "" || len(iss.Sprints) > 0 || iss.StoryPoints != "" || iss.Parent != nil {
				a.card(c, k, "Planning", func(prop propFn) {
					if len(iss.Sprints) > 0 {
						prop("Sprint", func() { value(c, k, iss.Sprints[len(iss.Sprints)-1]) })
					}
					if iss.StoryPoints != "" {
						prop("Story points", func() {
							ui.Text(c, iss.StoryPoints).FontSize(12).FontWeight(650).TextColor(k.text).Padding(1, 8).Radius(9).Background(k.track)
						})
					}
					if iss.EpicKey != "" {
						prop("Epic", func() { a.refLink(c, k, iss.EpicKey) })
					}
					if iss.EpicName != "" {
						prop("Epic name", func() { value(c, k, iss.EpicName) })
					}
					if iss.Parent != nil {
						prop("Parent", func() { a.refLink(c, k, iss.Parent.Key) })
					}
				})
			}
			if iss.Estimate != "" || iss.Remaining != "" || iss.Spent != "" {
				a.card(c, k, "Time tracking", func(prop propFn) {
					timeBar(c, k, iss)
					if iss.Estimate != "" {
						prop("Estimated", func() { value(c, k, iss.Estimate) })
					}
					if iss.Remaining != "" {
						prop("Remaining", func() { value(c, k, iss.Remaining) })
					}
					if iss.Spent != "" {
						prop("Logged", func() { value(c, k, iss.Spent) })
					}
				})
			}
			if len(iss.Extra) > 0 {
				a.card(c, k, "More fields", func(prop propFn) {
					for _, f := range iss.Extra {
						prop(f.Name, func() { fieldValue(c, k, f) })
					}
				})
			}
			a.card(c, k, "Dates", func(prop propFn) {
				dateProp(c, k, prop, "Created", iss.Created)
				dateProp(c, k, prop, "Updated", iss.Updated)
				if !iss.Due.IsZero() {
					prop("Due", func() {
						ink := k.text
						if iss.Due.Before(time.Now()) && iss.StatusCategory != "done" {
							ink = k.bad
						}
						ui.Text(c, iss.Due.Format("2 Jan 2006")).FontSize(13).TextColor(ink)
					})
				}
			})
		})
	})
}

type propFn func(label string, build func())

// card is one group of the side panel. Its title folds it, a field's menu
// or hover button hides that field, and both are remembered.
func (a *App) card(c *ui.Context, k *colors, title string, body func(prop propFn)) {
	folded := slices.Contains(a.folded, title)
	ui.Column(c.Key(title)).Gap(6).Children(func() {
		head := ui.Row(c).Gap(4).Padding(0, 4).AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Role(ui.RoleButton).Label(title).Expanded(!folded)
		if head.Clicked() {
			a.folded = toggled(a.folded, title, !folded)
			a.save()
		}
		head.Children(func() {
			chevron := "chevron-down"
			if folded {
				chevron = "chevron-right"
			}
			ui.Icon(c, icon(chevron)).Size(11, 11).TextColor(k.textFaint)
			ui.Text(c, title).FontSize(11).FontWeight(650).TextColor(k.textFaint)
		})
		if folded {
			return
		}
		var hidden []string
		ui.Column(c).Radius(10).Background(k.card).Padding(4, 0).Children(func() {
			body(func(label string, build func()) {
				if slices.Contains(a.hiddenFields, label) {
					hidden = append(hidden, label)
					return
				}
				a.propRow(c, k, label, build)
			})
			if len(hidden) > 0 {
				ui.Row(c).Padding(4, 10, 2, 10).Children(func() {
					ui.PopoverMenuButton(c, fmtInt(len(hidden))+" hidden", func(m *ui.Menu) {
						for _, label := range hidden {
							if m.Item("Show " + label).Chosen() {
								a.hiddenFields = toggled(a.hiddenFields, label, false)
								a.save()
							}
						}
						m.Separator()
						if m.Item("Show All").Chosen() {
							for _, label := range hidden {
								a.hiddenFields = toggled(a.hiddenFields, label, false)
							}
							a.save()
						}
					}).FontSize(11.5)
				})
			}
		})
	})
}

func (a *App) propRow(c *ui.Context, k *colors, label string, build func()) {
	hide := func() {
		a.hiddenFields = toggled(a.hiddenFields, label, true)
		a.save()
	}
	row := ui.Row(c.Key(label)).Gap(10).Padding(7, 8, 7, 14).MinHeight(34).AlignItems(ui.Center)
	row.ContextMenu(func(m *ui.Menu) {
		m.EditItems()
		m.Separator()
		if m.Item("Hide " + label).Chosen() {
			hide()
		}
	})
	hovered := row.Hovered()
	row.Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(k.textMuted).Width(96).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).AlignItems(ui.Start).Children(build)
		if hovered {
			iconButton(c, k, "eye-off", "Hide "+label, 20, 11).Shrink(0).Tooltip("Hide this field").OnClick(hide)
		} else {
			ui.Box(c).Size(20, 20).Shrink(0)
		}
	})
}

func value(c *ui.Context, k *colors, s string) {
	ui.Text(c, s).FontSize(13).TextColor(k.text)
}

func listProp(c *ui.Context, k *colors, prop propFn, label string, list []string) {
	if len(list) == 0 {
		return
	}
	prop(label, func() { value(c, k, strings.Join(list, ", ")) })
}

func chips(c *ui.Context, k *colors, list []string) {
	ui.Row(c).Gap(4).Wrap().Children(func() {
		for _, s := range list {
			ui.Text(c.Key(s), s).FontSize(11.5).TextColor(k.textMuted).Padding(2, 7).Radius(5).Background(k.well)
		}
	})
}

func (a *App) person(c *ui.Context, k *colors, prop propFn, label, name, avatar string) {
	prop(label, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Avatar(c, name, a.avatar(avatar)).Size(22, 22).Radius(11)
			ui.Text(c, name).FontSize(13).TextColor(k.text).SingleLine().Ellipsis("…")
		})
	})
}

func dateProp(c *ui.Context, k *colors, prop propFn, label string, t time.Time) {
	if t.IsZero() {
		return
	}
	prop(label, func() {
		ui.Text(c, relTime(t, time.Now())).FontSize(13).TextColor(k.text).Tooltip(t.Local().Format("2 Jan 2006, 15:04"))
	})
}

func (a *App) refLink(c *ui.Context, k *colors, key string) {
	summary := ""
	if ci, _ := a.issueCached(key, false); ci.iss.Summary != "" {
		summary = ci.iss.Summary
	}
	b := ui.Column(c).Gap(2).Cursor(ui.CursorPointer).Role(ui.RoleLink).Label(key)
	ink := k.accent
	if b.Hovered() {
		ink = ink.Alpha(0.75)
	}
	b.Children(func() {
		ui.Text(c, key).FontSize(13).FontWeight(600).TextColor(ink)
		if summary != "" {
			ui.Text(c, summary).FontSize(12.5).TextColor(k.text).Lines(1, 2)
		}
	})
	if b.Clicked() {
		a.openIssue(key, b.ClickModifiers()&(ui.Cmd|ui.Ctrl) != 0)
	}
	b.ContextMenu(func(m *ui.Menu) {
		if m.Item("Open").Chosen() {
			a.openIssue(key, false)
		}
		if m.Item("Open in New Tab").Chosen() {
			a.openIssue(key, true)
		}
		m.Separator()
		if m.Item("Copy Key").Chosen() {
			a.services.WriteClipboard(key)
		}
		if summary != "" && m.Item("Copy Summary").Chosen() {
			a.services.WriteClipboard(summary)
		}
	})
}

func timeBar(c *ui.Context, k *colors, iss jira.Issue) {
	total := max(iss.EstimateSec, iss.SpentSec)
	if total <= 0 || iss.SpentSec <= 0 {
		return
	}
	frac := float32(iss.SpentSec) / float32(total)
	ink := k.accent
	if iss.EstimateSec > 0 && iss.SpentSec > iss.EstimateSec {
		ink = k.warn
	}
	ui.Box(c).Height(6).Margin(8, 14, 4, 14).Radius(3).Background(k.track).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * frac, H: r.H}, ink, 3)
	})
}

// fieldValue shows a custom field. Test management fields such as Xray's
// Requirement Status say OK or NOK, which read better as a colored lozenge.
func fieldValue(c *ui.Context, k *colors, f jira.Field) {
	switch strings.ToUpper(f.Value) {
	case "OK", "PASS", "PASSED":
		lozenge(c, f.Value, k.good, k.good.Alpha(0.14))
	case "NOK", "FAIL", "FAILED":
		lozenge(c, f.Value, k.bad, k.bad.Alpha(0.14))
	case "NOTRUN", "UNCOVERED", "TODO":
		lozenge(c, f.Value, k.neutral, k.neutral.Alpha(0.14))
	default:
		value(c, k, f.Value)
	}
}

func fmtInt(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
