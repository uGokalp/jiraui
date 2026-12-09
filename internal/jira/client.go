package jira

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	apiRoot   = "/rest/api/2"
	agileRoot = "/rest/agile/1.0"
	fields    = "summary,description,status,issuetype,priority,assignee,reporter,project,updated,created,labels,comment"
)

// ErrUnauthorized means the site rejected the sign-in.
var ErrUnauthorized = errors.New("jira: not signed in")

// ErrForbidden means the user may not see or change this.
var ErrForbidden = errors.New("jira: forbidden")

// ErrRejected means the site refused a change, such as a missing required
// field or a status the workflow does not allow.
var ErrRejected = errors.New("jira: rejected")

// ErrNotFound means the issue or page does not exist.
var ErrNotFound = errors.New("jira: not found")

// ErrRedirected means the site answered a change with a redirect, which
// Go would follow as a GET; the change was not made.
var ErrRedirected = errors.New("jira: the site answered the change with a redirect")

// HTMLError means a proxy or a sign-in page returned a document.
var HTMLError = errors.New("jira returned a web page instead of JSON")

// Client is one site.
type Client struct {
	Base     string
	Auth     string // "bearer" or "basic"
	User     string
	Secret   string
	HTTP     *http.Client
	SampleRT *SampleTransport

	writeHTTP *http.Client

	// DryRun records writes in Planned instead of sending them.
	DryRun  bool
	Planned []Request

	sprintMu    sync.Mutex
	sprintField string
}

// New builds a client for a Data Center site. caFile is an optional PEM
// bundle added to the system roots, for a company proxy that signs TLS.
func New(base, auth, user, secret, caFile string) (*Client, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return nil, errors.New("the site address is empty")
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("the site address needs a host, like https://jira.example.com")
	}
	// A browser address such as /browse/PLAT-1 is the site people paste.
	// The API lives at the origin, plus a context path if there is one.
	path := u.Path
	for _, cut := range []string{"/browse/", "/rest/", "/secure/", "/projects/", "/issues/"} {
		if i := strings.Index(path, cut); i >= 0 {
			path = path[:i]
		}
	}
	u.Path = strings.TrimRight(path, "/")
	u.RawQuery, u.Fragment = "", ""
	base = strings.TrimRight(u.String(), "/")
	transport, err := transport(caFile)
	if err != nil {
		return nil, err
	}
	slow := transport.Clone()
	slow.ResponseHeaderTimeout = 0
	return &Client{
		Base: base, Auth: auth, User: user, Secret: strings.TrimSpace(secret),
		HTTP: &http.Client{Timeout: 60 * time.Second, Transport: transport},
		writeHTTP: &http.Client{Transport: slow, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

func transport(caFile string) (*http.Transport, error) {
	var t *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		t = base.Clone()
	} else {
		t = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	t.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	t.TLSHandshakeTimeout = 12 * time.Second
	t.ResponseHeaderTimeout = 40 * time.Second
	t.ExpectContinueTimeout = time.Second
	t.MaxIdleConns = 16
	t.MaxIdleConnsPerHost = 16
	t.IdleConnTimeout = 90 * time.Second
	if os.Getenv("KITE_HTTP1") == "1" {
		t.ForceAttemptHTTP2 = false
		t.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	}
	if caFile == "" {
		return t, nil
	}
	pem, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("certificate file: %w", err)
	}
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(pem) {
		return nil, errors.New("the certificate file has no PEM certificates")
	}
	t.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	return t, nil
}

func (c *Client) endpoint(path string, q url.Values) string {
	if len(q) == 0 {
		return c.Base + path
	}
	return c.Base + path + "?" + q.Encode()
}

func readLimited(r io.Reader, contentLen, limit int64) ([]byte, error) {
	lr := io.LimitReader(r, limit)
	if contentLen > 0 {
		n := contentLen
		if n > limit {
			n = limit
		}
		buf := bytes.NewBuffer(make([]byte, 0, n))
		_, err := buf.ReadFrom(lr)
		return buf.Bytes(), err
	}
	return io.ReadAll(lr)
}

type fetched struct {
	body []byte
	etag string
	code int
}

// get reads, trying again twice when the site is busy or drops a
// connection it had taken, as reading twice changes nothing. A site that
// cannot be reached or is slow fails at once, so the cache can answer.
func (c *Client) get(ctx context.Context, path string, q url.Values, etag string) (fetched, error) {
	var res fetched
	var err error
	for attempt, wait := 0, 500*time.Millisecond; ; attempt, wait = attempt+1, wait*3 {
		res, err = c.do(ctx, http.MethodGet, path, q, nil, etag)
		if err == nil || attempt == 2 || !transient(res.code, err) {
			return res, err
		}
		select {
		case <-ctx.Done():
			return res, err
		case <-time.After(wait):
		}
	}
}

func transient(code int, err error) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	var ne net.Error
	var op *net.OpError
	var dns *net.DNSError
	switch {
	case code != 0, !errors.As(err, &ne), ne.Timeout(), errors.As(err, &dns),
		errors.As(err, &op) && op.Op == "dial", errors.Is(err, context.Canceled):
		return false
	}
	return true
}

// Request is a write, as DryRun records it.
type Request struct {
	Method string `json:"method"`
	URL    string `json:"url"`
	Body   any    `json:"body,omitempty"`
}

// send makes a change. Under DryRun it records the request and answers
// as if the site had accepted it.
func (c *Client) send(ctx context.Context, method, path string, body any) (fetched, error) {
	if c.DryRun {
		c.Planned = append(c.Planned, Request{Method: method, URL: c.endpoint(path, nil), Body: body})
		return fetched{code: http.StatusNoContent}, nil
	}
	return c.do(ctx, method, path, nil, body, "")
}

func (c *Client) do(ctx context.Context, method, path string, q url.Values, payload any, etag string) (fetched, error) {
	raw := c.endpoint(path, q)
	var reqBody io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return fetched{}, err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, raw, reqBody)
	if err != nil {
		return fetched{}, err
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Atlassian-Token", "no-check")
	}
	req.Header.Set("User-Agent", "Kite/0.1")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	switch {
	case strings.EqualFold(c.Auth, "basic"):
		req.SetBasicAuth(c.User, c.Secret)
	case c.Secret != "":
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	hc := c.HTTP
	if method != http.MethodGet && c.writeHTTP != nil {
		hc = c.writeHTTP
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fetched{}, err
	}
	defer resp.Body.Close()
	if method != http.MethodGet && resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return fetched{code: resp.StatusCode}, fmt.Errorf("%w to %s", ErrRedirected, resp.Header.Get("Location"))
	}
	if resp.StatusCode == http.StatusNotModified {
		et := resp.Header.Get("ETag")
		if et == "" {
			et = etag
		}
		return fetched{etag: et, code: resp.StatusCode}, nil
	}
	body, readErr := readLimited(resp.Body, resp.ContentLength, 8<<20)
	_, _ = io.Copy(io.Discard, resp.Body)
	out := fetched{body: body, etag: resp.Header.Get("ETag"), code: resp.StatusCode}
	if resp.StatusCode == http.StatusUnauthorized {
		return out, fmt.Errorf("%w (%s)", ErrUnauthorized, snippet(body))
	}
	if resp.StatusCode == http.StatusForbidden {
		return out, fmt.Errorf("%w: %s", ErrForbidden, snippet(body))
	}
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusUnprocessableEntity {
		return out, fmt.Errorf("%w: %s", ErrRejected, snippet(body))
	}
	ok := resp.StatusCode >= 200 && resp.StatusCode < 300
	if readErr != nil && !(ok && method != http.MethodGet) {
		return out, readErr
	}
	if resp.StatusCode == http.StatusNotFound {
		return out, fmt.Errorf("%w", ErrNotFound)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("jira: %s %s", resp.Status, snippet(body))
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return out, nil
	}
	if looksLikeHTML(body) || strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		return out, HTMLError
	}
	return out, nil
}

func looksLikeHTML(body []byte) bool {
	b := bytes.TrimSpace(body)
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	b = bytes.TrimSpace(b)
	return len(b) > 0 && b[0] == '<'
}

func snippet(body []byte) string {
	s := strings.TrimSpace(string(body))
	var msg struct {
		Messages []string          `json:"errorMessages"`
		Errors   map[string]string `json:"errors"`
	}
	if json.Unmarshal(body, &msg) == nil && (len(msg.Messages) > 0 || len(msg.Errors) > 0) {
		parts := append([]string{}, msg.Messages...)
		for k, v := range msg.Errors {
			parts = append(parts, k+": "+v)
		}
		s = strings.Join(parts, "; ")
	}
	if len(s) > 180 {
		s = s[:180]
	}
	return s
}

func (c *Client) Search(ctx context.Context, jql string, start, limit int, etag string) (Page, string, bool, error) {
	q := url.Values{}
	q.Set("jql", jql)
	q.Set("startAt", strconv.Itoa(start))
	q.Set("maxResults", strconv.Itoa(limit))
	q.Set("fields", fields)
	res, err := c.get(ctx, apiRoot+"/search", q, etag)
	if err != nil || res.code == http.StatusNotModified {
		return Page{}, res.etag, res.code == http.StatusNotModified, err
	}
	page, err := parsePage(res.body)
	return page, res.etag, false, err
}

// SearchFields runs a search that asks for the given fields. A list with
// "*navigable" or "*all" also reads the custom fields by name: story
// points, epic, sprint and the rest. An empty list is Search's fields.
func (c *Client) SearchFields(ctx context.Context, jql string, start, limit int, fieldList string) (Page, error) {
	q := url.Values{}
	q.Set("jql", jql)
	q.Set("startAt", strconv.Itoa(start))
	q.Set("maxResults", strconv.Itoa(limit))
	if fieldList == "" {
		fieldList = fields
	}
	q.Set("fields", fieldList)
	if strings.Contains(fieldList, "*") {
		q.Set("expand", "names")
	}
	res, err := c.get(ctx, apiRoot+"/search", q, "")
	if err != nil {
		return Page{}, err
	}
	return parsePageCustom(res.body)
}

// Filter returns one saved filter, which need not be a favourite.
func (c *Client) Filter(ctx context.Context, id string) (Filter, error) {
	if id == "" || strings.ContainsAny(id, "/\\?#") {
		return Filter{}, ErrNotFound
	}
	res, err := c.get(ctx, apiRoot+"/filter/"+url.PathEscape(id), nil, "")
	if err != nil {
		return Filter{}, err
	}
	list, err := parseFilters(append(append([]byte{'['}, res.body...), ']'))
	if err != nil || len(list) == 0 {
		return Filter{}, ErrNotFound
	}
	return list[0], nil
}

func (c *Client) Issue(ctx context.Context, key, etag string) (Issue, string, bool, error) {
	if key == "" || key == "." || key == ".." || strings.ContainsAny(key, "/\\?#") {
		return Issue{}, "", false, ErrNotFound
	}
	q := url.Values{}
	q.Set("fields", "*all")
	q.Set("expand", "names")
	links := make(chan []WebLink, 1)
	go func() { links <- c.webLinks(ctx, key) }()
	res, err := c.get(ctx, apiRoot+"/issue/"+url.PathEscape(key), q, etag)
	if err != nil || res.code == http.StatusNotModified {
		return Issue{}, res.etag, res.code == http.StatusNotModified, err
	}
	iss, err := parseIssue(res.body)
	if err == nil {
		iss.WebLinks = <-links
	}
	return iss, res.etag, false, err
}

// webLinks reads the remote links of an issue. A site that refuses them
// still shows the issue, so errors leave the list empty.
func (c *Client) webLinks(ctx context.Context, key string) []WebLink {
	res, err := c.get(ctx, apiRoot+"/issue/"+url.PathEscape(key)+"/remotelink", nil, "")
	if err != nil {
		return nil
	}
	return parseWebLinks(res.body)
}

func (c *Client) Projects(ctx context.Context, etag string) ([]Project, string, bool, error) {
	res, err := c.get(ctx, apiRoot+"/project", nil, etag)
	if err != nil || res.code == http.StatusNotModified {
		return nil, res.etag, res.code == http.StatusNotModified, err
	}
	list, err := parseProjects(res.body)
	return list, res.etag, false, err
}

func (c *Client) Myself(ctx context.Context, etag string) (User, string, bool, error) {
	res, err := c.get(ctx, apiRoot+"/myself", nil, etag)
	if err != nil || res.code == http.StatusNotModified {
		return User{}, res.etag, res.code == http.StatusNotModified, err
	}
	u, err := parseUser(res.body)
	return u, res.etag, false, err
}

func (c *Client) Server(ctx context.Context, etag string) (Server, string, bool, error) {
	res, err := c.get(ctx, apiRoot+"/serverInfo", nil, etag)
	if err != nil || res.code == http.StatusNotModified {
		return Server{}, res.etag, res.code == http.StatusNotModified, err
	}
	s, err := parseServer(res.body)
	return s, res.etag, false, err
}

func (c *Client) Filters(ctx context.Context, etag string) ([]Filter, string, bool, error) {
	res, err := c.get(ctx, apiRoot+"/filter/favourite", nil, etag)
	if err != nil || res.code == http.StatusNotModified {
		return nil, res.etag, res.code == http.StatusNotModified, err
	}
	list, err := parseFilters(res.body)
	return list, res.etag, false, err
}

func (c *Client) Boards(ctx context.Context, etag string) ([]Board, string, bool, error) {
	var all []Board
	var gotETag string
	for start, n := 0, 0; n < 20; n++ {
		q := url.Values{}
		q.Set("maxResults", "50")
		q.Set("startAt", strconv.Itoa(start))
		useETag := ""
		if n == 0 {
			useETag = etag
		}
		res, err := c.get(ctx, agileRoot+"/board", q, useETag)
		if err != nil {
			return nil, res.etag, false, err
		}
		if n == 0 && res.code == http.StatusNotModified {
			return nil, res.etag, true, nil
		}
		list, last, err := parseBoards(res.body)
		if err != nil {
			return nil, "", false, err
		}
		if n == 0 {
			gotETag = res.etag
		}
		all = append(all, list...)
		start += len(list)
		if last || len(list) < 50 {
			break
		}
	}
	return all, gotETag, false, nil
}

func (c *Client) Sprints(ctx context.Context, boardID int, etag string) ([]Sprint, string, bool, error) {
	var all []Sprint
	var gotETag string
	for start, n := 0, 0; n < 10; n++ {
		q := url.Values{}
		q.Set("state", "active,future,closed")
		q.Set("maxResults", "50")
		q.Set("startAt", strconv.Itoa(start))
		useETag := ""
		if n == 0 {
			useETag = etag
		}
		res, err := c.get(ctx, fmt.Sprintf("%s/board/%d/sprint", agileRoot, boardID), q, useETag)
		if err != nil {
			return nil, res.etag, false, err
		}
		if n == 0 && res.code == http.StatusNotModified {
			return nil, res.etag, true, nil
		}
		list, last, err := parseSprints(res.body)
		if err != nil {
			return nil, "", false, err
		}
		if n == 0 {
			gotETag = res.etag
		}
		all = append(all, list...)
		start += len(list)
		if last || len(list) < 50 {
			break
		}
	}
	return all, gotETag, false, nil
}

func (c *Client) SprintIssues(ctx context.Context, sprintID, start, limit int, etag string) (Page, string, bool, error) {
	q := url.Values{}
	q.Set("startAt", strconv.Itoa(start))
	q.Set("maxResults", strconv.Itoa(limit))
	q.Set("fields", fields)
	res, err := c.get(ctx, fmt.Sprintf("%s/sprint/%d/issue", agileRoot, sprintID), q, etag)
	if err != nil || res.code == http.StatusNotModified {
		return Page{}, res.etag, res.code == http.StatusNotModified, err
	}
	page, err := parsePage(res.body)
	return page, res.etag, false, err
}

// MySprintsJQL finds the issues of open sprints assigned to the
// signed-in user. Reported and watched issues sit in other teams' sprints
// too, so those count only where nothing is assigned (TakingPartJQL).
const (
	MySprintsJQL  = "sprint in openSprints() AND assignee = currentUser()"
	TakingPartJQL = "sprint in openSprints() AND (reporter = currentUser() OR watcher = currentUser())"
)

// SprintField returns the id of the Sprint field, which every site names
// differently, such as customfield_10004.
func (c *Client) SprintField(ctx context.Context) (string, error) {
	c.sprintMu.Lock()
	id := c.sprintField
	c.sprintMu.Unlock()
	if id != "" {
		return id, nil
	}
	res, err := c.get(ctx, apiRoot+"/field", nil, "")
	if err != nil {
		return "", err
	}
	id = parseSprintField(res.body)
	if id == "" {
		return "", errors.New("jira: this site has no Sprint field")
	}
	c.sprintMu.Lock()
	c.sprintField = id
	c.sprintMu.Unlock()
	return id, nil
}

// MySprints returns the active sprints that hold issues of the signed-in
// user, the sprints of their team, without asking every board.
func (c *Client) MySprints(ctx context.Context, etag string) ([]Sprint, string, bool, error) {
	field, err := c.SprintField(ctx)
	if err != nil {
		return nil, "", false, err
	}
	search := func(jql, etag string) (fetched, error) {
		q := url.Values{}
		q.Set("jql", jql)
		q.Set("maxResults", "200")
		q.Set("fields", field)
		return c.get(ctx, apiRoot+"/search", q, etag)
	}
	res, err := search(MySprintsJQL, etag)
	if err != nil || res.code == http.StatusNotModified {
		return nil, res.etag, res.code == http.StatusNotModified, err
	}
	list, err := parseIssueSprints(res.body, field)
	if err != nil || len(list) > 0 {
		return list, res.etag, false, err
	}
	more, err := search(TakingPartJQL, "")
	if err != nil {
		return nil, "", false, err
	}
	list, err = parseIssueSprints(more.body, field)
	return list, res.etag, false, err
}

// Components returns the names of a project's components.
func (c *Client) Components(ctx context.Context, project, etag string) ([]string, string, bool, error) {
	res, err := c.get(ctx, apiRoot+"/project/"+url.PathEscape(project)+"/components", nil, etag)
	if err != nil || res.code == http.StatusNotModified {
		return nil, res.etag, res.code == http.StatusNotModified, err
	}
	var raw []rawNamed
	if err := json.Unmarshal(res.body, &raw); err != nil {
		return nil, "", false, err
	}
	return names(raw), res.etag, false, nil
}

// CustomAvatar reports whether a picture is one the user chose: uploaded
// to Jira (ownerId) or from a service such as Gravatar. Jira's stock
// pictures read worse than initials, so those are left out.
func (c *Client) CustomAvatar(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	if base, err := url.Parse(c.Base); err == nil && strings.EqualFold(u.Host, base.Host) {
		return u.Query().Get("ownerId") != ""
	}
	return u.Scheme == "https"
}

// Avatar downloads a user's picture. The site's own pictures need the
// sign-in; others are fetched without it.
func (c *Client) Avatar(ctx context.Context, raw, etag string) ([]byte, string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, "", false, err
	}
	req.Header.Set("Accept", "image/png,image/jpeg,image/webp,image/gif")
	req.Header.Set("User-Agent", "Kite/0.1")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if base, err := url.Parse(c.Base); err == nil && strings.EqualFold(req.URL.Host, base.Host) {
		switch {
		case strings.EqualFold(c.Auth, "basic"):
			req.SetBasicAuth(c.User, c.Secret)
		case c.Secret != "":
			req.Header.Set("Authorization", "Bearer "+c.Secret)
		}
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, "", false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil, resp.Header.Get("ETag"), true, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", false, fmt.Errorf("avatar: %s", resp.Status)
	}
	body, err := readLimited(resp.Body, resp.ContentLength, 2<<20)
	return body, resp.Header.Get("ETag"), false, err
}

// Sprint returns one sprint, with its goal.
func (c *Client) Sprint(ctx context.Context, id int, etag string) (Sprint, string, bool, error) {
	res, err := c.get(ctx, fmt.Sprintf("%s/sprint/%d", agileRoot, id), nil, etag)
	if err != nil || res.code == http.StatusNotModified {
		return Sprint{}, res.etag, res.code == http.StatusNotModified, err
	}
	var raw struct {
		ID     int    `json:"id"`
		Name   string `json:"name"`
		State  string `json:"state"`
		Goal   string `json:"goal"`
		Origin int    `json:"originBoardId"`
	}
	if err := json.Unmarshal(res.body, &raw); err != nil {
		return Sprint{}, "", false, err
	}
	return Sprint{ID: raw.ID, Name: raw.Name, State: raw.State, Goal: raw.Goal, BoardID: raw.Origin}, res.etag, false, nil
}
