package jira

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// SampleTransport is a Jira Data Center that lives in the process, so the
// app is usable with nothing to sign in to. Hold, when set, blocks each
// request until the channel is closed, which is how tests prove the screen
// keeps its last copy while a refresh is stuck.
type SampleTransport struct {
	mu    sync.Mutex
	hold  <-chan struct{}
	delay atomic.Int64
	Hits  atomic.Int32
}

// Hold makes later requests wait until ch is closed. A nil channel does not wait.
func (s *SampleTransport) Hold(ch <-chan struct{}) {
	s.mu.Lock()
	s.hold = ch
	s.mu.Unlock()
}

// SetDelay waits before every response. Zero is instant.
func (s *SampleTransport) SetDelay(d time.Duration) { s.delay.Store(int64(d)) }

// RoundTrip serves the sample site.
func (s *SampleTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	s.Hits.Add(1)
	s.mu.Lock()
	hold := s.hold
	s.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
	if d := time.Duration(s.delay.Load()); d > 0 {
		t := time.NewTimer(d)
		select {
		case <-t.C:
		case <-req.Context().Done():
			t.Stop()
			return nil, req.Context().Err()
		}
	}
	var body []byte
	var code int
	var err error
	if req.Method == http.MethodGet {
		body, code, err = sampleRoute(req.URL)
	} else {
		body, code, err = sampleWrite(req)
	}
	if err != nil {
		return nil, err
	}
	if code == http.StatusNotFound {
		return textResponse(req, code, []byte(`{"errorMessages":["not found"]}`), ""), nil
	}
	if req.Method != http.MethodGet {
		return textResponse(req, code, body, ""), nil
	}
	etag := etagOf(body)
	if req.Header.Get("If-None-Match") == etag {
		return textResponse(req, http.StatusNotModified, nil, etag), nil
	}
	return textResponse(req, code, body, etag), nil
}

func etagOf(body []byte) string {
	h := fnv.New64a()
	_, _ = h.Write(body)
	return fmt.Sprintf(`"%x"`, h.Sum64())
}

func textResponse(req *http.Request, code int, body []byte, etag string) *http.Response {
	h := make(http.Header)
	h.Set("Content-Type", "application/json")
	if etag != "" {
		h.Set("ETag", etag)
	}
	return &http.Response{
		StatusCode: code,
		Status:     fmt.Sprintf("%d %s", code, http.StatusText(code)),
		Header:     h,
		Body:       io.NopCloser(bytes.NewReader(body)),
		Request:    req,
	}
}

func sampleRoute(u *url.URL) ([]byte, int, error) {
	path := u.Path
	q := u.Query()
	ok := func(v any) ([]byte, int, error) {
		b, err := json.Marshal(v)
		return b, http.StatusOK, err
	}
	switch {
	case path == "/rest/api/2/myself":
		return ok(map[string]any{
			"name": "mchen", "displayName": "Mira Chen", "emailAddress": "mira@kite.test", "key": "mchen",
			"avatarUrls": newSampleUser("mchen", "Mira Chen").AvatarURLs,
		})
	case path == "/secure/useravatar":
		if b, found := sampleAvatarPNG(q.Get("ownerId")); found {
			return b, http.StatusOK, nil
		}
		return nil, http.StatusNotFound, nil
	case path == "/rest/api/2/serverInfo":
		return ok(map[string]string{
			"serverTitle": "Kite Sample", "version": "9.12.15",
			"baseUrl": "https://jira.kite.test", "deploymentType": "Server",
		})
	case path == "/rest/api/2/project":
		return ok([]map[string]string{
			{"id": "10000", "key": "PLAT", "name": "Platform Core"},
			{"id": "10001", "key": "BILL", "name": "Billing"},
		})
	case path == "/rest/api/2/filter/favourite":
		return ok([]map[string]string{
			{"id": "1", "name": "Open bugs", "jql": `issuetype = Bug AND resolution = Unresolved ORDER BY updated DESC`},
			{"id": "2", "name": "In review", "jql": `status = "In Review" ORDER BY updated DESC`},
		})
	case strings.HasPrefix(path, "/rest/api/2/project/") && strings.HasSuffix(path, "/components"):
		if strings.Contains(path, "/PLAT/") {
			return ok([]map[string]string{{"name": "Exports"}, {"name": "Search"}, {"name": "Workers"}})
		}
		return ok([]map[string]string{})
	case path == "/rest/api/2/field":
		var list []map[string]any
		for id, name := range sampleCustomIDs {
			f := map[string]any{"id": id, "name": name, "custom": true, "schema": map[string]string{}}
			if name == "Sprint" {
				f["schema"] = map[string]string{"custom": "com.pyxis.greenhopper.jira:gh-sprint"}
			}
			list = append(list, f)
		}
		return ok(list)
	case path == "/rest/api/2/search" && (q.Get("jql") == MySprintsJQL || q.Get("jql") == TakingPartJQL):
		return sampleMySprints()
	case path == "/rest/api/2/search":
		return sampleSearch(q)
	case strings.HasPrefix(path, "/rest/api/2/issue/") && strings.HasSuffix(path, "/editmeta"):
		return sampleEditMeta(strings.TrimSuffix(strings.TrimPrefix(path, "/rest/api/2/issue/"), "/editmeta"))
	case path == "/rest/api/2/user/assignable/search" || path == "/rest/api/2/user/search":
		return ok(sampleUserSearch(q.Get("username")))
	case strings.HasPrefix(path, "/rest/api/2/issue/") && strings.HasSuffix(path, "/transitions"):
		return sampleTransitionsBody(strings.TrimSuffix(strings.TrimPrefix(path, "/rest/api/2/issue/"), "/transitions"))
	case strings.HasPrefix(path, "/rest/api/2/issue/") && strings.HasSuffix(path, "/remotelink"):
		key := strings.TrimSuffix(strings.TrimPrefix(path, "/rest/api/2/issue/"), "/remotelink")
		var links []map[string]any
		if key == "PLAT-128" {
			links = append(links, map[string]any{
				"relationship": "mentioned in",
				"object":       map[string]string{"url": "https://wiki.kite.test/display/PLAT/Export+runbook", "title": "Export runbook"},
				"application":  map[string]string{"name": "Confluence"},
			})
		}
		return ok(links)
	case strings.HasPrefix(path, "/rest/api/2/issue/"):
		key := strings.TrimPrefix(path, "/rest/api/2/issue/")
		key, _, _ = strings.Cut(key, "/")
		return sampleIssue(key)
	case path == "/rest/agile/1.0/board":
		return ok(map[string]any{
			"maxResults": 50, "startAt": 0, "isLast": true,
			"values": []map[string]any{
				{"id": 7, "name": "Platform Scrum", "type": "scrum", "location": map[string]string{"projectKey": "PLAT"}},
				{"id": 8, "name": "Billing Scrum", "type": "scrum", "location": map[string]string{"projectKey": "BILL"}},
			},
		})
	case strings.HasPrefix(path, "/rest/agile/1.0/board/") && strings.HasSuffix(path, "/sprint"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/rest/agile/1.0/board/"), "/sprint")
		return sampleSprints(id)
	case strings.HasPrefix(path, "/rest/agile/1.0/sprint/") && !strings.HasSuffix(path, "/issue"):
		id := strings.TrimPrefix(path, "/rest/agile/1.0/sprint/")
		for _, board := range []string{"7", "8"} {
			b, _, _ := sampleSprints(board)
			var list struct {
				Values []map[string]any `json:"values"`
			}
			_ = json.Unmarshal(b, &list)
			for _, s := range list.Values {
				if strconv.Itoa(int(s["id"].(float64))) == id {
					return ok(s)
				}
			}
		}
		return nil, http.StatusNotFound, nil
	case strings.HasPrefix(path, "/rest/agile/1.0/sprint/") && strings.HasSuffix(path, "/issue"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/rest/agile/1.0/sprint/"), "/issue")
		n, _ := strconv.Atoi(id)
		start, _ := strconv.Atoi(q.Get("startAt"))
		limit, _ := strconv.Atoi(q.Get("maxResults"))
		return sampleSprintIssues(n, start, limit)
	default:
		return nil, http.StatusNotFound, nil
	}
}

func sampleIssue(key string) ([]byte, int, error) {
	s, ok := sampleSeedByKey(key)
	if !ok {
		return nil, http.StatusNotFound, nil
	}
	b, err := marshalIssue(s.Issue)
	if err != nil {
		return nil, 0, err
	}
	var wire map[string]any
	if err := json.Unmarshal(b, &wire); err != nil {
		return nil, 0, err
	}
	fields := wire["fields"].(map[string]any)
	names := map[string]string{}
	for id, name := range sampleCustomIDs {
		names[id] = name
	}
	set := func(id string, v any) { fields[id] = v }
	set("customfield_10019", "0|i000"+itoa(len(s.Key))+":")
	if s.StoryPoints != "" {
		n, _ := strconv.ParseFloat(s.StoryPoints, 64)
		set("customfield_10002", n)
	}
	if s.EpicKey != "" {
		set("customfield_10008", s.EpicKey)
	}
	if s.EpicName != "" {
		set("customfield_10009", s.EpicName)
	}
	if s.Sprint > 0 {
		if name := sampleSprintName(s.Sprint); name != "" {
			set("customfield_10004", []string{"com.atlassian.greenhopper.service.sprint.Sprint@1f[id=" + itoa(s.Sprint) + ",rapidViewId=7,state=ACTIVE,name=" + name + ",startDate=2026-11-03T09:00:00.000Z]"})
		}
	}
	for i, f := range s.Extra {
		id := "customfield_" + itoa(12100+i)
		names[id] = f.Name
		set(id, map[string]string{"value": f.Value})
	}
	wire["names"] = names
	out, err := json.Marshal(wire)
	return out, http.StatusOK, err
}

func sampleSprintName(id int) string {
	switch id {
	case 41:
		return "Platform 41"
	case 42:
		return "Platform 42"
	case 11:
		return "Billing October"
	case 12:
		return "Billing November"
	}
	return ""
}

func sampleSearch(q url.Values) ([]byte, int, error) {
	start, _ := strconv.Atoi(q.Get("startAt"))
	limit, _ := strconv.Atoi(q.Get("maxResults"))
	if limit <= 0 {
		limit = 50
	}
	matched := matchJQL(q.Get("jql"))
	b, code, err := marshalPage(matched, start, limit)
	if err != nil || !strings.Contains(q.Get("expand"), "names") {
		return b, code, err
	}
	return withCustomFields(b)
}

// withCustomFields gives each issue of a page its custom fields and the
// page their names, as a site does for expand=names.
func withCustomFields(page []byte) ([]byte, int, error) {
	var wire map[string]any
	if err := json.Unmarshal(page, &wire); err != nil {
		return nil, 0, err
	}
	names := map[string]any{}
	list, _ := wire["issues"].([]any)
	for i, raw := range list {
		key, _ := raw.(map[string]any)["key"].(string)
		b, _, err := sampleIssue(key)
		if err != nil {
			return nil, 0, err
		}
		var full map[string]any
		if err := json.Unmarshal(b, &full); err != nil {
			return nil, 0, err
		}
		for id, name := range full["names"].(map[string]any) {
			names[id] = name
		}
		delete(full, "names")
		list[i] = full
	}
	wire["names"] = names
	out, err := json.Marshal(wire)
	return out, http.StatusOK, err
}

func sampleSprintIssues(id, start, limit int) ([]byte, int, error) {
	if limit <= 0 {
		limit = 50
	}
	var matched []Issue
	for _, s := range sampleSeeds() {
		if s.Sprint == id {
			matched = append(matched, s.Issue)
		}
	}
	return marshalPage(matched, start, limit)
}

func sampleSprints(board string) ([]byte, int, error) {
	type sp struct {
		id, board                     int
		name, state, goal, start, end string
	}
	all := []sp{
		{42, 7, "Platform 42", "active", "Ship the ledger export without the blank screen.", "2026-11-03T09:00:00.000+0000", "2026-11-14T17:00:00.000+0000"},
		{41, 7, "Platform 41", "closed", "Search that keeps its place.", "2026-10-20T09:00:00.000+0000", "2026-10-31T17:00:00.000+0000"},
		{43, 7, "Platform 43", "future", "Comments that feel instant.", "2026-11-17T09:00:00.000+0000", "2026-11-28T17:00:00.000+0000"},
		{12, 8, "Billing November", "active", "Credit notes that add up.", "2026-11-01T09:00:00.000+0000", "2026-11-15T17:00:00.000+0000"},
		{11, 8, "Billing October", "closed", "", "2026-10-01T09:00:00.000+0000", "2026-10-15T17:00:00.000+0000"},
	}
	var values []map[string]any
	for _, s := range all {
		if board != strconv.Itoa(s.board) {
			continue
		}
		values = append(values, map[string]any{
			"id": s.id, "name": s.name, "state": s.state, "goal": s.goal,
			"startDate": s.start, "endDate": s.end, "originBoardId": s.board,
		})
	}
	b, err := json.Marshal(map[string]any{"maxResults": 20, "startAt": 0, "isLast": true, "values": values})
	return b, http.StatusOK, err
}

type samplePageWire struct {
	StartAt    int               `json:"startAt"`
	MaxResults int               `json:"maxResults"`
	Total      int               `json:"total"`
	Issues     []json.RawMessage `json:"issues"`
}

type sampleNamed struct {
	Name string `json:"name"`
}

type sampleStatusCat struct {
	Key string `json:"key"`
}

type sampleStatus struct {
	Name           string          `json:"name"`
	StatusCategory sampleStatusCat `json:"statusCategory"`
}

type sampleProject struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type sampleUser struct {
	Name        string            `json:"name"`
	DisplayName string            `json:"displayName"`
	AvatarURLs  map[string]string `json:"avatarUrls,omitempty"`
}

var sampleLogins = map[string]string{
	"Mira Chen": "mchen", "Owen Blake": "oblake", "Priya Shah": "pshah",
	"Sam Okonkwo": "soko", "Jonah Adeyemi": "jade",
}

// sampleAvatarHues are the users of the sample site who uploaded a
// picture. The rest keep Jira's stock one.
var sampleAvatarHues = map[string]float64{"oblake": 0.58, "pshah": 0.92, "soko": 0.08}

func newSampleUser(login, display string) sampleUser {
	if login == "" {
		login = sampleLogins[display]
	}
	u := sampleUser{Name: login, DisplayName: display}
	if _, ok := sampleAvatarHues[login]; ok {
		u.AvatarURLs = map[string]string{"48x48": "https://jira.kite.test/secure/useravatar?ownerId=" + login}
	} else {
		u.AvatarURLs = map[string]string{"48x48": "https://jira.kite.test/secure/useravatar?avatarId=10122"}
	}
	return u
}

// sampleAvatarPNG draws a picture for a sample user: a soft gradient
// with a head and shoulders, in the user's hue.
func sampleAvatarPNG(login string) ([]byte, bool) {
	hue, ok := sampleAvatarHues[login]
	if !ok {
		return nil, false
	}
	const n = 96
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			t := float64(y) / n
			c := hsl(hue, 0.55, 0.62-0.18*t)
			dx, dy := float64(x)-n/2, float64(y)-n*0.4
			if dx*dx+dy*dy < 17*17 {
				c = hsl(hue, 0.25, 0.92)
			}
			bx, by := float64(x)-n/2, float64(y)-n*1.02
			if bx*bx/(34*34)+by*by/(30*30) < 1 {
				c = hsl(hue, 0.25, 0.92)
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, false
	}
	return buf.Bytes(), true
}

func hsl(h, s, l float64) color.RGBA {
	f := func(n float64) uint8 {
		k := math.Mod(n+h*12, 12)
		a := s * math.Min(l, 1-l)
		v := l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1))
		return uint8(math.Round(v * 255))
	}
	return color.RGBA{f(0), f(8), f(4), 255}
}

type sampleComment struct {
	ID      string     `json:"id"`
	Body    string     `json:"body"`
	Created string     `json:"created"`
	Author  sampleUser `json:"author"`
}

type sampleCommentList struct {
	Comments []sampleComment `json:"comments"`
	Total    int             `json:"total"`
}

type sampleFields struct {
	Summary     string            `json:"summary"`
	Description string            `json:"description"`
	IssueType   sampleNamed       `json:"issuetype"`
	Status      sampleStatus      `json:"status"`
	Priority    sampleNamed       `json:"priority"`
	Project     sampleProject     `json:"project"`
	Labels      []string          `json:"labels"`
	Created     string            `json:"created"`
	Updated     string            `json:"updated"`
	Comment     sampleCommentList `json:"comment"`
	Reporter    sampleUser        `json:"reporter"`
	Assignee    *sampleUser       `json:"assignee,omitempty"`

	Resolution   *sampleNamed  `json:"resolution"`
	Components   []sampleNamed `json:"components,omitempty"`
	FixVersions  []sampleNamed `json:"fixVersions,omitempty"`
	DueDate      string        `json:"duedate,omitempty"`
	TimeTracking *sampleTime   `json:"timetracking,omitempty"`
	IssueLinks   []sampleLink  `json:"issuelinks,omitempty"`
	Parent       *sampleRef    `json:"parent,omitempty"`
}

type sampleTime struct {
	OriginalEstimate        string `json:"originalEstimate,omitempty"`
	RemainingEstimate       string `json:"remainingEstimate,omitempty"`
	TimeSpent               string `json:"timeSpent,omitempty"`
	OriginalEstimateSeconds int    `json:"originalEstimateSeconds,omitempty"`
	TimeSpentSeconds        int    `json:"timeSpentSeconds,omitempty"`
}

type sampleRefFields struct {
	Summary   string       `json:"summary"`
	Status    sampleStatus `json:"status"`
	IssueType sampleNamed  `json:"issuetype"`
}

type sampleRef struct {
	Key    string          `json:"key"`
	Fields sampleRefFields `json:"fields"`
}

type sampleLinkType struct {
	Inward  string `json:"inward"`
	Outward string `json:"outward"`
}

type sampleLink struct {
	Type         sampleLinkType `json:"type"`
	InwardIssue  *sampleRef     `json:"inwardIssue,omitempty"`
	OutwardIssue *sampleRef     `json:"outwardIssue,omitempty"`
}

var sampleLinkTypes = map[string]sampleLinkType{
	"blocks":           {Inward: "is blocked by", Outward: "blocks"},
	"is blocked by":    {Inward: "is blocked by", Outward: "blocks"},
	"relates to":       {Inward: "relates to", Outward: "relates to"},
	"is duplicated by": {Inward: "is duplicated by", Outward: "duplicates"},
}

var sampleCustomIDs = map[string]string{
	"customfield_10002": "Story Points",
	"customfield_10004": "Sprint",
	"customfield_10008": "Epic Link",
	"customfield_10009": "Epic Name",
	"customfield_10019": "Rank",
}

func sampleRefOf(r IssueRef) *sampleRef {
	if s, ok := sampleSeedByKey(r.Key); ok {
		r = IssueRef{Key: s.Key, Summary: s.Summary, Type: s.Type, Status: s.Status, StatusCategory: s.StatusCategory}
	}
	return &sampleRef{Key: r.Key, Fields: sampleRefFields{
		Summary: r.Summary, IssueType: sampleNamed{Name: r.Type},
		Status: sampleStatus{Name: r.Status, StatusCategory: sampleStatusCat{Key: r.StatusCategory}},
	}}
}

func sampleNames(list []string) []sampleNamed {
	out := make([]sampleNamed, len(list))
	for i, n := range list {
		out[i] = sampleNamed{Name: n}
	}
	return out
}

type sampleIssueWire struct {
	ID     string       `json:"id"`
	Key    string       `json:"key"`
	Fields sampleFields `json:"fields"`
}

func marshalPage(issues []Issue, start, limit int) ([]byte, int, error) {
	if start < 0 {
		start = 0
	}
	if start > len(issues) {
		start = len(issues)
	}
	end := start + limit
	if end > len(issues) {
		end = len(issues)
	}
	raw := make([]json.RawMessage, 0, end-start)
	for _, iss := range issues[start:end] {
		b, err := marshalIssue(iss)
		if err != nil {
			return nil, 0, err
		}
		raw = append(raw, b)
	}
	b, err := json.Marshal(samplePageWire{
		StartAt: start, MaxResults: limit, Total: len(issues), Issues: raw,
	})
	return b, http.StatusOK, err
}

func marshalIssue(iss Issue) ([]byte, error) {
	comments := make([]sampleComment, 0, len(iss.Comments))
	for _, c := range iss.Comments {
		comments = append(comments, sampleComment{
			ID:      c.ID,
			Body:    c.Body,
			Created: formatTime(c.Created),
			Author:  newSampleUser("", c.Author),
		})
	}
	labels := iss.Labels
	if labels == nil {
		labels = []string{}
	}
	f := sampleFields{
		Summary:     iss.Summary,
		Description: iss.Description,
		IssueType:   sampleNamed{Name: iss.Type},
		Status:      sampleStatus{Name: iss.Status, StatusCategory: sampleStatusCat{Key: iss.StatusCategory}},
		Priority:    sampleNamed{Name: iss.Priority},
		Project:     sampleProject{Key: iss.ProjectKey, Name: iss.ProjectName},
		Labels:      labels,
		Created:     formatTime(iss.Created),
		Updated:     formatTime(iss.Updated),
		Comment:     sampleCommentList{Comments: comments, Total: iss.CommentTotal},
		Reporter:    newSampleUser("", iss.Reporter),
		Components:  sampleNames(iss.Components),
		FixVersions: sampleNames(iss.FixVersions),
		DueDate:     dateOnly(iss.Due),
	}
	if iss.Resolution != "" {
		f.Resolution = &sampleNamed{Name: iss.Resolution}
	}
	if iss.Estimate != "" || iss.Spent != "" {
		f.TimeTracking = &sampleTime{
			OriginalEstimate: iss.Estimate, RemainingEstimate: iss.Remaining, TimeSpent: iss.Spent,
			OriginalEstimateSeconds: iss.EstimateSec, TimeSpentSeconds: iss.SpentSec,
		}
	}
	if iss.Parent != nil {
		f.Parent = sampleRefOf(*iss.Parent)
	}
	for _, l := range iss.Links {
		lt := sampleLinkTypes[l.Relation]
		link := sampleLink{Type: lt}
		if l.Relation == lt.Outward {
			link.OutwardIssue = sampleRefOf(l.IssueRef)
		} else {
			link.InwardIssue = sampleRefOf(l.IssueRef)
		}
		f.IssueLinks = append(f.IssueLinks, link)
	}
	if iss.Assignee != "" {
		u := newSampleUser(iss.Assignee, iss.AssigneeName)
		f.Assignee = &u
	}
	return json.Marshal(sampleIssueWire{ID: iss.ID, Key: iss.Key, Fields: f})
}

func dateOnly(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02")
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05.000-0700")
}

func matchJQL(jql string) []Issue {
	jql = strings.TrimSpace(stripOrderQuoted(jql))
	clauses := splitAND(jql)
	var out []Issue
	for _, s := range sampleSeeds() {
		if matchClauses(s, clauses) {
			out = append(out, s.Issue)
		}
	}
	return out
}

func matchClauses(s seed, clauses []string) bool {
	for _, c := range clauses {
		field, op, val, ok := parseClause(c)
		if !ok {
			continue
		}
		switch field {
		case "assignee":
			if op == "is" {
				if s.Assignee != "" {
					return false
				}
				continue
			}
			if op != "=" {
				return false
			}
			if strings.EqualFold(val, "currentUser()") {
				if s.Assignee != "mchen" {
					return false
				}
			} else if !strings.EqualFold(s.Assignee, val) {
				return false
			}
		case "resolution":
			if op == "=" && strings.EqualFold(val, "unresolved") && s.StatusCategory == "done" {
				return false
			}
		case "project":
			if op == "=" && !strings.EqualFold(s.ProjectKey, val) {
				return false
			}
			if op == "!=" && strings.EqualFold(s.ProjectKey, val) {
				return false
			}
		case "issuetype", "type":
			if op == "=" && !strings.EqualFold(s.Type, val) {
				return false
			}
		case "status":
			if op == "=" && !strings.EqualFold(s.Status, val) {
				return false
			}
		case "reporter":
			if op == "=" && strings.EqualFold(val, "currentUser()") {
				return false
			}
		case "statuscategory":
			want := map[string]string{"to do": "new", "in progress": "indeterminate", "done": "done"}[strings.ToLower(val)]
			if op == "=" && s.StatusCategory != want {
				return false
			}
		case "component":
			if op == "=" && !slices.ContainsFunc(s.Components, func(c string) bool { return strings.EqualFold(c, val) }) {
				return false
			}
		case "sprint":
			if op == "in" && s.Sprint != 42 && s.Sprint != 12 {
				return false
			}
		case "text":
			if op != "~" {
				return false
			}
			blob := strings.ToLower(s.Key + " " + s.Summary + " " + s.Description)
			if val == "" || !strings.Contains(blob, strings.ToLower(val)) {
				return false
			}
		}
	}
	return true
}

func parseClause(clause string) (field, op, val string, ok bool) {
	clause = strings.TrimSpace(clause)
	if clause == "" {
		return "", "", "", false
	}
	parts := strings.Fields(clause)
	if len(parts) < 3 {
		return "", "", "", false
	}
	field = strings.ToLower(parts[0])
	op = strings.ToLower(parts[1])
	if op != "=" && op != "!=" && op != "~" && op != "is" && op != "in" && op != ">=" {
		return "", "", "", false
	}
	rest := strings.TrimSpace(clause[len(parts[0]):])
	rest = strings.TrimSpace(rest[len(op):])
	val = unescapeQuoted(rest)
	return field, op, val, true
}

func unescapeQuoted(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != '"' {
		return s
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			b.WriteByte(s[i+1])
			i++
			continue
		}
		if s[i] == '"' {
			break
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func stripOrderQuoted(jql string) string {
	q := false
	low := strings.ToLower(jql)
	for i := 0; i < len(jql); i++ {
		if jql[i] == '\\' && q && i+1 < len(jql) {
			i++
			continue
		}
		if jql[i] == '"' {
			q = !q
		}
		if !q && i+8 <= len(jql) && low[i:i+8] == "order by" {
			return jql[:i]
		}
	}
	return jql
}

func splitAND(s string) []string {
	var parts []string
	var b strings.Builder
	q := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			q = !q
		}
		if !q && i+5 <= len(s) && strings.EqualFold(s[i:i+5], " and ") {
			parts = append(parts, b.String())
			b.Reset()
			i += 4
			continue
		}
		b.WriteByte(s[i])
	}
	if b.Len() > 0 {
		parts = append(parts, b.String())
	}
	return parts
}

// SampleClient is the in-process site, signed in as Mira Chen.
func SampleClient() *Client {
	rt := &SampleTransport{}
	return &Client{
		Base: "https://jira.kite.test", Auth: "bearer", Secret: "sample",
		HTTP:     &http.Client{Transport: rt},
		SampleRT: rt,
	}
}

func sampleMySprints() ([]byte, int, error) {
	var issues []map[string]any
	for _, s := range sampleSeeds() {
		if s.Assignee != "mchen" || (s.Sprint != 42 && s.Sprint != 12) {
			continue
		}
		board := 7
		if s.Sprint == 12 {
			board = 8
		}
		issues = append(issues, map[string]any{"key": s.Key, "fields": map[string]any{
			"customfield_10004": []map[string]any{{"id": s.Sprint, "name": sampleSprintName(s.Sprint), "state": "active", "boardId": board}},
		}})
	}
	b, err := json.Marshal(map[string]any{"startAt": 0, "maxResults": 200, "total": len(issues), "issues": issues})
	return b, http.StatusOK, err
}
