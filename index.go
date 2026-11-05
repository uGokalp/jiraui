package main

import (
	"strings"

	"kite/internal/catalog"
	"kite/internal/jira"
)

// issuesFromIndex is the local answer to a JQL the index understands.
// The network page replaces it when the shelf has one. Until then the
// list is whatever this machine already knows, which is how the view
// stays up while Jira is still thinking.
func (a *App) issuesFromIndex(jql string) []jira.Issue {
	if a.cat == nil || !indexUnderstands(jql) {
		return nil
	}
	me := a.me.Name
	if me == "" && a.sample {
		me = "mchen"
	}
	var out []jira.Issue
	for _, it := range a.cat.All() {
		if !indexMatch(it, jql, me) {
			continue
		}
		out = append(out, jira.Issue{
			Key: it.Key, Summary: it.Summary, Status: it.Status, StatusCategory: it.Category,
			Type: it.Type, Assignee: it.Assignee, AssigneeName: it.Assignee,
			ProjectKey: it.Project, Updated: it.Updated,
		})
	}
	return out
}

func indexUnderstands(jql string) bool {
	body := stripOrder(jql)
	if strings.TrimSpace(body) == "" {
		return false
	}
	for _, clause := range splitClauses(body) {
		low := strings.ToLower(strings.TrimSpace(clause))
		switch {
		case low == "":
		case strings.Contains(low, "currentuser()"):
		case strings.Contains(low, "unresolved"):
		case strings.HasPrefix(low, "project"):
		case strings.Contains(low, "text ~"):
		default:
			return false
		}
	}
	return true
}

func indexMatch(it catalog.Item, jql, me string) bool {
	for _, clause := range splitClauses(stripOrder(jql)) {
		c := strings.TrimSpace(clause)
		if c == "" {
			continue
		}
		low := strings.ToLower(c)
		switch {
		case strings.Contains(low, "currentuser()"):
			if me == "" || !strings.EqualFold(it.Assignee, me) {
				return false
			}
		case strings.Contains(low, "unresolved"):
			if it.Category == "done" {
				return false
			}
		case strings.HasPrefix(low, "project"):
			key := clauseValue(c)
			if key == "" || !strings.EqualFold(it.Project, key) {
				return false
			}
		case strings.Contains(low, "text ~"):
			q := strings.ToLower(clauseValue(c))
			blob := strings.ToLower(it.Key + " " + it.Summary)
			if q == "" || !strings.Contains(blob, q) {
				return false
			}
		}
	}
	return true
}

func stripOrder(jql string) string {
	if i := strings.Index(strings.ToLower(jql), "order by"); i >= 0 {
		return jql[:i]
	}
	return jql
}

func splitClauses(s string) []string {
	var parts []string
	var b strings.Builder
	quoted := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			quoted = !quoted
		}
		if !quoted && i+5 <= len(s) && strings.EqualFold(s[i:i+5], " and ") {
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

func clauseValue(clause string) string {
	if i := strings.IndexByte(clause, '"'); i >= 0 {
		rest := clause[i+1:]
		if j := strings.IndexByte(rest, '"'); j >= 0 {
			return rest[:j]
		}
	}
	fields := strings.Fields(clause)
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

type issueGroup struct {
	name     string
	category string
	issues   []jira.Issue
}

// statusGroups gathers issues under their status, in the order a board
// is read: underway, then waiting, then finished.
func statusGroups(issues []jira.Issue) []issueGroup {
	rank := func(name string) int {
		switch name {
		case "In Progress":
			return 0
		case "In Review":
			return 1
		case "To Do":
			return 2
		case "Done":
			return 8
		default:
			return 4
		}
	}
	var names []string
	seen := map[string]int{}
	for _, iss := range issues {
		name := iss.Status
		if name == "" {
			name = "No status"
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = len(names)
		names = append(names, name)
	}
	for i := 1; i < len(names); i++ {
		j := i
		for j > 0 && rank(names[j]) < rank(names[j-1]) {
			names[j], names[j-1] = names[j-1], names[j]
			j--
		}
	}
	groups := make([]issueGroup, len(names))
	for i, name := range names {
		groups[i].name = name
	}
	for _, iss := range issues {
		name := iss.Status
		if name == "" {
			name = "No status"
		}
		g := &groups[seen[name]]
		// seen was assigned before the sort, so look up by name.
		for i := range groups {
			if groups[i].name == name {
				g = &groups[i]
				break
			}
		}
		g.issues = append(g.issues, iss)
		if g.category == "" {
			g.category = iss.StatusCategory
		}
	}
	return groups
}
