package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"kite/internal/jira"
	"kite/internal/shelf"
)

func freshLabel(e shelf.Entry, now time.Time) string {
	switch {
	case e.Refreshing && len(e.Body) > 0:
		return "Updating"
	case e.Refreshing:
		return "Loading"
	case e.Err != nil && len(e.Body) > 0:
		return "Offline · cached"
	case e.Err != nil:
		return "Couldn't load"
	case len(e.Body) == 0:
		return ""
	case e.FetchedAt.IsZero():
		return "Cached"
	}
	d := now.Sub(e.FetchedAt)
	switch {
	case d < 10*time.Second:
		return "Just now"
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return e.FetchedAt.Format("2 Jan")
	}
}

func relTime(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 14*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return t.Format("2 Jan 2006")
	}
}

func looksLikeKey(s string) bool {
	s = strings.TrimSpace(s)
	i := strings.LastIndex(s, "-")
	if i < 1 || i == len(s)-1 {
		return false
	}
	for _, r := range s[:i] {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	if !unicode.IsLetter(rune(s[0])) {
		return false
	}
	for _, r := range s[i+1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func jqlQuote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

func textJQL(q string) string {
	return "text ~ " + jqlQuote(strings.TrimSpace(q)) + " ORDER BY updated DESC"
}

func withPage(loc string, page int) string {
	base, raw, _ := strings.Cut(loc, "?")
	v, _ := url.ParseQuery(raw)
	if page <= 1 {
		v.Del("page")
	} else {
		v.Set("page", strconv.Itoa(page))
	}
	if enc := v.Encode(); enc != "" {
		return base + "?" + enc
	}
	return base
}

func pageNum(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 1
	}
	return n
}

func listPath(path string) string {
	path = strings.TrimSuffix(path, "/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return "/work"
	}
	switch parts[0] {
	case "work", "recent", "search", "settings":
		if len(parts) >= 2 && looksLikeKey(parts[len(parts)-1]) {
			return "/" + parts[0]
		}
		return "/" + parts[0]
	case "project":
		if len(parts) >= 2 {
			return "/project/" + parts[1]
		}
	case "sprint":
		if len(parts) >= 2 {
			return "/sprint/" + parts[1]
		}
	case "board":
		if len(parts) >= 2 {
			return "/board/" + parts[1]
		}
	case "issue":
		return ""
	}
	return "/work"
}

// sidebarSelection is the sidebar item for a location. Filters keep their
// query. A bare issue opened in its own tab does not pretend to be Your work.
func sidebarSelection(loc string) string {
	path, raw, _ := strings.Cut(loc, "?")
	if strings.HasPrefix(path, "/issue/") {
		return ""
	}
	if path == "/search" && raw != "" {
		q, err := url.ParseQuery(raw)
		if err != nil {
			return "/search"
		}
		q.Del("page")
		if enc := q.Encode(); enc != "" {
			return "/search?" + enc
		}
		return "/search"
	}
	return listPath(path)
}

func explain(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	s = strings.TrimPrefix(s, "jira: ")
	if len(s) > 220 {
		s = s[:220]
	}
	return s
}

func assigneeLabel(iss jira.Issue) string {
	if iss.AssigneeName != "" {
		return iss.AssigneeName
	}
	if iss.Assignee != "" {
		return iss.Assignee
	}
	return "Unassigned"
}
