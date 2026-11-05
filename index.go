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
		field, op, val, ok := indexClause(clause)
		if !ok {
			continue
		}
		switch field {
		case "assignee":
			if op != "=" {
				return false
			}
			if strings.EqualFold(val, "currentUser()") {
				if me == "" || !strings.EqualFold(it.Assignee, me) {
					return false
				}
			} else if !strings.EqualFold(it.Assignee, val) {
				return false
			}
		case "resolution":
			if op == "=" && strings.EqualFold(val, "unresolved") && it.Category == "done" {
				return false
			}
		case "project":
			if op == "=" && !strings.EqualFold(it.Project, val) {
				return false
			}
			if op == "!=" && strings.EqualFold(it.Project, val) {
				return false
			}
		case "text":
			if op != "~" {
				return false
			}
			blob := strings.ToLower(it.Key + " " + it.Summary)
			if val == "" || !strings.Contains(blob, strings.ToLower(val)) {
				return false
			}
		}
	}
	return true
}

func indexClause(clause string) (field, op, val string, ok bool) {
	clause = strings.TrimSpace(clause)
	parts := strings.Fields(clause)
	if len(parts) < 3 {
		return "", "", "", false
	}
	field = strings.ToLower(parts[0])
	op = parts[1]
	if op != "=" && op != "!=" && op != "~" {
		return "", "", "", false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(clause[len(parts[0]):]), op))
	val = clauseValue(rest)
	return field, op, val, true
}

func stripOrder(jql string) string {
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
	clause = strings.TrimSpace(clause)
	if len(clause) >= 2 && clause[0] == '"' {
		var b strings.Builder
		for i := 1; i < len(clause); i++ {
			if clause[i] == '\\' && i+1 < len(clause) {
				b.WriteByte(clause[i+1])
				i++
				continue
			}
			if clause[i] == '"' {
				break
			}
			b.WriteByte(clause[i])
		}
		return b.String()
	}
	fields := strings.Fields(clause)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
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
