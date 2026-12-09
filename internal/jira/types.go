// Package jira talks to a Jira Data Center site: REST API v2 for issues,
// projects and search, and the Software agile API for boards and sprints.
package jira

import (
	"encoding/json"
	"time"
)

// Issue is one issue, reduced to what the app shows.
type Issue struct {
	ID             string    `json:"id"`
	Key            string    `json:"key"`
	Summary        string    `json:"summary"`
	Description    string    `json:"description,omitempty"`
	Type           string    `json:"type"`
	Status         string    `json:"status"`
	StatusCategory string    `json:"statusCategory"`
	Priority       string    `json:"priority,omitempty"`
	Assignee       string    `json:"assignee,omitempty"`
	AssigneeName   string    `json:"assigneeName,omitempty"`
	Reporter       string    `json:"reporter,omitempty"`
	AssigneeAvatar string    `json:"assigneeAvatar,omitempty"`
	ReporterAvatar string    `json:"reporterAvatar,omitempty"`
	ProjectKey     string    `json:"projectKey"`
	ProjectName    string    `json:"projectName,omitempty"`
	Labels         []string  `json:"labels,omitempty"`
	Created        time.Time `json:"created,omitempty"`
	Updated        time.Time `json:"updated,omitempty"`
	Comments       []Comment `json:"comments,omitempty"`
	CommentTotal   int       `json:"commentTotal,omitempty"`

	Resolution  string      `json:"resolution,omitempty"`
	Components  []string    `json:"components,omitempty"`
	FixVersions []string    `json:"fixVersions,omitempty"`
	Versions    []string    `json:"versions,omitempty"`
	Due         time.Time   `json:"due,omitempty"`
	Environment string      `json:"environment,omitempty"`
	Estimate    string      `json:"estimate,omitempty"`
	Remaining   string      `json:"remaining,omitempty"`
	Spent       string      `json:"spent,omitempty"`
	EstimateSec int         `json:"estimateSec,omitempty"`
	SpentSec    int         `json:"spentSec,omitempty"`
	StoryPoints string      `json:"storyPoints,omitempty"`
	EpicKey     string      `json:"epicKey,omitempty"`
	EpicName    string      `json:"epicName,omitempty"`
	Sprints     []string    `json:"sprints,omitempty"`
	Parent      *IssueRef   `json:"parent,omitempty"`
	Subtasks    []IssueRef  `json:"subtasks,omitempty"`
	Links       []IssueLink `json:"links,omitempty"`
	Extra       []Field     `json:"extra,omitempty"`
	WebLinks    []WebLink   `json:"webLinks,omitempty"`

	// Absent names the custom fields kite reads, such as storyPoints, that
	// the site does not have for this issue, as opposed to having empty.
	Absent []string `json:"absent,omitempty"`

	// Fields holds every field as the site sent it, to compare an issue
	// before and after a change.
	Fields map[string]json.RawMessage `json:"-"`
}

// WebLink is a link from the issue to a page outside Jira, such as a
// Confluence page or a pull request.
type WebLink struct {
	Title    string `json:"title"`
	URL      string `json:"url"`
	Relation string `json:"relation,omitempty"`
	Source   string `json:"source,omitempty"`
}

// IssueRef is another issue as this one mentions it.
type IssueRef struct {
	Key            string `json:"key"`
	Summary        string `json:"summary,omitempty"`
	Type           string `json:"type,omitempty"`
	Status         string `json:"status,omitempty"`
	StatusCategory string `json:"statusCategory,omitempty"`
}

// IssueLink is a link to another issue, with the wording from this side,
// such as "blocks" or "is blocked by".
type IssueLink struct {
	Relation string `json:"relation"`
	IssueRef
}

// Field is a custom field the site added, already turned into text.
type Field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Comment is one comment on an issue.
type Comment struct {
	ID      string    `json:"id"`
	Author  string    `json:"author"`
	Avatar  string    `json:"avatar,omitempty"`
	Body    string    `json:"body"`
	Created time.Time `json:"created,omitempty"`
}

// Page is one window of a search or a sprint.
type Page struct {
	Start  int     `json:"start"`
	Limit  int     `json:"limit"`
	Total  int     `json:"total"`
	Issues []Issue `json:"issues"`
}

// Project is a Jira project.
type Project struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Board is a Software board.
type Board struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	ProjectKey string `json:"projectKey,omitempty"`
}

// Sprint is a sprint on a board.
type Sprint struct {
	ID      int       `json:"id"`
	Name    string    `json:"name"`
	State   string    `json:"state"`
	Goal    string    `json:"goal,omitempty"`
	Start   time.Time `json:"start,omitempty"`
	End     time.Time `json:"end,omitempty"`
	BoardID int       `json:"boardId,omitempty"`
}

// User is the signed-in account.
type User struct {
	Name    string `json:"name"`
	Display string `json:"display"`
	Email   string `json:"email,omitempty"`
	Avatar  string `json:"avatar,omitempty"`

	Inactive bool `json:"inactive,omitempty"`
}

// Server describes the site.
type Server struct {
	Title      string `json:"title"`
	Version    string `json:"version"`
	BaseURL    string `json:"baseUrl"`
	Deployment string `json:"deployment"`
}

// Filter is a saved JQL filter.
type Filter struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	JQL  string `json:"jql"`
}
