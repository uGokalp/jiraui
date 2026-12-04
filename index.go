package main

import (
	"strings"

	"kite/internal/catalog"
	"kite/internal/jira"
)

type parsedClause struct {
	field  string
	op     string
	val    string
	valLow string
}

func compileIndexJQL(jql string) ([]parsedClause, bool) {
	body := stripOrder(jql)
	if strings.TrimSpace(body) == "" {
		return nil, false
	}
	rawClauses := splitClauses(body)
	compiled := make([]parsedClause, 0, len(rawClauses))
	for _, clause := range rawClauses {
		low := strings.ToLower(strings.TrimSpace(clause))
		switch {
		case low == "":
			continue
		case strings.Contains(low, "currentuser()"):
		case strings.Contains(low, "unresolved"):
		case strings.HasPrefix(low, "project"):
		case strings.Contains(low, "text ~"):
		default:
			return nil, false
		}
		if field, op, val, ok := indexClause(clause); ok {
			compiled = append(compiled, parsedClause{
				field:  field,
				op:     op,
				val:    val,
				valLow: strings.ToLower(val),
			})
		}
	}
	return compiled, true
}

func matchCompiled(it catalog.Item, clauses []parsedClause, me string) bool {
	for i := range clauses {
		cl := &clauses[i]
		switch cl.field {
		case "assignee":
			if cl.op != "=" {
				return false
			}
			if cl.valLow == "currentuser()" {
				if me == "" || !strings.EqualFold(it.Assignee, me) {
					return false
				}
			} else if !strings.EqualFold(it.Assignee, cl.val) {
				return false
			}
		case "resolution":
			if cl.op == "=" && cl.valLow == "unresolved" && it.Category == "done" {
				return false
			}
		case "project":
			if cl.op == "=" && !strings.EqualFold(it.Project, cl.val) {
				return false
			}
			if cl.op == "!=" && strings.EqualFold(it.Project, cl.val) {
				return false
			}
		case "text":
			if cl.op != "~" || cl.valLow == "" {
				return false
			}
			if !containsFold(it.Key, cl.valLow) && !containsFold(it.Summary, cl.valLow) {
				return false
			}
		}
	}
	return true
}

// issuesFromIndex is the local answer to a JQL the index understands.
// The network page replaces it when the shelf has one. Until then the
// list is whatever this machine already knows, which is how the view
// stays up while Jira is still thinking.
func (a *App) issuesFromIndex(jql string) []jira.Issue {
	issues, _ := a.issuesFromIndexCached(jql)
	return issues
}

func (a *App) issuesFromIndexCached(jql string) ([]jira.Issue, []issueGroup) {
	if a.cat == nil {
		return nil, nil
	}
	me := a.me.Name
	if me == "" && a.sample {
		me = "mchen"
	}
	ver := a.cat.Version()
	if a.indexCache.valid && a.indexCache.jql == jql && a.indexCache.me == me && a.indexCache.catVer == ver {
		return a.indexCache.issues, a.indexCache.groups
	}
	clauses, ok := compileIndexJQL(jql)
	if !ok {
		a.indexCache = indexCacheEntry{jql: jql, me: me, catVer: ver, valid: true}
		return nil, nil
	}
	all := a.cat.All()
	var out []jira.Issue
	for i := range all {
		it := all[i]
		if !matchCompiled(it, clauses, me) {
			continue
		}
		out = append(out, jira.Issue{
			Key: it.Key, Summary: it.Summary, Status: it.Status, StatusCategory: it.Category,
			Type: it.Type, Assignee: it.Assignee, AssigneeName: it.Assignee,
			ProjectKey: it.Project, Updated: it.Updated,
		})
	}
	var groups []issueGroup
	if len(out) > 0 {
		groups = statusGroups(out)
	}
	a.indexCache = indexCacheEntry{
		jql: jql, me: me, catVer: ver, valid: true,
		issues: out, groups: groups,
	}
	return out, groups
}

func indexUnderstands(jql string) bool {
	_, ok := compileIndexJQL(jql)
	return ok
}

func indexMatch(it catalog.Item, jql, me string) bool {
	raw := splitClauses(stripOrder(jql))
	compiled := make([]parsedClause, 0, len(raw))
	for _, clause := range raw {
		if field, op, val, ok := indexClause(clause); ok {
			compiled = append(compiled, parsedClause{
				field:  field,
				op:     op,
				val:    val,
				valLow: strings.ToLower(val),
			})
		}
	}
	return matchCompiled(it, compiled, me)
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
	for i := 0; i < len(jql); i++ {
		if jql[i] == '\\' && q && i+1 < len(jql) {
			i++
			continue
		}
		if jql[i] == '"' {
			q = !q
		}
		if !q && i+8 <= len(jql) && equalFoldASCII(jql[i:i+8], "order by") {
			return jql[:i]
		}
	}
	return jql
}

func splitClauses(s string) []string {
	var parts []string
	start := 0
	quoted := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			quoted = !quoted
		}
		if !quoted && i+5 <= len(s) && equalFoldASCII(s[i:i+5], " and ") {
			parts = append(parts, s[start:i])
			i += 4
			start = i + 1
		}
	}
	if start < len(s) {
		parts = append(parts, s[start:])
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
	name      string
	headerKey string
	category  string
	issues    []jira.Issue
}

// statusGroups gathers issues under their status, in the order a board
// is read: underway, then waiting, then finished.
func statusGroups(issues []jira.Issue) []issueGroup {
	if len(issues) == 0 {
		return nil
	}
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
	seen := make(map[string]int, 6)
	names := make([]string, 0, 6)
	counts := make([]int, 0, 6)
	for i := range issues {
		name := issues[i].Status
		if name == "" {
			name = "No status"
		}
		if idx, ok := seen[name]; ok {
			counts[idx]++
			continue
		}
		seen[name] = len(names)
		names = append(names, name)
		counts = append(counts, 1)
	}
	for i := 1; i < len(names); i++ {
		j := i
		for j > 0 && rank(names[j]) < rank(names[j-1]) {
			names[j], names[j-1] = names[j-1], names[j]
			counts[j], counts[j-1] = counts[j-1], counts[j]
			j--
		}
	}
	groups := make([]issueGroup, len(names))
	for i, name := range names {
		seen[name] = i
		groups[i] = issueGroup{
			name:      name,
			headerKey: "h:" + name,
			issues:    make([]jira.Issue, 0, counts[i]),
		}
	}
	for i := range issues {
		iss := issues[i]
		name := iss.Status
		if name == "" {
			name = "No status"
		}
		g := &groups[seen[name]]
		g.issues = append(g.issues, iss)
		if g.category == "" {
			g.category = iss.StatusCategory
		}
	}
	return groups
}
