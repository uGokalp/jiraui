package main

import (
	"slices"
	"strings"
	"time"

	"kite/internal/jira"
	"kite/internal/wiki"
)

// field is one printable property of an issue. api names the Jira fields a
// search must ask for to fill it; "*" means the custom fields, which need
// every navigable field and their names.
type field struct {
	name string
	doc  string
	api  string
	get  func(r *renderer, iss *jira.Issue) any
}

type comment struct {
	Author  string `json:"author"`
	Created string `json:"created"`
	Body    string `json:"body"`
}

var fieldList = []field{
	{"key", "Issue key", "", func(r *renderer, i *jira.Issue) any { return i.Key }},
	{"summary", "Summary", "summary", func(r *renderer, i *jira.Issue) any { return i.Summary }},
	{"url", "Browser address of the issue", "", func(r *renderer, i *jira.Issue) any { return r.url(i.Key) }},
	{"project", "Project key", "project", func(r *renderer, i *jira.Issue) any { return i.ProjectKey }},
	{"type", "Issue type", "issuetype", func(r *renderer, i *jira.Issue) any { return i.Type }},
	{"status", "Status", "status", func(r *renderer, i *jira.Issue) any { return i.Status }},
	{"statusCategory", "new, indeterminate or done", "status", func(r *renderer, i *jira.Issue) any { return i.StatusCategory }},
	{"priority", "Priority", "priority", func(r *renderer, i *jira.Issue) any { return i.Priority }},
	{"resolution", "Resolution, empty while unresolved", "resolution", func(r *renderer, i *jira.Issue) any { return i.Resolution }},
	{"assignee", "Assignee display name", "assignee", func(r *renderer, i *jira.Issue) any { return i.AssigneeName }},
	{"assigneeLogin", "Assignee user name, for JQL", "assignee", func(r *renderer, i *jira.Issue) any { return i.Assignee }},
	{"reporter", "Reporter display name", "reporter", func(r *renderer, i *jira.Issue) any { return i.Reporter }},
	{"created", "Created", "created", func(r *renderer, i *jira.Issue) any { return i.Created }},
	{"updated", "Last updated", "updated", func(r *renderer, i *jira.Issue) any { return i.Updated }},
	{"due", "Due date", "duedate", func(r *renderer, i *jira.Issue) any {
		if i.Due.IsZero() {
			return ""
		}
		return i.Due.UTC().Format(time.DateOnly)
	}},
	{"labels", "Labels", "labels", func(r *renderer, i *jira.Issue) any { return i.Labels }},
	{"components", "Components", "components", func(r *renderer, i *jira.Issue) any { return i.Components }},
	{"fixVersions", "Fix versions", "fixVersions", func(r *renderer, i *jira.Issue) any { return i.FixVersions }},
	{"versions", "Affects versions", "versions", func(r *renderer, i *jira.Issue) any { return i.Versions }},
	{"sprints", "Sprint names", "*", func(r *renderer, i *jira.Issue) any { return i.Sprints }},
	{"epic", "Epic key", "*", func(r *renderer, i *jira.Issue) any { return i.EpicKey }},
	{"epicName", "Epic name, on epics", "*", func(r *renderer, i *jira.Issue) any { return i.EpicName }},
	{"storyPoints", "Story points", "*", func(r *renderer, i *jira.Issue) any { return i.StoryPoints }},
	{"estimate", "Original estimate", "timetracking", func(r *renderer, i *jira.Issue) any { return i.Estimate }},
	{"remaining", "Remaining estimate", "timetracking", func(r *renderer, i *jira.Issue) any { return i.Remaining }},
	{"spent", "Time logged", "timetracking", func(r *renderer, i *jira.Issue) any { return i.Spent }},
	{"parent", "Parent issue", "parent", func(r *renderer, i *jira.Issue) any { return i.Parent }},
	{"subtasks", "Sub-tasks", "subtasks", func(r *renderer, i *jira.Issue) any { return i.Subtasks }},
	{"links", "Linked issues, with the relation from this side", "issuelinks", func(r *renderer, i *jira.Issue) any { return i.Links }},
	{"webLinks", "Links to pages outside Jira; only on `kite issue`", "", func(r *renderer, i *jira.Issue) any { return i.WebLinks }},
	{"extra", "Other custom fields the site added, as text", "*", func(r *renderer, i *jira.Issue) any { return i.Extra }},
	{"environment", "Environment", "environment", func(r *renderer, i *jira.Issue) any { return r.text(i.Environment) }},
	{"description", "Description, as --description says", "description", func(r *renderer, i *jira.Issue) any { return r.text(i.Description) }},
	{"commentCount", "Number of comments", "comment", func(r *renderer, i *jira.Issue) any { return i.CommentTotal }},
	{"comments", "Latest comments, as many as --comments says", "comment", func(r *renderer, i *jira.Issue) any { return r.comments(i) }},
}

const (
	listDefault  = "key,type,status,priority,assignee,updated,summary"
	issueDefault = "key,summary,url,project,type,status,priority,resolution,assignee,reporter,created,updated,due,labels,components,fixVersions,versions,sprints,epic,epicName,storyPoints,estimate,remaining,spent,parent,subtasks,links,webLinks,extra,environment,description,commentCount,comments"
	indexFields  = "summary,status,issuetype,project,assignee,updated"
)

func fieldByName(name string) (field, bool) {
	for _, f := range fieldList {
		if strings.EqualFold(f.name, name) {
			return f, true
		}
	}
	return field{}, false
}

// pickFields reads --fields against the command's defaults. "all" is every
// field; a list that starts with + adds to the defaults.
func pickFields(spec, defaults string) ([]field, error) {
	switch {
	case spec == "":
		spec = defaults
	case spec == "all":
		spec = issueDefault
	case strings.HasPrefix(spec, "+"):
		spec = defaults + "," + strings.TrimPrefix(spec, "+")
	}
	var out []field
	for _, name := range strings.Split(spec, ",") {
		name = strings.TrimSpace(strings.TrimPrefix(name, "+"))
		if name == "" {
			continue
		}
		f, ok := fieldByName(name)
		if !ok {
			return nil, usage("unknown field " + name + "; `kite schema` lists them")
		}
		if !slices.ContainsFunc(out, func(g field) bool { return g.name == f.name }) {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return nil, usage("--fields is empty")
	}
	return out, nil
}

// searchFields is the Jira field list a search needs for fs, plus what the
// local index stores, so indexing never blanks a row.
func searchFields(fs []field) string {
	set := strings.Split(indexFields, ",")
	custom := false
	for _, f := range fs {
		if f.api == "*" {
			custom = true
		} else if f.api != "" && !slices.Contains(set, f.api) {
			set = append(set, f.api)
		}
	}
	if custom {
		set = append([]string{"*navigable"}, set...)
	}
	return strings.Join(set, ",")
}

func (r *renderer) text(src string) string {
	switch r.o.desc {
	case "none":
		return ""
	case "raw":
		return src
	case "plain":
		return wiki.Plain(src)
	}
	return strings.TrimSpace(wiki.ToMarkdown(src))
}

func (r *renderer) comments(i *jira.Issue) []comment {
	n := r.o.comments
	if n == -2 {
		n = 20
	}
	list := i.Comments
	if n >= 0 && len(list) > n {
		list = list[len(list)-n:]
	}
	out := make([]comment, 0, len(list))
	mode := r.o.desc
	if mode == "none" {
		mode = "md"
	}
	sub := renderer{o: options{desc: mode}}
	for _, c := range list {
		out = append(out, comment{Author: c.Author, Created: stamp(c.Created), Body: sub.text(c.Body)})
	}
	return out
}
