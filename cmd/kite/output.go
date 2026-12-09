package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"kite/internal/jira"
)

type renderer struct {
	o    options
	base string
	// named are the fields asked for by name. An issue printed alone lists
	// those it leaves out, so a missing key is never a guess.
	named map[string]bool
	// inList leaves that to the list, which says it once.
	inList bool
}

func (r *renderer) url(key string) string {
	if r.base == "" || key == "" {
		return ""
	}
	return r.base + "/browse/" + key
}

type kv struct {
	k string
	v any
}

type object []kv

func (o object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, p := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(p.k)
		b.Write(k)
		b.WriteByte(':')
		v, err := json.Marshal(p.v)
		if err != nil {
			return nil, err
		}
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func isEmpty(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == ""
	case int:
		return t == 0
	case time.Time:
		return t.IsZero()
	case *jira.IssueRef:
		return t == nil
	}
	rv := reflect.ValueOf(v)
	return (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Map) && rv.Len() == 0
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

func jsonValue(v any) any {
	if t, ok := v.(time.Time); ok {
		return t.Local().Format(time.RFC3339)
	}
	return v
}

func ref(r jira.IssueRef) string {
	s := r.Key
	if r.Summary != "" {
		s += " " + r.Summary
	}
	if r.Status != "" {
		s += " (" + r.Status + ")"
	}
	return s
}

// lines turns a value into one line per item, for Markdown and TSV.
func lines(v any) []string {
	var out []string
	switch t := v.(type) {
	case string:
		return []string{t}
	case int:
		return []string{strconv.Itoa(t)}
	case time.Time:
		return []string{stamp(t)}
	case []string:
		return []string{strings.Join(t, ", ")}
	case *jira.IssueRef:
		return []string{ref(*t)}
	case []jira.IssueRef:
		for _, r := range t {
			out = append(out, ref(r))
		}
	case []jira.IssueLink:
		for _, l := range t {
			out = append(out, l.Relation+" "+ref(l.IssueRef))
		}
	case []jira.WebLink:
		for _, l := range t {
			out = append(out, strings.TrimSpace(l.Title+" "+l.URL))
		}
	case []jira.Field:
		for _, f := range t {
			out = append(out, f.Name+": "+f.Value)
		}
	case []comment:
		for _, c := range t {
			out = append(out, c.Author+" ("+c.Created+"): "+c.Body)
		}
	default:
		return []string{fmt.Sprint(v)}
	}
	return out
}

func multiline(v any) bool {
	switch v.(type) {
	case []jira.IssueRef, []jira.IssueLink, []jira.WebLink, []jira.Field:
		return true
	}
	return false
}

func tsvCell(v any) string {
	s := strings.Join(lines(v), "; ")
	return strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\n", `\n`, "\r", "").Replace(s)
}

func mdCell(v any) string {
	s := strings.Join(lines(v), "; ")
	return strings.NewReplacer("|", `\|`, "\n", " ", "\r", "").Replace(s)
}

func (e *env) renderer() *renderer {
	r := &renderer{o: e.o, base: e.baseURL(), named: map[string]bool{}}
	for _, n := range strings.Split(e.o.fields, ",") {
		r.named[strings.TrimPrefix(strings.TrimSpace(n), "+")] = true
	}
	return r
}

// format is --format, or the --out file's extension, or the command's default.
func (e *env) format(def string) string {
	if e.o.format != "" {
		return e.o.format
	}
	if e.o.out != "" {
		switch strings.ToLower(filepath.Ext(e.o.out)) {
		case ".json":
			return "json"
		case ".jsonl", ".ndjson":
			return "ndjson"
		case ".tsv", ".txt":
			return "tsv"
		case ".md", ".markdown":
			return "md"
		}
	}
	return def
}

type summary struct {
	Path    string   `json:"path"`
	Format  string   `json:"format"`
	Bytes   int      `json:"bytes"`
	Count   int      `json:"count"`
	Total   int      `json:"total,omitempty"`
	Preview []string `json:"preview,omitempty"`
}

// finish writes body to stdout, or to --out with a summary on stdout.
func (e *env) finish(body []byte, format string, count, total int, preview []string) error {
	if e.o.out == "" {
		_, err := e.stdout.Write(body)
		return err
	}
	path, err := filepath.Abs(e.o.out)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		return err
	}
	if len(preview) > 5 {
		preview = preview[:5]
	}
	b, _ := json.Marshal(summary{Path: path, Format: format, Bytes: len(body), Count: count, Total: total, Preview: preview})
	_, err = fmt.Fprintf(e.stdout, "%s\n", b)
	return err
}

func issueObject(r *renderer, iss *jira.Issue, fs []field) object {
	o := object{}
	for _, f := range fs {
		v := f.get(r, iss)
		if f.name == "key" || !isEmpty(v) {
			o = append(o, kv{f.name, jsonValue(v)})
		}
	}
	if r.inList {
		return o
	}
	var unset, absent []string
	for _, f := range fs {
		if !r.named[f.name] || f.name == "key" || !isEmpty(f.get(r, iss)) {
			continue
		}
		if slices.Contains(iss.Absent, f.name) {
			absent = append(absent, f.name)
		} else {
			unset = append(unset, f.name)
		}
	}
	if len(unset) > 0 {
		o = append(o, kv{"unset", unset})
	}
	if len(absent) > 0 {
		o = append(o, kv{"notOnSite", absent})
	}
	return o
}

// omissions says, once for a whole list, what a field missing from an
// issue means: unset on it, or a field the site does not have.
func omissions(r *renderer, issues []jira.Issue, fs []field) object {
	var out object
	left := false
	var absent []string
	for _, f := range fs {
		missing, everywhere := 0, len(issues) > 0
		for i := range issues {
			if isEmpty(f.get(r, &issues[i])) {
				missing++
				everywhere = everywhere && slices.Contains(issues[i].Absent, f.name)
			} else {
				everywhere = false
			}
		}
		left = left || missing > 0
		if missing > 0 && everywhere {
			absent = append(absent, f.name)
		}
	}
	if left {
		out = append(out, kv{"note", "a field left out of an issue is unset on it"})
	}
	if len(absent) > 0 {
		out = append(out, kv{"notOnSite", absent})
	}
	return out
}

func previewOf(issues []jira.Issue) []string {
	var out []string
	for i := 0; i < len(issues) && i < 5; i++ {
		out = append(out, issues[i].Key+" "+issues[i].Summary)
	}
	return out
}

// emitList prints a list of issues. meta goes into the JSON envelope.
func (e *env) emitList(issues []jira.Issue, total int, fs []field, meta object) error {
	r := e.renderer()
	format := e.format("tsv")
	var b bytes.Buffer
	switch format {
	case "json":
		r.inList = true
		list := make([]object, len(issues))
		for i := range issues {
			list[i] = issueObject(r, &issues[i], fs)
		}
		env := append(object{{"total", total}, {"count", len(issues)}}, meta...)
		env = append(env, omissions(r, issues, fs)...)
		env = append(env, kv{"issues", list})
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(env); err != nil {
			return err
		}
	case "ndjson":
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		for i := range issues {
			if err := enc.Encode(issueObject(r, &issues[i], fs)); err != nil {
				return err
			}
		}
	case "md":
		for _, m := range meta {
			if s, ok := m.v.(string); ok {
				fmt.Fprintf(&b, "%s: %s\n", m.k, s)
			}
		}
		if len(meta) > 0 {
			b.WriteByte('\n')
		}
		names := make([]string, len(fs))
		for i, f := range fs {
			names[i] = f.name
		}
		fmt.Fprintf(&b, "| %s |\n|%s\n", strings.Join(names, " | "), strings.Repeat(" --- |", len(fs)))
		for i := range issues {
			cells := make([]string, len(fs))
			for j, f := range fs {
				cells[j] = mdCell(f.get(r, &issues[i]))
			}
			fmt.Fprintf(&b, "| %s |\n", strings.Join(cells, " | "))
		}
		fmt.Fprintf(&b, "\n%d of %d issues.\n", len(issues), total)
	default:
		names := make([]string, len(fs))
		for i, f := range fs {
			names[i] = f.name
		}
		b.WriteString(strings.Join(names, "\t") + "\n")
		for i := range issues {
			cells := make([]string, len(fs))
			for j, f := range fs {
				v := f.get(r, &issues[i])
				if !isEmpty(v) {
					cells[j] = tsvCell(v)
				}
			}
			b.WriteString(strings.Join(cells, "\t") + "\n")
		}
	}
	if total > len(issues) && e.o.out == "" && format != "json" && format != "md" {
		e.warn("%d of %d issues; use --limit N, --all, or --out FILE for more", len(issues), total)
	}
	return e.finish(b.Bytes(), format, len(issues), total, previewOf(issues))
}

// emitIssues prints whole issues, Markdown by default.
func (e *env) emitIssues(issues []jira.Issue, fs []field, def string) error {
	r := e.renderer()
	format := e.format(def)
	var b bytes.Buffer
	switch format {
	case "json":
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		var v any
		if len(issues) == 1 {
			v = issueObject(r, &issues[0], fs)
		} else {
			list := make([]object, len(issues))
			for i := range issues {
				list[i] = issueObject(r, &issues[i], fs)
			}
			v = list
		}
		if err := enc.Encode(v); err != nil {
			return err
		}
	case "ndjson":
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		for i := range issues {
			if err := enc.Encode(issueObject(r, &issues[i], fs)); err != nil {
				return err
			}
		}
	case "tsv":
		return e.emitList(issues, len(issues), fs, nil)
	default:
		for i := range issues {
			if i > 0 {
				b.WriteString("\n---\n\n")
			}
			writeMarkdown(&b, r, &issues[i], fs)
		}
	}
	return e.finish(b.Bytes(), format, len(issues), 0, previewOf(issues))
}

var sections = map[string]string{"description": "Description", "environment": "Environment", "comments": "Comments"}

func writeMarkdown(b *bytes.Buffer, r *renderer, iss *jira.Issue, fs []field) {
	title := iss.Key
	for _, f := range fs {
		if f.name == "summary" && iss.Summary != "" {
			title += ": " + iss.Summary
		}
	}
	fmt.Fprintf(b, "# %s\n\n", title)
	var later []field
	for _, f := range fs {
		if f.name == "key" || f.name == "summary" {
			continue
		}
		if _, ok := sections[f.name]; ok {
			later = append(later, f)
			continue
		}
		v := f.get(r, iss)
		if isEmpty(v) {
			continue
		}
		if multiline(v) {
			fmt.Fprintf(b, "%s:\n", f.name)
			for _, l := range lines(v) {
				fmt.Fprintf(b, "- %s\n", l)
			}
			continue
		}
		fmt.Fprintf(b, "%s: %s\n", f.name, strings.Join(lines(v), ""))
	}
	for _, f := range later {
		v := f.get(r, iss)
		if isEmpty(v) {
			continue
		}
		if list, ok := v.([]comment); ok {
			fmt.Fprintf(b, "\n## Comments (%d of %d)\n", len(list), max(iss.CommentTotal, len(iss.Comments)))
			for _, c := range list {
				fmt.Fprintf(b, "\n### %s, %s\n\n%s\n", c.Author, c.Created, c.Body)
			}
			continue
		}
		fmt.Fprintf(b, "\n## %s\n\n%s\n", sections[f.name], v)
	}
}

// table is rows that are not issues: projects, boards, sprints, filters.
type table struct {
	cols []string
	rows [][]any
}

func (e *env) emitTable(t table) error {
	format := e.format("tsv")
	var b bytes.Buffer
	objects := func() []object {
		out := make([]object, len(t.rows))
		for i, row := range t.rows {
			o := object{}
			for j, c := range t.cols {
				if !isEmpty(row[j]) {
					o = append(o, kv{c, jsonValue(row[j])})
				}
			}
			out[i] = o
		}
		return out
	}
	switch format {
	case "json":
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(objects()); err != nil {
			return err
		}
	case "ndjson":
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		for _, o := range objects() {
			if err := enc.Encode(o); err != nil {
				return err
			}
		}
	case "md":
		fmt.Fprintf(&b, "| %s |\n|%s\n", strings.Join(t.cols, " | "), strings.Repeat(" --- |", len(t.cols)))
		for _, row := range t.rows {
			cells := make([]string, len(row))
			for j, v := range row {
				if !isEmpty(v) {
					cells[j] = mdCell(v)
				}
			}
			fmt.Fprintf(&b, "| %s |\n", strings.Join(cells, " | "))
		}
	default:
		b.WriteString(strings.Join(t.cols, "\t") + "\n")
		for _, row := range t.rows {
			cells := make([]string, len(row))
			for j, v := range row {
				if !isEmpty(v) {
					cells[j] = tsvCell(v)
				}
			}
			b.WriteString(strings.Join(cells, "\t") + "\n")
		}
	}
	var preview []string
	for i := 0; i < len(t.rows) && i < 5; i++ {
		preview = append(preview, tsvCell(t.rows[i][0])+" "+tsvCell(t.rows[i][1]))
	}
	return e.finish(b.Bytes(), format, len(t.rows), 0, preview)
}
