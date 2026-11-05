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
	ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		ui.Scroll(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
			ui.Column(c).Padding(28, 36, 48, 36).Gap(18).MaxWidth(760).Children(func() {
				ui.Text(c, iss.Key).FontSize(13).FontWeight(500).TextColor(k.textFaint)
				ui.Text(c, iss.Summary).FontSize(26).FontWeight(640).TextColor(k.text)
				a.prose(c, k, iss.Description)
				a.comments(c, k, iss)
			})
		})
		a.properties(c, k, iss)
	})
}

func (a *App) properties(c *ui.Context, k *colors, iss jira.Issue) {
	ui.Column(c).Width(248).Padding(20, 16).Gap(14).BorderWidth(0, 0, 0, 1).BorderColor(k.line).Children(func() {
		property(c, k, "Status", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				statusMark(c, k, iss.StatusCategory)
				ui.Text(c, iss.Status).FontSize(13).TextColor(k.text)
			})
		})
		if iss.Priority != "" {
			property(c, k, "Priority", func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, priorityIcon(iss.Priority)).Size(14, 14).TextColor(priorityColor(k, iss.Priority))
					ui.Text(c, iss.Priority).FontSize(13).TextColor(k.text)
				})
			})
		}
		property(c, k, "Assignee", func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Avatar(c, assigneeLabel(iss), nil)
				ui.Text(c, assigneeLabel(iss)).FontSize(13).TextColor(k.text).SingleLine().Ellipsis("…")
			})
		})
		if iss.ProjectName != "" || iss.ProjectKey != "" {
			name := iss.ProjectName
			if name == "" {
				name = iss.ProjectKey
			}
			property(c, k, "Project", func() {
				ui.Text(c, name).FontSize(13).TextColor(k.text)
			})
		}
		if !iss.Updated.IsZero() {
			property(c, k, "Updated", func() {
				ui.Text(c, relTime(iss.Updated, time.Now())).FontSize(13).TextColor(k.text)
			})
		}
		if len(iss.Labels) > 0 {
			property(c, k, "Labels", func() {
				ui.Row(c).Gap(4).Children(func() {
					for _, label := range iss.Labels {
						ui.Text(c.Key(label), label).FontSize(11).TextColor(k.textMuted).Padding(2, 6).Radius(4).Background(k.well)
					}
				})
			})
		}
		ui.Spacer(c).MinHeight(8)
		if ui.Button(c, "Copy key").Clicked() {
			a.services.WriteClipboard(iss.Key)
			c.Toast("Copied " + iss.Key)
		}
		if !a.sample && a.baseURL != "" && ui.Button(c, "Open in browser").Clicked() {
			a.services.OpenURL(strings.TrimRight(a.baseURL, "/") + "/browse/" + iss.Key)
		}
	})
}

func property(c *ui.Context, k *colors, label string, build func()) {
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(k.textFaint)
		build()
	})
}

func (a *App) prose(c *ui.Context, k *colors, body string) {
	ui.Column(c).Gap(8).Children(func() {
		if strings.TrimSpace(body) == "" {
			ui.Text(c, "No description.").FontSize(14).TextColor(k.textFaint)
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
		ui.Column(c.Key(com.ID)).Gap(6).Padding(12, 14).Radius(10).Background(k.well).Children(func() {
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
