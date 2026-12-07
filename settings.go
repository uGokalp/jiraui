package main

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) settingsPage(c *ui.Context, k *colors) {
	if !a.drafting {
		a.prepareDrafts()
	}
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Padding(20, 28, 40, 28).Gap(16).MaxWidth(640).Children(func() {
			ui.Text(c, "Connect").FontSize(22).FontWeight(680).TextColor(k.text)
			ui.Text(c, "Jira Data Center, or Server, over REST API v2. A personal access token is the usual sign-in. The token stays in the system keychain.").FontSize(13).TextColor(k.textMuted)
			ui.Field(c, "Site", func() {
				ui.TextInput(c, &a.draftURL).Placeholder("https://jira.example.com")
			}).Description("The address you open in a browser, including a context path if there is one.")
			ui.Text(c, "Sign in").FontSize(12).FontWeight(650).TextColor(k.textMuted)
			ui.Segmented(c, &a.authIdx, "Personal token", "Username and password")
			if a.authIdx == 0 {
				a.draftAuth = "bearer"
			} else {
				a.draftAuth = "basic"
			}
			if a.draftAuth == "basic" {
				ui.Field(c, "Username", func() {
					ui.TextInput(c, &a.draftUser).Placeholder("you")
				})
				ui.Field(c, "Password", func() {
					ui.TextInput(c, &a.draftSecret).Password().Placeholder(a.secretPlaceholder())
				})
			} else {
				ui.Field(c, "Personal access token", func() {
					ui.TextInput(c, &a.draftSecret).Password().Placeholder(a.secretPlaceholder())
				}).Description("Profile, Personal Access Tokens, on your Jira site. Sent as a bearer token.")
			}
			ui.Field(c, "Company certificate", func() {
				ui.TextInput(c, &a.draftCA).Placeholder("Optional path to a PEM file")
			}).Description("Only if a proxy signs HTTPS with a certificate this computer does not already trust.")
			ui.Text(c, "Requests at once").FontSize(12).FontWeight(650).TextColor(k.textMuted)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, "Fewer requests").Disabled(a.draftLanes <= 1).Clicked() {
					a.draftLanes--
				}
				ui.Text(c, fmt.Sprintf("%d", a.draftLanes)).FontSize(14).FontWeight(650).TextColor(k.text)
				if ui.Button(c, "More requests").Disabled(a.draftLanes >= 8).Clicked() {
					a.draftLanes++
				}
				ui.Text(c, "One lane stays free for the page you are looking at.").FontSize(12).TextColor(k.textFaint).Shrink(1)
			})
			ui.Text(c, "Appearance").FontSize(12).FontWeight(650).TextColor(k.textMuted)
			ui.Segmented(c, &a.appearIdx, "System", "Light", "Dark")
			if want := []string{"", "light", "dark"}[a.appearIdx]; want != a.appearance {
				a.setAppearance(want)
			}
			if a.formErr != "" {
				ui.Text(c, a.formErr).FontSize(13).TextColor(k.bad)
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				label := "Connect"
				if a.busy {
					label = "Connecting"
				}
				if ui.PrimaryButton(c, label).Disabled(a.busy).Clicked() {
					a.connect()
				}
				if ui.Button(c, "Use the sample site").Disabled(a.busy).Clicked() {
					a.disconnect()
				}
			})
			if !a.sample && a.baseURL != "" {
				ui.Text(c, "Connected to "+a.baseURL).FontSize(12).TextColor(k.textFaint)
			}
			ui.Box(c).Height(1).Background(k.line).Margin(12, 0)
			a.sidebarChoices(c, k)
			a.commandLineSection(c, k)
			a.updatesSection(c, k)
		})
	})
}

func (a *App) secretPlaceholder() string {
	if a.secret != "" {
		return "Saved. Type to replace it"
	}
	return ""
}

type sideChoice struct {
	key, label, detail string
	hidden             bool
	set                func(hide bool)
}

// sidebarChoices lets the sidebar list only the projects, boards and
// filters in use. Sprints load only for the boards that stay.
func (a *App) sidebarChoices(c *ui.Context, k *colors) {
	ui.Text(c, "Sidebar").FontSize(12).FontWeight(650).TextColor(k.textMuted)
	ui.Text(c, "Choose what the sidebar lists. Active sprints are the ones your issues are in, plus the active sprint of each board you follow.").FontSize(12).TextColor(k.textFaint)
	ui.SearchField(c, &a.sideQuery).Placeholder("Find a project, board or filter")
	h := a.hiddenNow()

	cp, _ := a.projectsCached(false)
	projects := make([]sideChoice, 0, len(cp.list))
	for _, p := range cp.list {
		key := p.Key
		projects = append(projects, sideChoice{key: "p" + key, label: p.Name, detail: key, hidden: a.projectHidden(key), set: func(hide bool) {
			h.Projects = toggled(h.Projects, key, hide)
		}})
	}
	cb, _ := a.boardsCached(false)
	boards := make([]sideChoice, 0, len(cb.list))
	for _, b := range cb.list {
		id := b.ID
		boards = append(boards, sideChoice{key: "b" + strconv.Itoa(id), label: b.Name, detail: b.ProjectKey, hidden: !a.boardFollowed(id), set: func(hide bool) {
			h.Follow = toggled(h.Follow, id, !hide)
		}})
	}
	cf, _ := a.filtersCached(false)
	filters := make([]sideChoice, 0, len(cf.list))
	for _, f := range cf.list {
		id := f.ID
		filters = append(filters, sideChoice{key: "f" + id, label: f.Name, hidden: a.filterHidden(id), set: func(hide bool) {
			h.Filters = toggled(h.Filters, id, hide)
		}})
	}

	changed := false
	for _, g := range []struct {
		title string
		items []sideChoice
	}{{"Projects", projects}, {"Boards to follow", boards}, {"Filters", filters}} {
		if a.choiceGroup(c, k, g.title, g.items) {
			changed = true
		}
	}
	if changed {
		a.setHidden(h)
	}
}

func (a *App) choiceGroup(c *ui.Context, k *colors, title string, items []sideChoice) bool {
	if len(items) == 0 {
		return false
	}
	q := stringsTrim(a.sideQuery)
	shown, matches := 0, items[:0:0]
	for _, it := range items {
		if !it.hidden {
			shown++
		}
		if q == "" || containsFold(it.label, q) || containsFold(it.detail, q) {
			matches = append(matches, it)
		}
	}
	changed := false
	ui.Column(c.Key(title)).Gap(6).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(k.text)
			ui.Text(c, fmt.Sprintf("%d of %d shown", shown, len(items))).FontSize(12).TextColor(k.textFaint).Grow(1)
			if textButton(c, k, "Show all").Clicked() {
				for _, it := range matches {
					it.set(false)
				}
				changed = true
			}
			if textButton(c, k, "Hide all").Clicked() {
				for _, it := range matches {
					it.set(true)
				}
				changed = true
			}
		})
		ui.Scroll(c).MaxHeight(220).Radius(8).Border(1, k.line).Children(func() {
			ui.Column(c).Padding(6, 10).Gap(2).Children(func() {
				if len(matches) == 0 {
					ui.Text(c, "No matches").FontSize(12).TextColor(k.textFaint).Padding(4, 0)
				}
				for _, it := range matches {
					on := !it.hidden
					label := it.label
					if it.detail != "" && it.detail != it.label {
						label += "  ·  " + it.detail
					}
					if ui.Checkbox(c.Key(it.key), &on, label).Changed() {
						it.set(!on)
						changed = true
					}
				}
			})
		})
	})
	return changed
}

func (a *App) commandLineSection(c *ui.Context, k *colors) {
	ui.Box(c).Height(1).Background(k.line).Margin(12, 0)
	ui.Text(c, "Command line").FontSize(12).FontWeight(650).TextColor(k.textMuted)
	ui.Text(c, "kite reads this site from a terminal, for scripts and coding agents, with this sign-in.").FontSize(13).TextColor(k.text)
	if ui.Checkbox(c.Key("cli-writes"), &a.cliWrites, "Let kite change issues: comment, move, assign and edit").Changed() {
		a.save()
	}
	ui.Text(c, "Off, kite only reads. An agent can still show the change it would make with --dry-run.").FontSize(12).TextColor(k.textFaint)
	if ui.Button(c, "Install Command Line Tool").Clicked() {
		cmdInstallCLI.Run(a)
	}
}

func (a *App) updatesSection(c *ui.Context, k *colors) {
	if !a.updatesOn {
		return
	}
	ui.Box(c).Height(1).Background(k.line).Margin(12, 0)
	ui.Text(c, "Updates").FontSize(12).FontWeight(650).TextColor(k.textMuted)
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		label := "Kite " + mygo.App.Version()
		if a.updateVersion != "" {
			label += ". Version " + a.updateVersion + " is available."
		}
		ui.Text(c, label).FontSize(13).TextColor(k.text).Grow(1)
		if ui.Button(c, "Check for Updates").Clicked() {
			cmdUpdates.Run(a)
		}
	})
}
