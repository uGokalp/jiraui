package main

import (
	"fmt"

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
		})
	})
}

func (a *App) secretPlaceholder() string {
	if a.secret != "" {
		return "Saved. Type to replace it"
	}
	return ""
}
