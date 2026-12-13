package main

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	settingsW    = 720
	settingLabel = 240
)

func (a *App) settingsPage() {
	if !a.drafting {
		a.prepareDrafts()
	}
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Justify(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MaxWidth(settingsW), s.Padding(28, 28, 56, 28), s.Gap(28)).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text("Settings").Style(s.FontSize(24), s.FontWeight(680), s.TextColor(k.text))
					ui.Text("How Kite signs in to Jira, what the sidebar lists, and how the window looks.").Style(s.FontSize(13), s.TextColor(k.textMuted))
				})
				a.accountCard()
				a.connection()
				settingsGroup("Window", func() {
					settingRow("Appearance", "Follow the system, or keep Kite light or dark.", func() {
						ui.Segmented(a.appearIdx, "System", "Light", "Dark")
					})
					ui.Watch(a.appearIdx.Get, func(i, _ int) {
						if want := []string{"", "light", "dark"}[i]; want != a.appearance {
							a.setAppearance(want)
						}
					})
					settingRow("Requests at once", "One lane stays free for the page you are looking at.", a.lanesStepper)
				})
				a.sidebarChoices()
				a.commandLineSection()
				a.updatesSection()
			})
		})
	})
}

// settingsGroup is a titled card of settings, one row under another.
func settingsGroup(title string, body func()) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Text(title).Style(s.FontSize(12.5), s.FontWeight(650), s.TextColor(k.textMuted), s.Padding(0, 4))
		ui.Column().Style(s.Radius(12), s.Background(k.group), s.BorderWidth(1), s.BorderColor(k.line), s.Overflow(s.Clip)).Children(func() {
			// Each row draws the line above it; the first one's is under the edge.
			ui.Column().Style(s.Margin(-1, 0, 0, 0)).Children(body)
		})
	})
}

// settingRow is one setting: what it is on the left, its control on the
// right.
func settingRow(label, about string, control func()) {
	ui.Row().Style(s.Padding(12, 16), s.MinHeight(56), s.Gap(16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(k.line)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(550), s.TextColor(k.text))
			if about != "" {
				ui.Text(about).Style(s.FontSize(12), s.TextColor(k.textMuted))
			}
		})
		ui.Row().Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(control)
	})
}

// fieldRow is a setting typed in: the field takes the room on the right.
func fieldRow(label, about string, field func()) {
	ui.Row().Style(s.Padding(12, 16), s.MinHeight(56), s.Gap(16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(k.line)).Children(func() {
		ui.Column().Style(s.Width(settingLabel), s.NoShrink(true), s.Gap(2)).Children(func() {
			ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(550), s.TextColor(k.text))
			if about != "" {
				ui.Text(about).Style(s.FontSize(12), s.TextColor(k.textMuted))
			}
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(field)
	})
}

// accountCard says who Kite is signed in as, and to which site.
func (a *App) accountCard() {
	who := ui.NewMemo(func() footer {
		a.watch()
		f := footer{who: "Mira Chen", site: "The sample site", avatar: a.me.Avatar}
		if a.me.Display != "" {
			f.who = a.me.Display
		}
		if !a.sample && a.baseURL != "" {
			f.site = a.baseURL
			if a.me.Display == "" {
				f.who = "Not signed in"
			}
		}
		return f
	})
	ui.Row().Style(s.Padding(16), s.Gap(14), s.Align(s.Center), s.Radius(12), s.Background(k.group), s.BorderWidth(1), s.BorderColor(k.line)).Children(func() {
		ui.DynamicOn(who.Get, func(f footer) {
			a.avatarOf(f.who, f.avatar, 40)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(f.who).Style(s.FontSize(15), s.FontWeight(650), s.TextColor(k.text), oneLine)
				ui.Text(f.site).Style(s.FontSize(12.5), s.TextColor(k.textMuted), oneLine)
			})
		})
		ui.DynamicOn(func() bool { a.watch(); return a.sample || a.baseURL == "" }, func(sample bool) {
			if sample {
				lozenge("Sample", k.warn, k.warn.Alpha(0.14))
				return
			}
			lozenge("Connected", k.good, k.good.Alpha(0.14))
		})
	})
}

// connection is the site and the sign-in, sent with Connect.
func (a *App) connection() {
	settingsGroup("Jira site", func() {
		fieldRow("Site", "The address you open in a browser.", func() {
			ui.TextInput(a.draftURL).Placeholder("https://jira.example.com")
		})
		settingRow("Sign in", "A personal access token is the usual way. It stays in the keychain.", func() {
			ui.Segmented(a.authIdx, "Personal token", "Username and password")
		})
		secret := func() string { a.watch(); return a.secretPlaceholder() }
		ui.Show(func() bool { return a.authIdx.Get() == 1 }, func() {
			fieldRow("Username", "", func() {
				ui.TextInput(a.draftUser).Placeholder("you")
			})
			fieldRow("Password", "", func() {
				ui.TextInput(a.draftSecret).Password(true).Placeholder(secret)
			})
		}, func() {
			fieldRow("Personal access token", "Profile, Personal Access Tokens, on your Jira site.", func() {
				ui.TextInput(a.draftSecret).Password(true).Placeholder(secret)
			})
		})
		fieldRow("Company certificate", "Only if a proxy signs HTTPS.", func() {
			ui.TextInput(a.draftCA).Placeholder("Optional path to a PEM file")
		})
		busy := func() bool { a.watch(); return a.busy }
		ui.Row().Style(s.Padding(12, 16), s.Gap(8), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(k.line)).Children(func() {
			ui.Text(func() string { a.watch(); return a.formErr }).Style(s.FontSize(12.5), s.TextColor(k.bad), s.Grow(1), s.Shrink(1), s.MinWidth(0))
			ui.Button("Use the sample site").Disabled(busy).OnClick(a.act(a.disconnect))
			ui.PrimaryButton(func() string {
				if busy() {
					return "Connecting"
				}
				return "Connect"
			}).Disabled(busy).OnClick(a.act(a.connect))
		})
	})
}

// lanesStepper sets how many requests go to the site at once.
func (a *App) lanesStepper() {
	ui.Row().Style(s.Height(30), s.Padding(0, 2), s.Gap(2), s.Align(s.Center), s.Radius(8), s.Background(k.track)).Children(func() {
		iconButton("minus", "Fewer requests", 26, 12).Style(s.Dynamic(func() s.Attr {
			a.watch()
			if a.draftLanes <= 1 {
				return s.Opacity(0.35)
			}
			return s.Opacity(1)
		})).OnClick(a.act(func() { a.draftLanes = max(a.draftLanes-1, 1) }))
		ui.Text(func() string { a.watch(); return strconv.Itoa(a.draftLanes) }).
			Style(s.FontSize(13.5), s.FontWeight(650), s.TextColor(k.text), s.MinWidth(22), s.TextAlign(s.Center), s.FontFeatures("tnum"))
		iconButton("plus", "More requests", 26, 12).Style(s.Dynamic(func() s.Attr {
			a.watch()
			if a.draftLanes >= 8 {
				return s.Opacity(0.35)
			}
			return s.Opacity(1)
		})).OnClick(a.act(func() { a.draftLanes = min(a.draftLanes+1, 8) }))
	})
}

func (a *App) secretPlaceholder() string {
	if a.secret != "" {
		return "Saved. Type to replace it"
	}
	return ""
}

// sideChoice is an item the sidebar may list: a project, a board to
// follow or a filter, by kind, and whether it is left out.
type sideChoice struct {
	kind, id      string
	label, detail string
	hidden        bool
}

func (c sideChoice) key() string { return c.kind + c.id }

func (a *App) choices(kind string) []sideChoice {
	var out []sideChoice
	switch kind {
	case "p":
		cp, _ := a.projectsCached(false)
		for _, p := range cp.list {
			out = append(out, sideChoice{kind: kind, id: p.Key, label: p.Name, detail: p.Key, hidden: a.projectHidden(p.Key)})
		}
	case "b":
		cb, _ := a.boardsCached(false)
		for _, b := range cb.list {
			out = append(out, sideChoice{kind: kind, id: strconv.Itoa(b.ID), label: b.Name, detail: b.ProjectKey, hidden: !a.boardFollowed(b.ID)})
		}
	case "f":
		cf, _ := a.filtersCached(false)
		for _, f := range cf.list {
			out = append(out, sideChoice{kind: kind, id: f.ID, label: f.Name, hidden: a.filterHidden(f.ID)})
		}
	}
	// What the sidebar shows first, then what is in use: of projects
	// their key, of boards their project's.
	ranks := a.projectRanks()
	slices.SortStableFunc(out, func(x, y sideChoice) int {
		if x.hidden != y.hidden {
			if x.hidden {
				return 1
			}
			return -1
		}
		return 0
	})
	shown := slices.IndexFunc(out, func(c sideChoice) bool { return c.hidden })
	if shown < 0 {
		shown = len(out)
	}
	rankKey := func(c sideChoice) string {
		if c.kind == "f" {
			return ""
		}
		return c.detail
	}
	byRank(out[:shown], ranks, rankKey)
	byRank(out[shown:], ranks, rankKey)
	return out
}

// hide leaves the items out of the sidebar, or lists them again.
func (a *App) hide(items []sideChoice, hide bool) {
	h := a.hiddenNow()
	for _, c := range items {
		switch c.kind {
		case "p":
			h.Projects = toggled(h.Projects, c.id, hide)
		case "b":
			id, _ := strconv.Atoi(c.id)
			h.Follow = toggled(h.Follow, id, !hide)
		case "f":
			h.Filters = toggled(h.Filters, c.id, hide)
		}
	}
	a.setHidden(h)
}

// sidebarChoices lets the sidebar list only the projects, boards and
// filters in use. Sprints load only for the boards that stay.
func (a *App) sidebarChoices() {
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Padding(0, 4), s.Gap(12), s.Align(s.End)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text("Sidebar").Style(s.FontSize(12.5), s.FontWeight(650), s.TextColor(k.textMuted))
				ui.Text("Active sprints are the ones your issues are in, plus the active sprint of each board you follow.").
					Style(s.FontSize(12), s.TextColor(k.textFaint))
			})
		})
		ui.SearchField(a.sideQuery).Placeholder("Find a project, board or filter")
		a.choiceGroup("Projects", "p")
		a.choiceGroup("Boards to follow", "b")
		a.choiceGroup("Filters", "f")
	})
}

type choiceView struct {
	all, matches []sideChoice
	shown        int
}

func (a *App) choiceGroup(title, kind string) {
	view := ui.NewMemoFunc(func() choiceView {
		a.watch()
		q := stringsTrim(a.sideQuery.Get())
		var v choiceView
		v.all = a.choices(kind)
		for _, it := range v.all {
			if !it.hidden {
				v.shown++
			}
			if q == "" || containsFold(it.label, q) || containsFold(it.detail, q) {
				v.matches = append(v.matches, it)
			}
		}
		return v
	}, nil)
	ui.Show(func() bool { return len(view.Get().all) > 0 }, func() {
		ui.Column().Style(s.Radius(12), s.Background(k.group), s.BorderWidth(1), s.BorderColor(k.line), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Padding(10, 12, 10, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(k.text))
				ui.Text(func() string {
					v := view.Get()
					return fmt.Sprintf("%d of %d shown", v.shown, len(v.all))
				}).Style(s.FontSize(12), s.TextColor(k.textFaint), s.Grow(1))
				smallButton("Show all").OnClick(a.act(func() { a.hide(view.Peek().matches, false) }))
				smallButton("Hide all").OnClick(a.act(func() { a.hide(view.Peek().matches, true) }))
			})
			ui.ScrollView().Style(s.MaxHeight(264)).Children(func() {
				ui.Column().Children(func() {
					ui.Show(func() bool { return len(view.Get().matches) == 0 }, func() {
						ui.Text("No matches").Style(s.FontSize(12.5), s.TextColor(k.textFaint), s.Padding(12, 16), s.BorderWidth(1, 0, 0, 0), s.BorderColor(k.line))
					})
					ui.For(func() []sideChoice { return view.Get().matches }, func(c sideChoice) string { return c.key() + strconv.FormatBool(c.hidden) }, func(c sideChoice) {
						on := ui.NewSignal(!c.hidden)
						ui.Row().Style(s.Padding(8, 16), s.MinHeight(44), s.Gap(10), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(k.line)).Children(func() {
							ui.Text(c.label).Style(s.FontSize(13.5), s.TextColor(k.text), oneLine, s.Shrink(1), s.MinWidth(0))
							if c.detail != "" && c.detail != c.label {
								ui.Text(c.detail).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(k.textFaint), s.Padding(1, 6), s.Radius(5), s.Background(k.track), s.NoShrink(true))
							}
							ui.Spacer()
							ui.Switch(on, "").Label(c.label)
						})
						ui.Watch(on.Get, func(v, _ bool) {
							if v == c.hidden {
								a.hide([]sideChoice{c}, !v)
								a.changed()
							}
						})
					})
				})
			})
		})
	})
}

// smallButton is a quiet button in a card's header.
func smallButton(label string) ui.Element {
	return ui.Box().Role(ui.RoleButton).Label(label).
		Style(s.Height(26), s.Padding(0, 10), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.Background(k.track), hoverable).
		Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(550), s.TextColor(k.text))
		})
}

func (a *App) commandLineSection() {
	writes := ui.NewSignal(a.cliWrites)
	ui.Watch(writes.Get, func(v, _ bool) {
		if v != a.cliWrites {
			a.cliWrites = v
			a.save()
		}
	})
	settingsGroup("Command line", func() {
		settingRow("The kite command", "Reads this site from a terminal, for scripts and coding agents, with this sign-in.", func() {
			ui.Button("Install Command Line Tool").OnClick(func() { cmdInstallCLI.Run(a) })
		})
		settingRow("Let kite change issues", "Comment, move, assign and edit. Off, kite only reads, and --dry-run shows what it would do.", func() {
			ui.Switch(writes, "").Label("Let kite change issues")
		})
	})
}

func (a *App) updatesSection() {
	if !a.updatesOn {
		return
	}
	settingsGroup("Updates", func() {
		ui.Row().Style(s.Padding(12, 16), s.MinHeight(56), s.Gap(16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(k.line)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text("Kite "+mygo.App.Version()).Style(s.FontSize(13.5), s.FontWeight(550), s.TextColor(k.text))
				ui.Text(func() string {
					a.watch()
					if a.updateVersion != "" {
						return "Version " + a.updateVersion + " is ready to install."
					}
					return "Checks for a new version in the background."
				}).Style(s.FontSize(12), s.TextColor(k.textMuted))
			})
			ui.Button("Check for Updates").OnClick(func() { cmdUpdates.Run(a) })
		})
	})
}
