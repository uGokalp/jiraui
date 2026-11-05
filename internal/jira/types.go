// Package jira talks to a Jira Data Center site: REST API v2 for issues,
// projects and search, and the Software agile API for boards and sprints.
package jira

import "time"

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
	ProjectKey     string    `json:"projectKey"`
	ProjectName    string    `json:"projectName,omitempty"`
	Labels         []string  `json:"labels,omitempty"`
	Created        time.Time `json:"created,omitempty"`
	Updated        time.Time `json:"updated,omitempty"`
	Comments       []Comment `json:"comments,omitempty"`
	CommentTotal   int       `json:"commentTotal,omitempty"`
}

// Comment is one comment on an issue.
type Comment struct {
	ID      string    `json:"id"`
	Author  string    `json:"author"`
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
