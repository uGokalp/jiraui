package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"kite/internal/jira"
)

func (a *App) issuePage(c *ui.Context, k *colors, r *ui.Route, key string) {
	key = strings.ToUpper(key)
	r.Title(key)
	force := a.refreshPage
	a.refreshPage = false
	iss, e := a.issue(key, force)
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
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Padding(18, 28, 32, 28).Gap(14).MaxWidth(820).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(18, 18).Radius(4).Background(typeColor(k, iss.Type)).Center().Children(func() {
					ui.Icon(c, typeIcon(iss.Type)).Size(12, 12).TextColor(ui.Hex("#ffffff"))
				})
				ui.Text(c, iss.Key).FontSize(13).FontWeight(650).TextColor(k.textMuted)
				ui.Text(c, iss.Type).FontSize(13).TextColor(k.textFaint)
				ui.Spacer(c)
				if ui.Button(c, "Copy key").Clicked() {
					a.services.WriteClipboard(iss.Key)
					c.Toast("Copied " + iss.Key)
				}
				if !a.sample && a.baseURL != "" {
					if ui.Button(c, "Open in browser").Clicked() {
						a.services.OpenURL(strings.TrimRight(a.baseURL, "/") + "/browse/" + iss.Key)
					}
				}
			})
			ui.Text(c, iss.Summary).FontSize(24).FontWeight(680).TextColor(k.text)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				fg, bg := statusColors(k, iss.StatusCategory, iss.Status)
				lozenge(c, iss.Status, fg, bg)
				if iss.Priority != "" {
					ui.Icon(c, priorityIcon(iss.Priority)).Size(14, 14).TextColor(priorityColor(k, iss.Priority))
					ui.Text(c, iss.Priority).FontSize(12).TextColor(k.textMuted)
				}
				if iss.ProjectName != "" {
					ui.Text(c, iss.ProjectName).FontSize(12).TextColor(k.textFaint)
				}
			})
			ui.Row(c).Gap(18).AlignItems(ui.Center).Children(func() {
				person(c, k, assigneeLabel(iss), "Assignee")
				if iss.Reporter != "" {
					person(c, k, iss.Reporter, "Reporter")
				}
				if !iss.Updated.IsZero() {
					ui.Text(c, "Updated "+relTime(iss.Updated, time.Now())).FontSize(12).TextColor(k.textFaint)
				}
			})
			a.prose(c, k, "Description", iss.Description)
			a.comments(c, k, iss)
		})
	})
}

func person(c *ui.Context, k *colors, name, role string) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Avatar(c, name, nil)
		ui.Column(c).Gap(0).Children(func() {
			ui.Text(c, name).FontSize(13).FontWeight(600).TextColor(k.text)
			ui.Text(c, role).FontSize(11).TextColor(k.textFaint)
		})
	})
}

func (a *App) prose(c *ui.Context, k *colors, title, body string) {
	ui.Column(c).Gap(6).Padding(14).Radius(12).Background(k.card).Border(1, k.cardBorder).Children(func() {
		ui.Text(c, title).FontSize(12).FontWeight(650).TextColor(k.textFaint)
		if strings.TrimSpace(body) == "" {
			ui.Text(c, "No description.").FontSize(13).TextColor(k.textFaint)
			return
		}
		for _, para := range strings.Split(body, "\n") {
			para = strings.TrimSpace(para)
			if para == "" {
				continue
			}
			ui.Text(c, para).FontSize(14).TextColor(k.text)
		}
	})
}

func (a *App) comments(c *ui.Context, k *colors, iss jira.Issue) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icon("message-square")).Size(15, 15).TextColor(k.textMuted)
		label := "Comments"
		if iss.CommentTotal > 0 {
			label = fmtCount(iss.CommentTotal)
		}
		ui.Text(c, label).FontSize(13).FontWeight(650).TextColor(k.text)
	})
	if len(iss.Comments) == 0 {
		ui.Text(c, "No comments yet.").FontSize(13).TextColor(k.textFaint)
		return
	}
	for _, com := range iss.Comments {
		card := ui.Column(c.Key(com.ID)).Gap(6).Padding(12, 14).Radius(12).Background(k.card).Border(1, k.cardBorder)
		var pose ui.Pose
		if card.Hovered() {
			pose = ui.Pose{Y: -1}
		}
		card.AnimatePose(pose, ui.Snappy)
		card.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Avatar(c, com.Author, nil)
				ui.Text(c, com.Author).FontSize(13).FontWeight(600).TextColor(k.text)
				ui.Text(c, relTime(com.Created, time.Now())).FontSize(12).TextColor(k.textFaint)
			})
			ui.Text(c, com.Body).FontSize(13.5).TextColor(k.text)
		})
	}
}

func fmtCount(n int) string {
	if n == 1 {
		return "1 comment"
	}
	return fmtInt(n) + " comments"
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
