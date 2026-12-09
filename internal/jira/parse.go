package jira

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

var timeLayouts = []string{
	"2006-01-02T15:04:05.000-0700",
	"2006-01-02T15:04:05.000Z0700",
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05-0700",
	"2006-01-02",
}

func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, ok := parseFastISO(s); ok {
		return t
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func parseFastISO(s string) (time.Time, bool) {
	if len(s) < 20 || s[4] != '-' || s[7] != '-' || s[10] != 'T' || s[13] != ':' || s[16] != ':' {
		return time.Time{}, false
	}
	year, ok1 := parseDigits(s[0:4])
	mon, ok2 := parseDigits(s[5:7])
	day, ok3 := parseDigits(s[8:10])
	hour, ok4 := parseDigits(s[11:13])
	min, ok5 := parseDigits(s[14:16])
	sec, ok6 := parseDigits(s[17:19])
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
		return time.Time{}, false
	}
	if mon < 1 || mon > 12 || day < 1 || day > 31 || hour > 23 || min > 59 || sec > 59 {
		return time.Time{}, false
	}
	i := 19
	nsec := 0
	if i < len(s) && s[i] == '.' {
		i++
		scale := 100_000_000
		digits := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			if scale > 0 {
				nsec += int(s[i]-'0') * scale
				scale /= 10
			}
			digits++
			i++
		}
		if digits == 0 {
			return time.Time{}, false
		}
	}
	if i >= len(s) {
		return time.Time{}, false
	}
	var loc *time.Location
	switch s[i] {
	case 'Z':
		if i+1 != len(s) {
			return time.Time{}, false
		}
		loc = time.UTC
	case '+', '-':
		sign := 1
		if s[i] == '-' {
			sign = -1
		}
		rem := s[i+1:]
		var zh, zm int
		var okh, okm bool
		if len(rem) == 4 {
			zh, okh = parseDigits(rem[0:2])
			zm, okm = parseDigits(rem[2:4])
		} else if len(rem) == 5 && rem[2] == ':' {
			zh, okh = parseDigits(rem[0:2])
			zm, okm = parseDigits(rem[3:5])
		} else {
			return time.Time{}, false
		}
		if !okh || !okm || zh > 23 || zm > 59 {
			return time.Time{}, false
		}
		off := sign * (zh*3600 + zm*60)
		if off == 0 {
			loc = time.UTC
		} else {
			loc = time.FixedZone("", off)
		}
	default:
		return time.Time{}, false
	}
	return time.Date(year, time.Month(mon), day, hour, min, sec, nsec, loc), true
}

func parseDigits(s string) (int, bool) {
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	if len(b) >= 2 && b[0] == '"' && b[len(b)-1] == '"' {
		inner := b[1 : len(b)-1]
		if bytes.IndexByte(inner, '\\') < 0 {
			*f = flexString(inner)
			return nil
		}
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = flexString(n.String())
	return nil
}

type description string

func (d *description) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	if len(b) >= 2 && b[0] == '"' && b[len(b)-1] == '"' {
		inner := b[1 : len(b)-1]
		if bytes.IndexByte(inner, '\\') < 0 {
			*d = description(inner)
			return nil
		}
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*d = description(s)
		return nil
	}
	*d = description(adfText(b, 0))
	return nil
}

// adfText pulls the visible text out of an Atlassian document, for the
// rare Data Center field that is not wiki text.
func adfText(b []byte, depth int) string {
	if depth > 32 {
		return ""
	}
	var node struct {
		Text    string            `json:"text"`
		Content []json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(b, &node); err != nil {
		return ""
	}
	var buf strings.Builder
	if node.Text != "" {
		buf.WriteString(node.Text)
	}
	for i, raw := range node.Content {
		part := adfText(raw, depth+1)
		if part == "" {
			continue
		}
		if buf.Len() > 0 && i >= 0 {
			buf.WriteByte('\n')
		}
		buf.WriteString(part)
	}
	return strings.TrimSpace(buf.String())
}

type rawUser struct {
	Name        string            `json:"name"`
	Key         string            `json:"key"`
	DisplayName string            `json:"displayName"`
	Email       string            `json:"emailAddress"`
	AccountID   string            `json:"accountId"`
	AvatarURLs  map[string]string `json:"avatarUrls"`
}

// avatar is the largest picture Jira offers of the user.
func (u *rawUser) avatar() string {
	if u == nil {
		return ""
	}
	for _, size := range []string{"48x48", "32x32", "24x24", "16x16"} {
		if v := u.AvatarURLs[size]; v != "" {
			return v
		}
	}
	return ""
}

func (u *rawUser) login() string {
	if u == nil {
		return ""
	}
	if u.Name != "" {
		return u.Name
	}
	if u.Key != "" {
		return u.Key
	}
	return u.AccountID
}

type rawIssue struct {
	ID     flexString `json:"id"`
	Key    string     `json:"key"`
	Fields struct {
		Summary     string      `json:"summary"`
		Description description `json:"description"`
		IssueType   struct {
			Name string `json:"name"`
		} `json:"issuetype"`
		Status struct {
			Name           string `json:"name"`
			StatusCategory struct {
				Key string `json:"key"`
			} `json:"statusCategory"`
		} `json:"status"`
		Priority struct {
			Name string `json:"name"`
		} `json:"priority"`
		Assignee *rawUser `json:"assignee"`
		Reporter *rawUser `json:"reporter"`
		Project  struct {
			Key  string `json:"key"`
			Name string `json:"name"`
		} `json:"project"`
		Labels  []string `json:"labels"`
		Created string   `json:"created"`
		Updated string   `json:"updated"`
		Comment struct {
			Comments []rawComment `json:"comments"`
			Total    int          `json:"total"`
		} `json:"comment"`
		Resolution   *rawNamed   `json:"resolution"`
		Components   []rawNamed  `json:"components"`
		FixVersions  []rawNamed  `json:"fixVersions"`
		Versions     []rawNamed  `json:"versions"`
		DueDate      string      `json:"duedate"`
		Environment  description `json:"environment"`
		TimeTracking struct {
			OriginalEstimate        string `json:"originalEstimate"`
			RemainingEstimate       string `json:"remainingEstimate"`
			TimeSpent               string `json:"timeSpent"`
			OriginalEstimateSeconds int    `json:"originalEstimateSeconds"`
			TimeSpentSeconds        int    `json:"timeSpentSeconds"`
		} `json:"timetracking"`
		Parent     *rawRef   `json:"parent"`
		Subtasks   []rawRef  `json:"subtasks"`
		IssueLinks []rawLink `json:"issuelinks"`
	} `json:"fields"`
}

type rawNamed struct {
	Name string `json:"name"`
}

func names(list []rawNamed) []string {
	if len(list) == 0 {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, n := range list {
		if n.Name != "" {
			out = append(out, n.Name)
		}
	}
	return out
}

type rawRef struct {
	Key    string `json:"key"`
	Fields struct {
		Summary string `json:"summary"`
		Status  struct {
			Name           string `json:"name"`
			StatusCategory struct {
				Key string `json:"key"`
			} `json:"statusCategory"`
		} `json:"status"`
		IssueType rawNamed `json:"issuetype"`
	} `json:"fields"`
}

func (r rawRef) ref() IssueRef {
	return IssueRef{
		Key: r.Key, Summary: r.Fields.Summary, Type: r.Fields.IssueType.Name,
		Status: r.Fields.Status.Name, StatusCategory: r.Fields.Status.StatusCategory.Key,
	}
}

type rawLink struct {
	Type struct {
		Inward  string `json:"inward"`
		Outward string `json:"outward"`
	} `json:"type"`
	InwardIssue  *rawRef `json:"inwardIssue"`
	OutwardIssue *rawRef `json:"outwardIssue"`
}

type rawComment struct {
	ID      flexString  `json:"id"`
	Author  *rawUser    `json:"author"`
	Body    description `json:"body"`
	Created string      `json:"created"`
}

func (r rawIssue) issue() Issue {
	iss := Issue{
		ID:             string(r.ID),
		Key:            r.Key,
		Summary:        r.Fields.Summary,
		Description:    string(r.Fields.Description),
		Type:           r.Fields.IssueType.Name,
		Status:         r.Fields.Status.Name,
		StatusCategory: r.Fields.Status.StatusCategory.Key,
		Priority:       r.Fields.Priority.Name,
		ProjectKey:     r.Fields.Project.Key,
		ProjectName:    r.Fields.Project.Name,
		Labels:         r.Fields.Labels,
		Created:        parseTime(r.Fields.Created),
		Updated:        parseTime(r.Fields.Updated),
		CommentTotal:   r.Fields.Comment.Total,
		Components:     names(r.Fields.Components),
		FixVersions:    names(r.Fields.FixVersions),
		Versions:       names(r.Fields.Versions),
		Due:            parseTime(r.Fields.DueDate),
		Environment:    string(r.Fields.Environment),
		Estimate:       r.Fields.TimeTracking.OriginalEstimate,
		Remaining:      r.Fields.TimeTracking.RemainingEstimate,
		Spent:          r.Fields.TimeTracking.TimeSpent,
		EstimateSec:    r.Fields.TimeTracking.OriginalEstimateSeconds,
		SpentSec:       r.Fields.TimeTracking.TimeSpentSeconds,
	}
	if r.Fields.Resolution != nil {
		iss.Resolution = r.Fields.Resolution.Name
	}
	if r.Fields.Parent != nil && r.Fields.Parent.Key != "" {
		p := r.Fields.Parent.ref()
		iss.Parent = &p
	}
	for _, s := range r.Fields.Subtasks {
		iss.Subtasks = append(iss.Subtasks, s.ref())
	}
	for _, l := range r.Fields.IssueLinks {
		switch {
		case l.OutwardIssue != nil:
			iss.Links = append(iss.Links, IssueLink{Relation: l.Type.Outward, IssueRef: l.OutwardIssue.ref()})
		case l.InwardIssue != nil:
			iss.Links = append(iss.Links, IssueLink{Relation: l.Type.Inward, IssueRef: l.InwardIssue.ref()})
		}
	}
	if r.Fields.Assignee != nil {
		iss.Assignee = r.Fields.Assignee.login()
		iss.AssigneeAvatar = r.Fields.Assignee.avatar()
		iss.AssigneeName = r.Fields.Assignee.DisplayName
		if iss.AssigneeName == "" {
			iss.AssigneeName = iss.Assignee
		}
	}
	if r.Fields.Reporter != nil {
		iss.ReporterAvatar = r.Fields.Reporter.avatar()
		iss.Reporter = r.Fields.Reporter.DisplayName
		if iss.Reporter == "" {
			iss.Reporter = r.Fields.Reporter.login()
		}
	}
	if len(r.Fields.Comment.Comments) > 0 {
		iss.Comments = make([]Comment, 0, len(r.Fields.Comment.Comments))
		for _, c := range r.Fields.Comment.Comments {
			author := ""
			if c.Author != nil {
				author = c.Author.DisplayName
				if author == "" {
					author = c.Author.login()
				}
			}
			iss.Comments = append(iss.Comments, Comment{
				ID: string(c.ID), Author: author, Avatar: c.Author.avatar(), Body: string(c.Body), Created: parseTime(c.Created),
			})
		}
	}
	if iss.CommentTotal == 0 {
		iss.CommentTotal = len(iss.Comments)
	}
	return iss
}

func parseIssue(body []byte) (Issue, error) {
	var raw rawIssue
	if err := json.Unmarshal(body, &raw); err != nil {
		return Issue{}, fmt.Errorf("jira issue: %w", err)
	}
	iss := raw.issue()
	var custom struct {
		Names  map[string]string          `json:"names"`
		Fields map[string]json.RawMessage `json:"fields"`
	}
	if json.Unmarshal(body, &custom) == nil {
		iss.Fields = custom.Fields
		if len(custom.Names) > 0 {
			iss.applyCustom(custom.Names, custom.Fields)
		}
	}
	return iss, nil
}

func parsePage(body []byte) (Page, error) {
	var raw struct {
		StartAt    int        `json:"startAt"`
		MaxResults int        `json:"maxResults"`
		Total      int        `json:"total"`
		IsLast     bool       `json:"isLast"`
		Issues     []rawIssue `json:"issues"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return Page{}, fmt.Errorf("jira search: %w", err)
	}
	page := Page{Start: raw.StartAt, Limit: raw.MaxResults, Total: raw.Total}
	if page.Total < 0 || (page.Total == 0 && len(raw.Issues) > 0) {
		if raw.IsLast {
			page.Total = raw.StartAt + len(raw.Issues)
		} else {
			page.Total = raw.StartAt + len(raw.Issues) + 1
		}
	}
	page.Issues = make([]Issue, 0, len(raw.Issues))
	for _, iss := range raw.Issues {
		page.Issues = append(page.Issues, iss.issue())
	}
	return page, nil
}

// parsePageCustom reads a page searched with expand=names, so each issue
// also gets its custom fields.
func parsePageCustom(body []byte) (Page, error) {
	page, err := parsePage(body)
	if err != nil {
		return page, err
	}
	var custom struct {
		Names  map[string]string `json:"names"`
		Issues []struct {
			Fields map[string]json.RawMessage `json:"fields"`
		} `json:"issues"`
	}
	if json.Unmarshal(body, &custom) != nil || len(custom.Names) == 0 || len(custom.Issues) != len(page.Issues) {
		return page, nil
	}
	for i := range page.Issues {
		page.Issues[i].applyCustom(custom.Names, custom.Issues[i].Fields)
	}
	return page, nil
}

func parseProjects(body []byte) ([]Project, error) {
	body = bytes.TrimSpace(body)
	var list []struct {
		ID   flexString `json:"id"`
		Key  string     `json:"key"`
		Name string     `json:"name"`
	}
	if len(body) > 0 && body[0] == '[' {
		if err := json.Unmarshal(body, &list); err != nil {
			return nil, err
		}
	} else {
		var wrap struct {
			Values []struct {
				ID   flexString `json:"id"`
				Key  string     `json:"key"`
				Name string     `json:"name"`
			} `json:"values"`
		}
		if err := json.Unmarshal(body, &wrap); err != nil {
			return nil, err
		}
		list = wrap.Values
	}
	out := make([]Project, 0, len(list))
	for _, p := range list {
		out = append(out, Project{ID: string(p.ID), Key: p.Key, Name: p.Name})
	}
	return out, nil
}

func parseBoards(body []byte) ([]Board, bool, error) {
	var raw struct {
		IsLast bool `json:"isLast"`
		Values []struct {
			ID       int    `json:"id"`
			Name     string `json:"name"`
			Type     string `json:"type"`
			Location struct {
				ProjectKey string `json:"projectKey"`
			} `json:"location"`
		} `json:"values"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, true, err
	}
	out := make([]Board, 0, len(raw.Values))
	for _, b := range raw.Values {
		out = append(out, Board{ID: b.ID, Name: b.Name, Type: b.Type, ProjectKey: b.Location.ProjectKey})
	}
	return out, raw.IsLast || len(out) == 0, nil
}

func parseSprints(body []byte) ([]Sprint, bool, error) {
	var raw struct {
		IsLast bool `json:"isLast"`
		Values []struct {
			ID        int    `json:"id"`
			Name      string `json:"name"`
			State     string `json:"state"`
			Goal      string `json:"goal"`
			StartDate string `json:"startDate"`
			EndDate   string `json:"endDate"`
			Origin    int    `json:"originBoardId"`
		} `json:"values"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, true, err
	}
	out := make([]Sprint, 0, len(raw.Values))
	for _, s := range raw.Values {
		out = append(out, Sprint{
			ID: s.ID, Name: s.Name, State: s.State, Goal: s.Goal,
			Start: parseTime(s.StartDate), End: parseTime(s.EndDate), BoardID: s.Origin,
		})
	}
	return out, raw.IsLast || len(out) == 0, nil
}

func parseFilters(body []byte) ([]Filter, error) {
	var raw []struct {
		ID   flexString `json:"id"`
		Name string     `json:"name"`
		JQL  string     `json:"jql"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	out := make([]Filter, 0, len(raw))
	for _, f := range raw {
		out = append(out, Filter{ID: string(f.ID), Name: f.Name, JQL: f.JQL})
	}
	return out, nil
}

func parseUser(body []byte) (User, error) {
	var raw rawUser
	if err := json.Unmarshal(body, &raw); err != nil {
		return User{}, err
	}
	return User{Name: raw.login(), Display: raw.DisplayName, Email: raw.Email, Avatar: raw.avatar()}, nil
}

func parseServer(body []byte) (Server, error) {
	var raw struct {
		Title      string `json:"serverTitle"`
		Version    string `json:"version"`
		BaseURL    string `json:"baseUrl"`
		Deployment string `json:"deploymentType"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return Server{}, err
	}
	return Server{Title: raw.Title, Version: raw.Version, BaseURL: raw.BaseURL, Deployment: raw.Deployment}, nil
}

func parseWebLinks(body []byte) []WebLink {
	var raw []struct {
		Relationship string `json:"relationship"`
		Object       struct {
			URL   string `json:"url"`
			Title string `json:"title"`
		} `json:"object"`
		Application struct {
			Name string `json:"name"`
		} `json:"application"`
	}
	if json.Unmarshal(body, &raw) != nil {
		return nil
	}
	var out []WebLink
	for _, r := range raw {
		if r.Object.URL == "" {
			continue
		}
		title := r.Object.Title
		if title == "" {
			title = r.Object.URL
		}
		out = append(out, WebLink{Title: title, URL: r.Object.URL, Relation: r.Relationship, Source: r.Application.Name})
	}
	return out
}
