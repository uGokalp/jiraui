// Package wiki converts Jira Server/Data Center wiki markup into Markdown
// (CommonMark with GitHub-flavored tables, strikethrough and autolinks) and
// into plain text for previews.
package wiki

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxDepth = 12

type converter struct {
	plain   bool
	opts    Options
	inLabel int
}

// Options change how ToMarkdownWith writes links.
type Options struct {
	// IsProject reports whether a project key exists on the site. Issue
	// keys of those projects become links to /issue/KEY, while look-alikes
	// such as UTF-8 stay text. Nil links none.
	IsProject func(key string) bool
}

// ToMarkdown converts Jira wiki markup to Markdown.
func ToMarkdown(src string) string { return ToMarkdownWith(src, Options{}) }

// ToMarkdownWith converts Jira wiki markup to Markdown with options.
func ToMarkdownWith(src string, o Options) string {
	c := converter{opts: o}
	return strings.Join(c.blocks(normalize(src), 0), "\n\n")
}

// IssuePath is where a linked issue key points.
func IssuePath(key string) string { return "/issue/" + key }

func (c *converter) linksKey(key string) bool {
	if c.plain || c.inLabel > 0 || c.opts.IsProject == nil {
		return false
	}
	project, _, _ := strings.Cut(key, "-")
	return c.opts.IsProject(project)
}

func (p *scanner) issueKeyAt(i int) int {
	s := p.s
	if s[i] < 'A' || s[i] > 'Z' || p.c.opts.IsProject == nil || p.plain() {
		return 0
	}
	if i > 0 {
		r, _ := utf8.DecodeLastRuneInString(s[:i])
		if isWord(r) || r == '-' || r == '_' || r == '/' || r == '.' {
			return 0
		}
	}
	j := i + 1
	for j < len(s) && (s[j] >= 'A' && s[j] <= 'Z' || isDigit(s[j]) || s[j] == '_') {
		j++
	}
	if j >= len(s) || s[j] != '-' {
		return 0
	}
	k := j + 1
	for k < len(s) && isDigit(s[k]) {
		k++
	}
	if k == j+1 {
		return 0
	}
	if k < len(s) {
		r, _ := utf8.DecodeRuneInString(s[k:])
		if isWord(r) || r == '_' {
			return 0
		}
	}
	if !p.c.linksKey(s[i:k]) {
		return 0
	}
	return k
}

// Plain returns the readable text of Jira wiki markup, without any markup,
// collapsed onto a single line for previews.
func Plain(src string) string {
	c := converter{plain: true}
	return strings.Join(strings.Fields(strings.Join(c.blocks(normalize(src), 0), " ")), " ")
}

func normalize(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

type tag struct {
	start, end   int
	name, params string
}

func isVerbatim(name string) bool { return name == "code" || name == "noformat" }

func isBlockMacro(name string) bool {
	switch name {
	case "code", "noformat", "quote", "panel", "info", "note", "warning", "tip":
		return true
	}
	return false
}

var admonitionLabels = map[string]string{"info": "Info:", "note": "Note:", "warning": "Warning:", "tip": "Tip:"}

func nextTag(s string, from int) (tag, bool) {
	for i := from; i < len(s); i++ {
		j := strings.IndexByte(s[i:], '{')
		if j < 0 {
			break
		}
		i += j
		if i > 0 && (s[i-1] == '{' || s[i-1] == '\\') {
			continue
		}
		t, ok, resume := parseTag(s, i)
		if ok {
			return t, true
		}
		i = max(i, resume-1)
	}
	return tag{}, false
}

func parseTag(s string, i int) (t tag, ok bool, resume int) {
	k := i + 1
	for k < len(s) && isASCIILetter(s[k]) {
		k++
	}
	name := strings.ToLower(s[i+1 : k])
	if !isBlockMacro(name) || k >= len(s) {
		return tag{}, false, i
	}
	switch s[k] {
	case '}':
		return tag{i, k + 1, name, ""}, true, k + 1
	case ':':
		e := strings.IndexAny(s[k:], "}\n")
		if e < 0 {
			return tag{}, false, len(s)
		}
		if s[k+e] != '}' {
			return tag{}, false, k + e
		}
		return tag{i, k + e + 1, name, s[k+1 : k+e]}, true, k + e + 1
	}
	return tag{}, false, i
}

func findCloser(s string, from int, name string) (start, end int) {
	for pos := from; ; {
		t, ok := nextTag(s, pos)
		if !ok {
			return len(s), len(s)
		}
		switch {
		case t.name == name && t.params == "":
			return t.start, t.end
		case !isVerbatim(name) && isVerbatim(t.name):
			_, pos = findCloser(s, t.end, t.name)
		default:
			pos = t.end
		}
	}
}

func (c *converter) blocks(s string, depth int) []string {
	if depth > maxDepth {
		return c.lines(s)
	}
	var out []string
	pos := 0
	for {
		t, ok := nextTag(s, pos)
		if !ok {
			break
		}
		out = append(out, c.lines(s[pos:t.start])...)
		start, end := findCloser(s, t.end, t.name)
		out = append(out, c.macro(t, s[t.end:start], depth)...)
		pos = end
	}
	return append(out, c.lines(s[pos:])...)
}

type macroParams struct{ positional, lang, title string }

func parseParams(raw string) macroParams {
	var p macroParams
	for i, part := range strings.Split(raw, "|") {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			if i == 0 {
				p.positional = strings.TrimSpace(part)
			}
			continue
		}
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "title":
			p.title = strings.TrimSpace(v)
		case "language", "lang":
			p.lang = strings.TrimSpace(v)
		}
	}
	return p
}

func (c *converter) macro(t tag, body string, depth int) []string {
	p := parseParams(t.params)
	if isVerbatim(t.name) {
		lang := ""
		if t.name == "code" {
			lang = cmpOr(p.lang, p.positional)
		}
		return c.codeBlock(trimCodeBody(body), lang, p.title)
	}
	inner := c.blocks(body, depth+1)
	head := cmpOr(p.title, p.positional)
	switch t.name {
	case "quote":
		head = ""
	case "panel":
	default:
		head = cmpOr(head, admonitionLabels[t.name])
	}
	if head != "" {
		inner = append([]string{c.strong(head)}, inner...)
	}
	if c.plain || len(inner) == 0 {
		return inner
	}
	return []string{quote(inner)}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func trimCodeBody(body string) string {
	if i := strings.IndexByte(body, '\n'); i >= 0 && strings.TrimSpace(body[:i]) == "" {
		body = body[i+1:]
	}
	if i := strings.LastIndexByte(body, '\n'); i >= 0 && strings.TrimSpace(body[i+1:]) == "" {
		body = body[:i]
	}
	return body
}

func (c *converter) codeBlock(body, lang, title string) []string {
	if c.plain {
		return []string{title, body}
	}
	var out []string
	if title != "" {
		out = append(out, c.strong(title))
	}
	fence := strings.Repeat("`", max(3, longestRun(body, '`')+1))
	code := fence + sanitizeLang(lang) + "\n"
	if body != "" {
		code += body + "\n"
	}
	return append(out, code+fence)
}

func sanitizeLang(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if lang == "none" {
		return ""
	}
	var b strings.Builder
	for _, r := range lang {
		if r < utf8.RuneSelf && (isASCIILetter(byte(r)) || isDigit(byte(r)) || strings.ContainsRune("+-#._", r)) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func longestRun(s string, ch byte) int {
	best, run := 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] == ch {
			run++
			best = max(best, run)
		} else {
			run = 0
		}
	}
	return best
}

func quote(blocks []string) string {
	lines := strings.Split(strings.Join(blocks, "\n\n"), "\n")
	for i, l := range lines {
		if l == "" {
			lines[i] = ">"
		} else {
			lines[i] = "> " + l
		}
	}
	return strings.Join(lines, "\n")
}

func (c *converter) strong(text string) string {
	t := c.oneLine(text)
	if c.plain || t == "" {
		return t
	}
	return "**" + t + "**"
}

type listItem struct {
	marker string
	lines  []string
}

func (c *converter) lines(s string) []string {
	var out, para, rows []string
	var items []listItem
	add := func(block string) {
		if block != "" {
			out = append(out, block)
		}
	}
	flush := func() {
		if len(para) > 0 {
			add(c.paragraph(para))
			para = nil
		}
		if len(items) > 0 {
			add(c.list(items))
			items = nil
		}
		if len(rows) > 0 {
			add(c.table(rows))
			rows = nil
		}
	}
	for _, raw := range strings.Split(s, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			flush()
			continue
		}
		if isRule(line) {
			flush()
			if !c.plain {
				add("---")
			}
			continue
		}
		if level, text, ok := heading(line); ok {
			flush()
			add(c.heading(level, text))
			continue
		}
		if text, ok := cutKeyword(line, "bq."); ok {
			flush()
			add(c.blockquote(text))
			continue
		}
		if line[0] == '|' {
			if len(rows) == 0 {
				flush()
			}
			rows = append(rows, line)
			continue
		}
		if marker, text, ok := listMarker(line); ok {
			if len(items) == 0 {
				flush()
			}
			items = append(items, listItem{marker, []string{text}})
			continue
		}
		if n := len(rows); n > 0 && !strings.HasSuffix(rows[n-1], "|") {
			rows[n-1] += " " + line
			continue
		}
		if n := len(items); n > 0 {
			items[n-1].lines = append(items[n-1].lines, line)
			continue
		}
		if len(rows) > 0 {
			flush()
		}
		para = append(para, line)
	}
	flush()
	return out
}

func isRule(line string) bool {
	return len(line) >= 4 && strings.Trim(line, "-") == ""
}

func heading(line string) (int, string, bool) {
	if len(line) < 3 || (line[0] != 'h' && line[0] != 'H') || line[1] < '1' || line[1] > '6' || line[2] != '.' {
		return 0, "", false
	}
	if len(line) > 3 && line[3] != ' ' && line[3] != '\t' {
		return 0, "", false
	}
	return int(line[1] - '0'), strings.TrimSpace(line[3:]), true
}

func cutKeyword(line, kw string) (string, bool) {
	if !strings.HasPrefix(line, kw) {
		return "", false
	}
	rest := line[len(kw):]
	if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

func listMarker(line string) (string, string, bool) {
	n := 0
	if line[0] == '-' {
		n = 1
	} else {
		for n < len(line) && (line[n] == '*' || line[n] == '#') {
			n++
		}
	}
	if n == 0 || n >= len(line) || (line[n] != ' ' && line[n] != '\t') {
		return "", "", false
	}
	return line[:n], strings.TrimSpace(line[n:]), true
}

func (c *converter) sublines(lines []string) []string {
	var out []string
	wrapped := false
	for _, line := range lines {
		for i, sub := range strings.Split(c.inline(line, 0), "\n") {
			sub = strings.TrimSpace(sub)
			if sub == "" {
				continue
			}
			if i == 0 && wrapped && len(out) > 0 && continues(sub) {
				out[len(out)-1] += " " + sub
				continue
			}
			if !c.plain {
				sub = escapeLineStart(sub)
			}
			out = append(out, sub)
		}
		wrapped = wrapsAt(line)
	}
	return out
}

// wrapLength is the shortest line taken for one an editor or a mail
// program wrapped, as they do at 72 or 80 characters.
const wrapLength = 60

// wrapsAt reports whether a source line looks wrapped mid-sentence: long,
// and ending without the punctuation that ends a sentence or a clause.
// Jira breaks the line there, and the text reads in ragged short lines.
func wrapsAt(line string) bool {
	line = strings.TrimSpace(line)
	if utf8.RuneCountInString(line) < wrapLength || strings.HasSuffix(line, "\\\\") {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(line)
	return !strings.ContainsRune(".:;!?)]}*_|", r)
}

// continues reports whether a line goes on with the sentence before it:
// it starts with a lowercase letter.
func continues(line string) bool {
	r, _ := utf8.DecodeRuneInString(line)
	return unicode.IsLower(r)
}

func (c *converter) joinBreaks(lines []string, indent string) string {
	if c.plain {
		return strings.Join(lines, " ")
	}
	return strings.Join(lines, "\\\n"+indent)
}

func (c *converter) paragraph(lines []string) string {
	return c.joinBreaks(c.sublines(lines), "")
}

func (c *converter) oneLine(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(c.inline(s, 0), "\n", " "))
}

func (c *converter) heading(level int, text string) string {
	t := c.oneLine(text)
	if c.plain {
		return t
	}
	if strings.HasSuffix(t, "#") {
		t = t[:len(t)-1] + "\\#"
	}
	return strings.TrimSpace(strings.Repeat("#", level) + " " + t)
}

func (c *converter) blockquote(text string) string {
	sub := c.sublines([]string{text})
	if c.plain || len(sub) == 0 {
		return strings.Join(sub, " ")
	}
	return "> " + c.joinBreaks(sub, "> ")
}

func (c *converter) list(items []listItem) string {
	type level struct{ depth, width int }
	var stack []level
	var out []string
	for _, it := range items {
		content := c.sublines(it.lines)
		if c.plain {
			out = append(out, strings.Join(content, " "))
			continue
		}
		d := len(it.marker)
		for len(stack) > 0 && stack[len(stack)-1].depth >= d {
			stack = stack[:len(stack)-1]
		}
		indent := 0
		for _, l := range stack {
			indent += l.width
		}
		bullet := "- "
		if it.marker[d-1] == '#' {
			bullet = "1. "
		}
		stack = append(stack, level{d, len(bullet)})
		pad := strings.Repeat(" ", indent)
		item := strings.TrimRight(pad+bullet+c.joinBreaks(content, pad+strings.Repeat(" ", len(bullet))), " ")
		out = append(out, item)
	}
	if c.plain {
		return strings.Join(out, " ")
	}
	return strings.Join(out, "\n")
}

type cell struct {
	text   string
	header bool
}

func splitCells(row string) []cell {
	p := newScanner(nil, row, 0)
	var cells []cell
	for i := 0; i < len(row) && row[i] == '|'; {
		header := i+1 < len(row) && row[i+1] == '|'
		start := i + 1
		if header {
			start++
		}
		if start >= len(row) {
			break
		}
		j := start
		for j < len(row) && row[j] != '|' {
			if e := p.atomEnd(j); e > j {
				j = e
			} else {
				j++
			}
		}
		cells = append(cells, cell{row[start:j], header})
		i = j
	}
	return cells
}

func (c *converter) table(rows []string) string {
	var grid [][]string
	hasHeader := false
	width := 0
	for r, row := range rows {
		var rendered []string
		for _, cl := range splitCells(row) {
			t := c.oneLine(cl.text)
			if cl.header {
				if r == 0 {
					hasHeader = true
				} else if t != "" && !c.plain {
					t = "**" + t + "**"
				}
			}
			if !c.plain {
				t = strings.ReplaceAll(t, "|", "\\|")
			}
			rendered = append(rendered, t)
		}
		grid = append(grid, rendered)
		width = max(width, len(rendered))
	}
	if c.plain {
		var all []string
		for _, row := range grid {
			all = append(all, row...)
		}
		return strings.Join(all, " ")
	}
	if width == 0 {
		return ""
	}
	if !hasHeader {
		grid = append([][]string{nil}, grid...)
	}
	var b strings.Builder
	for r, row := range grid {
		if r > 0 {
			b.WriteByte('\n')
		}
		b.WriteByte('|')
		for i := 0; i < width; i++ {
			t := ""
			if i < len(row) {
				t = row[i]
			}
			b.WriteString(" " + t + " |")
		}
		if r == 0 {
			b.WriteString("\n|" + strings.Repeat(" --- |", width))
		}
	}
	return b.String()
}

func escapeLineStart(l string) string {
	switch l[0] {
	case '>':
		return "\\" + l
	case '#':
		n := 0
		for n < len(l) && l[n] == '#' {
			n++
		}
		if n <= 6 && (n == len(l) || l[n] == ' ' || l[n] == '\t') {
			return "\\" + l
		}
	case '-', '+', '*':
		if len(l) == 1 || l[1] == ' ' || l[1] == '\t' {
			return "\\" + l
		}
	}
	if strings.Trim(l, "=") == "" || strings.Trim(l, "-") == "" {
		return "\\" + l
	}
	if strings.Trim(l, "|-: ") == "" && strings.ContainsAny(l, "|-") {
		return "\\" + l
	}
	n := 0
	for n < len(l) && isDigit(l[n]) {
		n++
	}
	if n > 0 && n <= 9 && n < len(l) && (l[n] == '.' || l[n] == ')') && (n+1 == len(l) || l[n+1] == ' ' || l[n+1] == '\t') {
		return l[:n] + "\\" + l[n:]
	}
	return l
}

func (c *converter) inline(s string, depth int) string {
	p := newScanner(c, s, depth)
	p.run()
	return p.b.String()
}

type finder struct {
	sub      string
	from, at int
	valid    bool
}

func (f *finder) next(s string, i int) int {
	if f.valid && i >= f.from && (f.at < 0 || i <= f.at) {
		return f.at
	}
	at := strings.Index(s[i:], f.sub)
	if at >= 0 {
		at += i
	}
	f.from, f.at, f.valid = i, at, true
	return at
}

type effect struct{ marker, open, close, plainOpen string }

var effects = [...]effect{
	{"??", "*— ", "*", "— "},
	{"*", "**", "**", ""},
	{"_", "*", "*", ""},
	{"-", "~~", "~~", ""},
	{"+", "", "", ""},
	{"^", "", "", ""},
	{"~", "", "", ""},
}

var emoticons = [...]struct{ code, sym string }{
	{"(/)", "✓"},
	{"(x)", "✗"},
	{"(!)", "⚠"},
	{"(?)", "❓"},
	{"(i)", "ℹ"},
	{"(y)", "👍"},
	{"(n)", "👎"},
	{"(on)", "💡"},
	{"(off)", "💡"},
	{"(*)", "★"},
	{"(*r)", "★"},
	{"(*g)", "★"},
	{"(*b)", "★"},
	{"(*y)", "★"},
	{"(+)", "➕"},
	{"(-)", "➖"},
	{"(flag)", "🚩"},
	{"(flagoff)", "🏳"},
}

type scanner struct {
	c                     *converter
	s                     string
	b                     strings.Builder
	depth                 int
	bracket, braces, bang finder
	failed                [len(effects)]bool
}

func newScanner(c *converter, s string, depth int) *scanner {
	return &scanner{
		c:       c,
		s:       s,
		depth:   depth,
		bracket: finder{sub: "]"},
		braces:  finder{sub: "}}"},
		bang:    finder{sub: "!"},
	}
}

func (p *scanner) plain() bool { return p.c.plain }

func (p *scanner) run() {
	for i := 0; i < len(p.s); {
		if n := p.step(i); n > i {
			i = n
			continue
		}
		r, size := utf8.DecodeRuneInString(p.s[i:])
		p.literal(r, p.s[i+size:])
		i += size
	}
}

func (p *scanner) step(i int) int {
	s := p.s
	switch s[i] {
	case '\\':
		if i+1 >= len(s) {
			return -1
		}
		if s[i+1] == '\\' {
			if p.plain() {
				p.b.WriteByte(' ')
			} else {
				p.b.WriteByte('\n')
			}
			return i + 2
		}
		r, size := utf8.DecodeRuneInString(s[i+1:])
		p.literal(r, s[i+1+size:])
		return i + 1 + size
	case '{':
		if strings.HasPrefix(s[i:], "{{") {
			if e := p.braces.next(s, i+2); e >= 0 {
				p.code(s[i+2 : e])
				return e + 2
			}
		}
		if e := inlineMacroEnd(s, i); e > 0 {
			return e
		}
	case '[':
		if e := p.bracket.next(s, i+1); e >= 0 {
			if out, ok := p.link(s[i+1 : e]); ok {
				p.b.WriteString(out)
				return e + 1
			}
		}
	case '!':
		if e, inner := p.image(i); e > 0 {
			p.writeImage(inner)
			return e
		}
	case '(':
		if sym, n := emoticon(s, i); n > 0 {
			p.b.WriteString(sym)
			return i + n
		}
	case '-':
		if n := dashLen(s, i); n > 0 {
			if n == 3 {
				p.b.WriteString("—")
			} else {
				p.b.WriteString("–")
			}
			return i + n
		}
	}
	if e := urlEnd(s, i); e > 0 {
		p.writeURL(s[i:e])
		return e
	}
	if e := p.issueKeyAt(i); e > 0 {
		key := s[i:e]
		p.b.WriteString("[" + key + "](" + IssuePath(key) + ")")
		return e
	}
	for k := range effects {
		if strings.HasPrefix(s[i:], effects[k].marker) {
			return p.effect(i, k)
		}
	}
	return -1
}

func (p *scanner) atomEnd(j int) int {
	s := p.s
	switch s[j] {
	case '\\':
		if j+1 < len(s) {
			_, size := utf8.DecodeRuneInString(s[j+1:])
			return j + 1 + size
		}
	case '{':
		if strings.HasPrefix(s[j:], "{{") {
			if e := p.braces.next(s, j+2); e >= 0 {
				return e + 2
			}
		}
	case '[':
		if e := p.bracket.next(s, j+1); e >= 0 {
			return e + 1
		}
	case '!':
		if e, _ := p.image(j); e > 0 {
			return e
		}
	case '(':
		if _, n := emoticon(s, j); n > 0 {
			return j + n
		}
	case '-':
		if n := dashLen(s, j); n > 0 {
			return j + n
		}
	}
	return urlEnd(s, j)
}

func (p *scanner) literal(r rune, rest string) {
	if !p.plain() {
		switch r {
		case '\\', '`', '*', '_', '[', ']', '<', '~':
			p.b.WriteByte('\\')
		case '&':
			if rest != "" && (isASCIILetter(rest[0]) || rest[0] == '#') {
				p.b.WriteByte('\\')
			}
		}
	}
	p.b.WriteRune(r)
}

func escapeText(s string, plain bool) string {
	if plain {
		return s
	}
	p := newScanner(&converter{}, "", 0)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		p.literal(r, s[i:])
	}
	return p.b.String()
}

func (p *scanner) escape(s string) string { return escapeText(s, p.plain()) }

func (p *scanner) sub(s string) string { return p.c.inline(s, p.depth+1) }

func (p *scanner) labelText(s string) string {
	p.c.inLabel++
	defer func() { p.c.inLabel-- }()
	return p.text(s)
}

func (p *scanner) text(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(p.sub(s), "\n", " "))
}

func (p *scanner) code(content string) {
	if p.plain() {
		p.b.WriteString(content)
	} else if content != "" {
		p.b.WriteString(codeSpan(content))
	}
}

func codeSpan(s string) string {
	fence := strings.Repeat("`", longestRun(s, '`')+1)
	pad := ""
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") ||
		(strings.HasPrefix(s, " ") && strings.HasSuffix(s, " ") && strings.TrimSpace(s) != "") {
		pad = " "
	}
	return fence + pad + s + pad + fence
}

func (p *scanner) effect(i, k int) int {
	e := effects[k]
	m := e.marker
	if p.failed[k] || p.depth >= maxDepth || !p.opens(i, m) {
		return -1
	}
	j := p.closer(i, m)
	if j < 0 {
		p.failed[k] = true
		return -1
	}
	inner := p.sub(p.s[i+len(m) : j])
	if inner != "" {
		if p.plain() {
			p.b.WriteString(e.plainOpen + inner)
		} else {
			p.b.WriteString(e.open + inner + e.close)
		}
	}
	return j + len(m)
}

func (p *scanner) opens(i int, m string) bool {
	s := p.s
	if i > 0 {
		prev, _ := utf8.DecodeLastRuneInString(s[:i])
		if isWord(prev) || prev == rune(m[0]) {
			return false
		}
	}
	j := i + len(m)
	if j >= len(s) {
		return false
	}
	next, _ := utf8.DecodeRuneInString(s[j:])
	return !unicode.IsSpace(next) && next != rune(m[0])
}

func (p *scanner) closer(i int, m string) int {
	s := p.s
	start := i + len(m)
	for j := start; j < len(s); {
		if j > start && strings.HasPrefix(s[j:], m) && p.closes(j, m) {
			return j
		}
		if e := p.atomEnd(j); e > j {
			j = e
		} else {
			j++
		}
	}
	return -1
}

func (p *scanner) closes(j int, m string) bool {
	s := p.s
	prev, _ := utf8.DecodeLastRuneInString(s[:j])
	if unicode.IsSpace(prev) {
		return false
	}
	k := j + len(m)
	if k >= len(s) {
		return true
	}
	next, _ := utf8.DecodeRuneInString(s[k:])
	return !isWord(next) && next != rune(m[0])
}

func inlineMacroEnd(s string, i int) int {
	k := i + 1
	for k < len(s) && isASCIILetter(s[k]) {
		k++
	}
	name := strings.ToLower(s[i+1 : k])
	if (name != "color" && name != "anchor") || k >= len(s) {
		return -1
	}
	if s[k] == '}' {
		return k + 1
	}
	if s[k] == ':' {
		if e := strings.IndexByte(s[k:], '}'); e >= 0 {
			return k + e + 1
		}
	}
	return -1
}

func (p *scanner) link(inner string) (string, bool) {
	label, target, hasLabel := strings.Cut(inner, "|")
	if !hasLabel {
		label, target = "", inner
	} else if k := strings.IndexByte(target, '|'); k >= 0 {
		target = target[:k]
	}
	label, target = strings.TrimSpace(label), strings.TrimSpace(target)
	if target == "" {
		return "", false
	}
	switch {
	case target[0] == '~':
		user := strings.TrimPrefix(target[1:], "accountid:")
		if user == "" {
			return "", false
		}
		return "@" + p.escape(user), true
	case target[0] == '^':
		if label != "" {
			return p.text(label), true
		}
		if p.plain() {
			return target[1:], true
		}
		return codeSpan(target[1:]), true
	case target[0] == '#':
		if label != "" {
			return p.text(label), true
		}
		return p.escape(target[1:]), true
	case isURL(target):
		return p.urlLink(label, target), true
	case isIssueKey(target):
		text := p.escape(target)
		if label != "" {
			text = p.labelText(label)
		}
		if p.c.linksKey(target) && !p.plain() {
			return "[" + text + "](" + IssuePath(target) + ")", true
		}
		return text, true
	case hasLabel && label != "":
		return p.text(label), true
	}
	return "", false
}

func (p *scanner) urlLink(label, target string) string {
	text := ""
	if label != "" {
		text = p.labelText(label)
	}
	if text == "" {
		display := target
		if strings.HasPrefix(strings.ToLower(target), "mailto:") {
			display = target[len("mailto:"):]
		} else if !p.plain() && !strings.ContainsAny(target, " <>") {
			return "<" + target + ">"
		}
		text = p.escape(display)
	}
	if p.plain() {
		return text
	}
	return "[" + text + "](" + destination(target) + ")"
}

func destination(url string) string {
	return strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29", "<", "%3C", ">", "%3E", "\\", "%5C").Replace(url)
}

func isURL(s string) bool {
	lower := strings.ToLower(s)
	for _, prefix := range []string{"http://", "https://", "ftp://", "ftps://", "sftp://", "file:", "mailto:", "news:", "irc://", "nntp://"} {
		if strings.HasPrefix(lower, prefix) && len(s) > len(prefix) {
			return true
		}
	}
	return false
}

func isIssueKey(s string) bool {
	k := strings.IndexByte(s, '-')
	if k < 1 || k == len(s)-1 || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	for i := 1; i < k; i++ {
		if c := s[i]; !(c >= 'A' && c <= 'Z') && !isDigit(c) && c != '_' {
			return false
		}
	}
	for i := k + 1; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

var imageExts = map[string]bool{
	"png": true, "jpg": true, "jpeg": true, "gif": true, "bmp": true, "svg": true, "webp": true,
	"tif": true, "tiff": true, "ico": true, "heic": true, "avif": true,
	"mp4": true, "mov": true, "webm": true, "avi": true, "wmv": true,
}

func imageName(inner string) string {
	name, _, _ := strings.Cut(inner, "|")
	return strings.TrimSpace(name)
}

func (p *scanner) image(i int) (int, string) {
	s := p.s
	if i+1 >= len(s) || s[i+1] == ' ' || s[i+1] == '\t' || s[i+1] == '!' {
		return -1, ""
	}
	if i > 0 {
		if prev, _ := utf8.DecodeLastRuneInString(s[:i]); isWord(prev) {
			return -1, ""
		}
	}
	e := p.bang.next(s, i+1)
	if e < 0 {
		return -1, ""
	}
	inner := s[i+1 : e]
	if strings.HasSuffix(inner, " ") {
		return -1, ""
	}
	name := imageName(inner)
	if !isWebURL(name) {
		dot := strings.LastIndexByte(name, '.')
		if dot < 0 || !imageExts[strings.ToLower(name[dot+1:])] {
			return -1, ""
		}
	}
	return e + 1, inner
}

func isWebURL(s string) bool {
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

func (p *scanner) writeImage(inner string) {
	name := imageName(inner)
	base := name
	if k := strings.LastIndexByte(strings.TrimRight(name, "/"), '/'); k >= 0 {
		base = name[k+1:]
	}
	switch {
	case p.plain():
		p.b.WriteString("[image: " + base + "]")
	case isWebURL(name):
		p.b.WriteString("![" + p.escape(base) + "](" + destination(name) + ")")
	default:
		p.b.WriteString("\\[image: " + p.escape(name) + "\\]")
	}
}

func (p *scanner) writeURL(u string) {
	if !p.plain() && strings.ContainsAny(u, "*_~`\\") {
		u = "<" + u + ">"
	}
	p.b.WriteString(u)
}

func emoticon(s string, i int) (string, int) {
	if i > 0 {
		if prev, _ := utf8.DecodeLastRuneInString(s[:i]); isWord(prev) {
			return "", 0
		}
	}
	for _, e := range emoticons {
		if strings.HasPrefix(s[i:], e.code) {
			return e.sym, len(e.code)
		}
	}
	return "", 0
}

func dashLen(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] == '-' {
		n++
	}
	if n != 2 && n != 3 {
		return 0
	}
	if i > 0 && s[i-1] != ' ' && s[i-1] != '\t' {
		return 0
	}
	if i+n < len(s) && s[i+n] != ' ' && s[i+n] != '\t' {
		return 0
	}
	return n
}

func urlEnd(s string, i int) int {
	if c := s[i] | 0x20; c != 'h' && c != 'f' {
		return -1
	}
	n := 0
	for _, prefix := range []string{"http://", "https://", "ftp://"} {
		if len(s)-i >= len(prefix) && strings.EqualFold(s[i:i+len(prefix)], prefix) {
			n = len(prefix)
			break
		}
	}
	if n == 0 {
		return -1
	}
	if i > 0 {
		if prev, _ := utf8.DecodeLastRuneInString(s[:i]); isWord(prev) {
			return -1
		}
	}
	j := i + n
	open, closed := 0, 0
	for j < len(s) && s[j] > ' ' && !strings.ContainsRune("<>\"|[]{}", rune(s[j])) {
		switch s[j] {
		case '(':
			open++
		case ')':
			closed++
		}
		j++
	}
	for j > i+n {
		c := s[j-1]
		if strings.IndexByte("?!.,:*_~;'", c) >= 0 {
			j--
			continue
		}
		if c == ')' && closed > open {
			closed--
			j--
			continue
		}
		break
	}
	if j <= i+n {
		return -1
	}
	return j
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func isASCIILetter(c byte) bool { return (c|0x20) >= 'a' && (c|0x20) <= 'z' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
