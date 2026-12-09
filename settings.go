package main

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	heading = s.Of(s.FontSize(12), s.FontWeight(650), s.TextColor(k.textMuted))
	rule    = s.Of(s.Height(1), s.Background(k.line), s.Margin(12, 0))
)

func (a *App) settingsPage() {
	if !a.drafting {
		a.prepareDrafts()
	}
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Padding(20, 28, 40, 28), s.Gap(16), s.MaxWidth(640)).Children(func() {
			ui.Text("Connect").Style(s.FontSize(22), s.FontWeight(680), s.TextColor(k.text))
			ui.Text("Jira Data Center, or Server, over REST API v2. A personal access token is the usual sign-in. The token stays in the system keychain.").
				Style(s.FontSize(13), s.TextColor(k.textMuted))
			ui.Field("Site", func() {
				ui.TextInput(a.draftURL).Placeholder("https://jira.example.com")
			}).Description("The address you open in a browser, including a context path if there is one.")
			ui.Text("Sign in").Style(heading)
			ui.Segmented(a.authIdx, "Personal token", "Username and password")
			secret := func() string { a.watch(); return a.secretPlaceholder() }
			ui.Show(func() bool { return a.authIdx.Get() == 1 }, func() {
				ui.Field("Username", func() {
					ui.TextInput(a.draftUser).Placeholder("you")
				})
				ui.Field("Password", func() {
					ui.TextInput(a.draftSecret).Password(true).Placeholder(secret)
				})
			}, func() {
				ui.Field("Personal access token", func() {
					ui.TextInput(a.draftSecret).Password(true).Placeholder(secret)
				}).Description("Profile, Personal Access Tokens, on your Jira site. Sent as a bearer token.")
			})
			ui.Field("Company certificate", func() {
				ui.TextInput(a.draftCA).Placeholder("Optional path to a PEM file")
			}).Description("Only if a proxy signs HTTPS with a certificate this computer does not already trust.")
			ui.Text("Requests at once").Style(heading)
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Button("Fewer requests").Disabled(func() bool { a.watch(); return a.draftLanes <= 1 }).
					OnClick(a.act(func() { a.draftLanes = max(a.draftLanes-1, 1) }))
				ui.Text(func() string { a.watch(); return strconv.Itoa(a.draftLanes) }).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(k.text))
				ui.Button("More requests").Disabled(func() bool { a.watch(); return a.draftLanes >= 8 }).
					OnClick(a.act(func() { a.draftLanes = min(a.draftLanes+1, 8) }))
				ui.Text("One lane stays free for the page you are looking at.").Style(s.FontSize(12), s.TextColor(k.textFaint), s.Shrink(1))
			})
			ui.Text("Appearance").Style(heading)
			ui.Segmented(a.appearIdx, "System", "Light", "Dark")
			ui.Watch(a.appearIdx.Get, func(i, _ int) {
				if want := []string{"", "light", "dark"}[i]; want != a.appearance {
					a.setAppearance(want)
				}
			})
			ui.Show(func() bool { a.watch(); return a.formErr != "" }, func() {
				ui.Text(func() string { a.watch(); return a.formErr }).Style(s.FontSize(13), s.TextColor(k.bad))
			})
			busy := func() bool { a.watch(); return a.busy }
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.PrimaryButton(func() string {
					if busy() {
						return "Connecting"
					}
					return "Connect"
				}).Disabled(busy).OnClick(a.act(a.connect))
				ui.Button("Use the sample site").Disabled(busy).OnClick(a.act(a.disconnect))
			})
			ui.Show(func() bool { a.watch(); return !a.sample && a.baseURL != "" }, func() {
				ui.Text(func() string { a.watch(); return "Connected to " + a.baseURL }).Style(s.FontSize(12), s.TextColor(k.textFaint))
			})
			ui.Box().Style(rule)
			a.sidebarChoices()
			a.commandLineSection()
			a.updatesSection()
		})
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
	ui.Text("Sidebar").Style(heading)
	ui.Text("Choose what the sidebar lists. Active sprints are the ones your issues are in, plus the active sprint of each board you follow.").
		Style(s.FontSize(12), s.TextColor(k.textFaint))
	ui.SearchField(a.sideQuery).Placeholder("Find a project, board or filter")
	a.choiceGroup("Projects", "p")
	a.choiceGroup("Boards to follow", "b")
	a.choiceGroup("Filters", "f")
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
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(k.text))
				ui.Text(func() string {
					v := view.Get()
					return fmt.Sprintf("%d of %d shown", v.shown, len(v.all))
				}).Style(s.FontSize(12), s.TextColor(k.textFaint), s.Grow(1))
				textButton("Show all").OnClick(a.act(func() { a.hide(view.Peek().matches, false) }))
				textButton("Hide all").OnClick(a.act(func() { a.hide(view.Peek().matches, true) }))
			})
			ui.ScrollView().Style(s.MaxHeight(220), s.Radius(8), s.BorderWidth(1), s.BorderColor(k.line)).Children(func() {
				ui.Column().Style(s.Padding(6, 10), s.Gap(2)).Children(func() {
					ui.Show(func() bool { return len(view.Get().matches) == 0 }, func() {
						ui.Text("No matches").Style(s.FontSize(12), s.TextColor(k.textFaint), s.Padding(4, 0))
					})
					ui.For(func() []sideChoice { return view.Get().matches }, func(c sideChoice) string { return c.key() + strconv.FormatBool(c.hidden) }, func(c sideChoice) {
						label := c.label
						if c.detail != "" && c.detail != c.label {
							label += "  ·  " + c.detail
						}
						on := ui.NewSignal(!c.hidden)
						ui.Checkbox(on, label)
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

func (a *App) commandLineSection() {
	ui.Box().Style(rule)
	ui.Text("Command line").Style(heading)
	ui.Text("kite reads this site from a terminal, for scripts and coding agents, with this sign-in.").Style(s.FontSize(13), s.TextColor(k.text))
	writes := ui.NewSignal(a.cliWrites)
	ui.Checkbox(writes, "Let kite change issues: comment, move, assign and edit")
	ui.Watch(writes.Get, func(v, _ bool) {
		if v != a.cliWrites {
			a.cliWrites = v
			a.save()
		}
	})
	ui.Text("Off, kite only reads. An agent can still show the change it would make with --dry-run.").Style(s.FontSize(12), s.TextColor(k.textFaint))
	ui.Button("Install Command Line Tool").OnClick(func() { cmdInstallCLI.Run(a) })
}

func (a *App) updatesSection() {
	if !a.updatesOn {
		return
	}
	ui.Box().Style(rule)
	ui.Text("Updates").Style(heading)
	ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(func() string {
			a.watch()
			label := "Kite " + mygo.App.Version()
			if a.updateVersion != "" {
				label += ". Version " + a.updateVersion + " is available."
			}
			return label
		}).Style(s.FontSize(13), s.TextColor(k.text), s.Grow(1))
		ui.Button("Check for Updates").OnClick(func() { cmdUpdates.Run(a) })
	})
}
