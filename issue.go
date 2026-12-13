package main

import (
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"kite/internal/jira"
)

const sidePanelW = 300

type issueData struct {
	ci    cachedIssue
	st    status
	shape shape
}

func (a *App) issuePage(r *ui.Route, raw string) {
	key := strings.ToUpper(raw)
	r.Title(key)
	a.noteRecent(key)
	data := ui.NewMemoFunc(func() issueData {
		a.watch()
		ci, e := a.issueCached(key, a.forced(r.Path()))
		d := issueData{ci: ci, st: statusOf(e)}
		switch {
		case ci.iss.Key == "" && e.Refreshing:
			d.shape.kind = "loading"
		case ci.iss.Key == "" && e.Err != nil:
			d.shape = shape{kind: "error", err: explain(e.Err)}
		default:
			d.shape = shape{kind: "issue", page: e.Rev, size: len(e.Body)}
		}
		return d
	}, nil)
	a.freshBar(func() status { return data.Get().st })
	a.issueKeys(r, key)
	path := r.Path()
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
		a.queue(path[:strings.LastIndex(path, "/")], key)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() { a.issueBody(key, data) })
	})
}

func (a *App) issueBody(key string, data *ui.Memo[issueData]) {
	kind := func() shape {
		sh := data.Get().shape
		sh.page, sh.size = 0, 0
		return sh
	}
	ui.DynamicOn(kind, func(sh shape) {
		switch sh.kind {
		case "loading":
			skeletons(6)
			return
		case "error":
			a.errorState(sh.err)
			return
		}
		// Only what is inside the scroll view is made again as the issue
		// changes, so a refresh keeps the place it is read at.
		current := func() shape { return data.Get().shape }
		issue := func() (cachedIssue, jira.Issue) {
			ci := data.Peek().ci
			iss := ci.iss
			if iss.Key == "" {
				iss.Key = key
			}
			return ci, iss
		}
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
				ui.Row().Style(s.Justify(s.Center)).Children(func() {
					ui.DynamicOn(current, func(shape) {
						ci, iss := issue()
						ui.Column().Selectable().Style(s.Grow(1), s.MinWidth(0), s.Padding(22, 40, 64, 40), s.MaxWidth(issueWidth)).Children(func() {
							eyebrow(iss)
							ui.Text(iss.Summary).Style(s.FontSize(22), s.FontWeight(650), s.TextColor(k.text), s.Padding(6, 0, 0, 0))
							a.facts(iss)
							section("Description", "", func() {
								if strings.TrimSpace(ci.desc) == "" {
									ui.Text("No description.").Style(s.FontSize(13.5), s.TextColor(k.textFaint))
									return
								}
								a.prose(ci.desc)
							})
							if iss.Environment != "" {
								section("Environment", "", func() { a.prose(ci.env) })
							}
							if len(iss.Subtasks) > 0 {
								section("Subtasks", strconv.Itoa(len(iss.Subtasks)), func() { a.refList(iss.Subtasks, nil) })
							}
							if len(iss.Links) > 0 {
								section("Linked issues", strconv.Itoa(len(iss.Links)), func() { a.linkList(iss.Links) })
							}
							if len(iss.WebLinks) > 0 {
								section("Web links", strconv.Itoa(len(iss.WebLinks)), func() { a.webLinks(iss.WebLinks) })
							}
							a.activity(iss, ci.comments)
						})
					})
				})
			})
			ui.DynamicOn(current, func(shape) {
				_, iss := issue()
				a.properties(iss)
			})
		})
	})
}

// issueKeys goes to the next and previous issue of the list the issue
// was opened from with J and K, in place of it, so that Back goes to the
// list, and back to the list with Escape.
func (a *App) issueKeys(r *ui.Route, key string) {
	path := r.Path()
	base := path[:strings.LastIndex(path, "/")]
	step := func(d int) {
		keys := a.lists[base]
		i := slices.Index(keys, key)
		t := a.tab()
		if t == nil || i < 0 || i+d < 0 || i+d >= len(keys) {
			return
		}
		next := keys[i+d]
		t.issue = next
		a.noteRecent(next)
		t.Router.Replace(base + "/" + next)
		a.save()
		a.changed()
	}
	ui.Shortcut(0, ui.KeyJ, func() { step(1) })
	ui.Shortcut(0, ui.KeyK, func() { step(-1) })
	ui.Shortcut(0, ui.KeyEscape, func() {
		if t := a.tab(); t != nil && base != "/issue" && t.Router.CanGoBack() {
			t.Router.Back()
			a.changed()
		}
	})
}

// issueWidth is the widest the issue's text runs, its padding included:
// wide enough to use a large window, short enough to read a line of.
const issueWidth = 1080

func (a *App) prose(md string) {
	if a.md == nil {
		a.md = &markdown.Options{Theme: &markdown.Theme{FontSize: 14}, OnLink: a.followLink}
	}
	markdown.View(md, a.md)
}

// followLink opens issue keys and links to this site's issues in Kite,
// and everything else in the browser.
func (a *App) followLink(u string) {
	defer a.changed()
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
		a.openURL(u)
	}
}

var (
	framed  = s.Of(s.Radius(10), s.BorderWidth(1), s.BorderColor(k.line), s.Overflow(s.Clip))
	refRow  = s.Of(s.Height(38), s.Padding(0, 12), s.Gap(10), s.Align(s.Center), hoverable)
	divided = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(k.line))
	oneLine = s.Of(s.SingleLine(true), s.Ellipsis("…"))
)

func (a *App) webLinks(links []jira.WebLink) {
	ui.Column().Style(framed).Children(func() {
		for i, l := range links {
			row := ui.Row().Role(ui.RoleLink).Label(l.Title).Tooltip(l.URL).Style(refRow)
			if i > 0 {
				row.Style(divided)
			}
			row.OnClick(func() { a.followLink(l.URL) })
			row.ContextMenu(func(m *ui.Menu) {
				m.Item("Open Link").OnClick(func() { a.followLink(l.URL) })
				m.Item("Copy Link").OnClick(func() { a.writeClipboard(l.URL) })
			})
			row.Children(func() {
				if l.Relation != "" {
					ui.Text(l.Relation).Style(s.FontSize(12), s.TextColor(k.textFaint), s.Width(96), s.NoShrink(true), oneLine)
				}
				ui.Icon(icon("globe")).Style(s.Width(13), s.Height(13), s.TextColor(k.textMuted))
				ui.Text(l.Title).Style(s.FontSize(13), s.TextColor(k.accent), oneLine, s.Grow(1), s.MinWidth(0))
				if l.Source != "" {
					ui.Text(l.Source).Style(s.FontSize(12), s.TextColor(k.textFaint), s.NoShrink(true))
				}
			})
		}
	})
}

func section(title, count string, body func()) {
	ui.Column().Style(s.Gap(10), s.Padding(26, 0, 0, 0)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(k.text))
			if count != "" {
				ui.Text(count).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(k.textMuted), s.Padding(1, 7), s.Radius(9), s.Background(k.well))
			}
		})
		body()
	})
}

// eyebrow is the issue's type and key over its summary. Where it sits,
// its project and epic, is on the toolbar.
func eyebrow(iss jira.Issue) {
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.Icon(typeIcon(iss.Type)).Style(s.Width(13), s.Height(13), s.TextColor(typeColor(iss.Type)))
		label := iss.Key
		if iss.Type != "" {
			label = iss.Type + " · " + iss.Key
		}
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(550), s.TextColor(k.textFaint))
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

func textLink(label string, size float32) ui.Element {
	return ui.Box().Role(ui.RoleLink).Label(label).Style(s.Cursor(s.CursorPointer), s.TextColor(k.textMuted), s.Hover(s.TextColor(k.accent))).
		Children(func() {
			ui.Text(label).Style(s.FontSize(size), s.FontWeight(550))
		})
}

func (a *App) refList(refs []jira.IssueRef, relation []string) {
	ui.Column().Style(framed).Children(func() {
		for i, r := range refs {
			row := ui.Row().Style(refRow)
			if i > 0 {
				row.Style(divided)
			}
			row.OnClick(a.act(func() { a.openIssue(r.Key, newTabClick()) }))
			a.issueMenu(row, r.Key, r.Summary)
			row.Children(func() {
				if relation != nil {
					ui.Text(relation[i]).Style(s.FontSize(12), s.TextColor(k.textFaint), s.Width(96), s.NoShrink(true), oneLine)
				}
				ui.Icon(typeIcon(r.Type)).Style(s.Width(13), s.Height(13), s.TextColor(typeColor(r.Type)))
				ui.Text(r.Key).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(k.textMuted), s.NoShrink(true), s.FontFeatures("tnum"))
				ui.Text(r.Summary).Style(s.FontSize(13), s.TextColor(k.text), oneLine, s.Grow(1), s.MinWidth(0))
				if r.Status != "" {
					fg, bg := statusColors(r.StatusCategory, r.Status)
					lozenge(r.Status, fg, bg)
				}
			})
		}
	})
}

func (a *App) linkList(links []jira.IssueLink) {
	refs := make([]jira.IssueRef, len(links))
	rel := make([]string, len(links))
	for i, l := range links {
		refs[i], rel[i] = l.IssueRef, l.Relation
	}
	a.refList(refs, rel)
}

func (a *App) activity(iss jira.Issue, bodies []string) {
	count := ""
	if iss.CommentTotal > 0 {
		count = strconv.Itoa(iss.CommentTotal)
	}
	ui.Box().Style(s.Height(1), s.Background(k.line), s.Margin(32, 0, 0, 0))
	section("Activity", count, func() {
		if len(iss.Comments) == 0 {
			ui.Text("No comments yet.").Style(s.FontSize(13), s.TextColor(k.textFaint))
			a.composer(iss.Key)
			return
		}
		ui.Column().Style(s.Gap(22), s.Padding(6, 0, 0, 0)).Children(func() {
			for i, com := range iss.Comments {
				body := ""
				if i < len(bodies) {
					body = bodies[i]
				}
				ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
					a.avatarOf(com.Author, com.Avatar, 30)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text(com.Author).Style(s.FontSize(13), s.FontWeight(650), s.TextColor(k.text))
							ui.Text(relTime(com.Created, time.Now())).Tooltip(com.Created.Local().Format("2 Jan 2006, 15:04")).
								Style(s.FontSize(12), s.TextColor(k.textFaint))
						})
						a.prose(body)
					})
				})
			}
		})
		a.composer(iss.Key)
	})
}

func (a *App) properties(iss jira.Issue) {
	ui.Column().Style(s.Width(sidePanelW), s.NoShrink(true), s.MinHeight(0), s.Background(k.well), s.BorderWidth(0, 0, 0, 1), s.BorderColor(k.line)).Children(func() {
		a.fieldFilter()
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(a.fields(iss))
	})
}

// fieldFilter narrows the side panel to the fields whose name has what
// is typed in it.
func (a *App) fieldFilter() {
	var in ui.Element
	field := ui.Row().Role(ui.RoleSearch).Style(s.Height(34), s.Margin(12, 12, 4, 12), s.Gap(8), s.Padding(0, 8, 0, 12), s.Radius(toolRadius),
		s.Align(s.Center), s.NoShrink(true), s.Background(k.card), s.Cursor(s.CursorText), s.BorderWidth(1), s.BorderColor(k.cardBorder),
		s.FocusWithin(s.BorderColor(k.accent), s.Shadow(s.BoxShadow{Spread: 2, Color: k.accent.Alpha(0.3)})))
	field.Children(func() {
		ui.Icon(icon("search")).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(k.textFaint))
		t := ui.TextInputBase(a.fieldQuery).Placeholder("Filter fields…")
		t.FocusRing(false).Ref(&in).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(k.text))
		t.OnShortcut(0, ui.KeyEscape, func() { a.fieldQuery.Set("") })
		ui.Show(func() bool { return a.fieldQuery.Get() != "" }, func() {
			iconButton("x", "Clear filter", 18, 10).OnClick(func() { a.fieldQuery.Set("") })
		})
	})
	field.OnClick(func() { in.Focus() })
}

// fieldShown reports whether a field named label passes the filter.
func (a *App) fieldShown(label string) bool {
	q := strings.ToLower(stringsTrim(a.fieldQuery.Peek()))
	return q == "" || strings.Contains(strings.ToLower(label), q)
}

func (a *App) fields(iss jira.Issue) func() {
	return func() {
		ui.Column().Selectable().Style(s.Padding(4, 12, 16, 12), s.Gap(10)).Children(func() {
			a.card("Details", func(prop propFn) {
				prop("Type", func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Icon(typeIcon(iss.Type)).Style(s.Width(14), s.Height(14), s.TextColor(typeColor(iss.Type)))
						value(iss.Type)
					})
				})
				prop("Status", func() {
					fg, bg := statusColors(iss.StatusCategory, iss.Status)
					lozenge(iss.Status, fg, bg)
				})
				if iss.Priority != "" {
					prop("Priority", func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Icon(priorityIcon(iss.Priority)).Style(s.Width(14), s.Height(14), s.TextColor(priorityColor(iss.Priority)))
							value(iss.Priority)
						})
					})
				}
				resolution := iss.Resolution
				if resolution == "" && iss.StatusCategory != "done" {
					resolution = "Unresolved"
				}
				if resolution != "" {
					prop("Resolution", func() { value(resolution) })
				}
				listProp(prop, "Components", iss.Components)
				listProp(prop, "Fix versions", iss.FixVersions)
				listProp(prop, "Affects", iss.Versions)
				if len(iss.Labels) > 0 {
					prop("Labels", func() { chips(iss.Labels) })
				}
			})
			a.card("People", func(prop propFn) {
				a.person(prop, "Assignee", assigneeLabel(iss), iss.AssigneeAvatar)
				if iss.Reporter != "" {
					a.person(prop, "Reporter", iss.Reporter, iss.ReporterAvatar)
				}
			})
			if iss.EpicKey != "" || iss.EpicName != "" || len(iss.Sprints) > 0 || iss.StoryPoints != "" || iss.Parent != nil {
				a.card("Planning", func(prop propFn) {
					if len(iss.Sprints) > 0 {
						prop("Sprint", func() { value(iss.Sprints[len(iss.Sprints)-1]) })
					}
					if iss.StoryPoints != "" {
						prop("Story points", func() {
							ui.Text(iss.StoryPoints).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(k.text), s.Padding(1, 8), s.Radius(9), s.Background(k.track))
						})
					}
					if iss.EpicKey != "" {
						prop("Epic", func() { a.refLink(iss.EpicKey) })
					}
					if iss.EpicName != "" {
						prop("Epic name", func() { value(iss.EpicName) })
					}
					if iss.Parent != nil {
						prop("Parent", func() { a.refLink(iss.Parent.Key) })
					}
				})
			}
			if iss.Estimate != "" || iss.Remaining != "" || iss.Spent != "" {
				a.card("Time tracking", func(prop propFn) {
					prop("", func() { timeBar(iss) })
					if iss.Estimate != "" {
						prop("Estimated", func() { value(iss.Estimate) })
					}
					if iss.Remaining != "" {
						prop("Remaining", func() { value(iss.Remaining) })
					}
					if iss.Spent != "" {
						prop("Logged", func() { value(iss.Spent) })
					}
				})
			}
			if len(iss.Extra) > 0 {
				a.card("More fields", func(prop propFn) {
					for _, f := range iss.Extra {
						prop(f.Name, func() { fieldValue(f) })
					}
				})
			}
			a.card("Dates", func(prop propFn) {
				dateProp(prop, "Created", iss.Created)
				dateProp(prop, "Updated", iss.Updated)
				if !iss.Due.IsZero() {
					prop("Due", func() {
						ink := k.text
						if iss.Due.Before(time.Now()) && iss.StatusCategory != "done" {
							ink = k.bad
						}
						ui.Text(iss.Due.Format("2 Jan 2006")).Style(s.FontSize(13), s.TextColor(ink))
					})
				}
			})
		})
	}
}

// facts are the few fields read first, as chips under the summary:
// status, who has it, how urgent, which sprint, how big.
func (a *App) facts(iss jira.Issue) {
	ui.Row().Style(s.Gap(8), s.Padding(12, 0, 0, 0), s.Wrap(true), s.Align(s.Center)).Children(func() {
		if iss.Status != "" {
			fg, bg := statusColors(iss.StatusCategory, iss.Status)
			fact(func() {
				ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(fg))
				ui.Text(iss.Status).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(fg))
			}).Style(s.Background(bg))
		}
		if who := assigneeLabel(iss); who != "" {
			fact(func() {
				a.avatarOf(who, iss.AssigneeAvatar, 18)
				ui.Text(who).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(k.textMuted))
			})
		}
		if iss.Priority != "" {
			fact(func() {
				ui.Icon(priorityIcon(iss.Priority)).Style(s.Width(12), s.Height(12), s.TextColor(priorityColor(iss.Priority)))
				ui.Text(iss.Priority).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(k.textMuted))
			})
		}
		if len(iss.Sprints) > 0 {
			fact(func() {
				ui.Icon(icon("kanban")).Style(s.Width(12), s.Height(12), s.TextColor(k.textMuted))
				ui.Text(iss.Sprints[len(iss.Sprints)-1]).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(k.textMuted))
			})
		}
		if iss.StoryPoints != "" {
			fact(func() {
				ui.Text(iss.StoryPoints+" points").Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(k.textMuted))
			})
		}
	})
}

func fact(body func()) ui.Element {
	return ui.Row().Style(s.Height(26), s.Padding(0, 10), s.Gap(6), s.Radius(7), s.Align(s.Center), s.Background(k.hover)).Children(body)
}

// propFn adds a field to a card. A field with no label is drawn across
// the card, and neither the filter nor hiding takes it away.
type propFn func(label string, build func())

// card is one group of the side panel. Its title folds it, a field's menu
// or hover button hides that field, and both are remembered. A card is
// made again as either changes.
func (a *App) card(title string, body func(prop propFn)) {
	look := func() string {
		a.watch()
		var b strings.Builder
		if slices.Contains(a.folded, title) {
			b.WriteString("folded")
		}
		for _, f := range a.hiddenFields {
			b.WriteString("\x00" + f)
		}
		b.WriteString("\x01" + a.fieldQuery.Get())
		return b.String()
	}
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.DynamicOn(look, func(string) {
			if !a.anyField(body) {
				return
			}
			folded := slices.Contains(a.folded, title) && stringsTrim(a.fieldQuery.Peek()) == ""
			chevron := "chevron-down"
			if folded {
				chevron = "chevron-right"
			}
			ui.Row().Role(ui.RoleButton).Label(title).Expanded(!folded).
				Style(s.Gap(4), s.Padding(0, 4), s.Align(s.Center), s.Cursor(s.CursorPointer)).
				OnClick(a.act(func() {
					a.folded = toggled(a.folded, title, !folded)
					a.save()
				})).
				Children(func() {
					ui.Icon(icon(chevron)).Style(s.Width(11), s.Height(11), s.TextColor(k.textFaint))
					ui.Text(title).Style(s.FontSize(11), s.FontWeight(650), s.TextColor(k.textFaint))
				})
			if folded {
				return
			}
			var hidden []string
			ui.Column().Style(s.Gap(1)).Children(func() {
				body(func(label string, build func()) {
					if label == "" {
						build()
						return
					}
					if slices.Contains(a.hiddenFields, label) {
						hidden = append(hidden, label)
						return
					}
					if !a.fieldShown(label) {
						return
					}
					a.propRow(label, build)
				})
				if len(hidden) == 0 {
					return
				}
				ui.Row().Style(s.Padding(4, 10, 2, 10)).Children(func() {
					ui.PopoverMenuButton(strconv.Itoa(len(hidden))+" hidden", func(m *ui.Menu) {
						for _, label := range hidden {
							m.Item("Show " + label).OnClick(a.act(func() {
								a.hiddenFields = toggled(a.hiddenFields, label, false)
								a.save()
							}))
						}
						m.Separator()
						m.Item("Show All").OnClick(a.act(func() {
							for _, label := range hidden {
								a.hiddenFields = toggled(a.hiddenFields, label, false)
							}
							a.save()
						}))
					}).Style(s.FontSize(11.5))
				})
			})
		})
	})
}

// anyField reports whether a card has a field the filter lets through.
func (a *App) anyField(body func(prop propFn)) bool {
	any := false
	body(func(label string, _ func()) {
		if label != "" && !slices.Contains(a.hiddenFields, label) && a.fieldShown(label) {
			any = true
		}
	})
	return any
}

func (a *App) propRow(label string, build func()) {
	hide := a.act(func() {
		a.hiddenFields = toggled(a.hiddenFields, label, true)
		a.save()
	})
	hovered := ui.NewSignal(false)
	row := ui.Row().Style(s.Gap(10), s.Padding(5, 4, 5, 10), s.MinHeight(32), s.Radius(7), s.Align(s.Center), s.Hover(s.Background(k.hover)), quick)
	row.OnHover(hovered.Set)
	row.ContextMenu(func(m *ui.Menu) {
		m.EditItems()
		m.Separator()
		m.Item("Hide " + label).OnClick(hide)
	})
	row.Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(k.textFaint), s.Width(92), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Start)).Children(build)
		ui.Show(hovered, func() {
			iconButton("eye-off", "Hide "+label, 20, 11).Tooltip("Hide this field").OnClick(hide)
		}, func() {
			ui.Box().Style(s.Width(20), s.Height(20), s.NoShrink(true))
		})
	})
}

func value(text string) {
	ui.Text(text).Style(s.FontSize(13), s.TextColor(k.text))
}

func listProp(prop propFn, label string, list []string) {
	if len(list) > 0 {
		prop(label, func() { value(strings.Join(list, ", ")) })
	}
}

func chips(list []string) {
	ui.Row().Style(s.Gap(4), s.Wrap(true)).Children(func() {
		for _, item := range list {
			ui.Text(item).Style(s.FontSize(11.5), s.TextColor(k.textMuted), s.Padding(2, 7), s.Radius(5), s.Background(k.track))
		}
	})
}

func (a *App) person(prop propFn, label, name, avatar string) {
	prop(label, func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			a.avatarOf(name, avatar, 22)
			ui.Text(name).Style(s.FontSize(13), s.TextColor(k.text), oneLine)
		})
	})
}

func dateProp(prop propFn, label string, t time.Time) {
	if t.IsZero() {
		return
	}
	prop(label, func() {
		ui.Text(relTime(t, time.Now())).Tooltip(t.Local().Format("2 Jan 2006, 15:04")).Style(s.FontSize(13), s.TextColor(k.text))
	})
}

// refLink is another issue by its key, with its summary once that is on
// hand.
func (a *App) refLink(key string) {
	summary := ui.NewMemo(func() string {
		a.watch()
		ci, _ := a.issueCached(key, false)
		return ci.iss.Summary
	})
	b := ui.Column().Role(ui.RoleLink).Label(key).Style(s.Gap(2), s.Cursor(s.CursorPointer), s.TextColor(k.accent), s.Hover(s.Opacity(0.75)))
	b.OnClick(a.act(func() { a.openIssue(key, newTabClick()) }))
	b.ContextMenu(func(m *ui.Menu) {
		m.Item("Open").OnClick(a.act(func() { a.openIssue(key, false) }))
		m.Item("Open in New Tab").OnClick(a.act(func() { a.openIssue(key, true) }))
		m.Separator()
		m.Item("Copy Key").OnClick(func() { a.writeClipboard(key) })
		if text := summary.Peek(); text != "" {
			m.Item("Copy Summary").OnClick(func() { a.writeClipboard(text) })
		}
	})
	b.Children(func() {
		ui.Text(key).Style(s.FontSize(13), s.FontWeight(600))
		ui.Show(func() bool { return summary.Get() != "" }, func() {
			ui.Text(summary).Style(s.FontSize(12.5), s.TextColor(k.text), s.MaxLines(2))
		})
	})
}

func timeBar(iss jira.Issue) {
	total := max(iss.EstimateSec, iss.SpentSec)
	if total <= 0 || iss.SpentSec <= 0 {
		return
	}
	frac := float32(iss.SpentSec) / float32(total)
	ink := k.accent
	if iss.EstimateSec > 0 && iss.SpentSec > iss.EstimateSec {
		ink = k.warn
	}
	ui.Box().Style(s.Height(6), s.Margin(8, 10, 4, 10), s.Radius(3), s.Background(k.track)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * frac, H: r.H}, ink, 3)
	})
}

// fieldValue shows a custom field. Test management fields such as Xray's
// Requirement Status say OK or NOK, which read better as a colored lozenge.
func fieldValue(f jira.Field) {
	switch strings.ToUpper(f.Value) {
	case "OK", "PASS", "PASSED":
		lozenge(f.Value, k.good, k.good.Alpha(0.14))
	case "NOK", "FAIL", "FAILED":
		lozenge(f.Value, k.bad, k.bad.Alpha(0.14))
	case "NOTRUN", "UNCOVERED", "TODO":
		lozenge(f.Value, k.neutral, k.neutral.Alpha(0.14))
	default:
		value(f.Value)
	}
}

func fmtInt(n int) string { return strconv.Itoa(n) }
