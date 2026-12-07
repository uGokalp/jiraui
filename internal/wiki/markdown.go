package wiki

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// FromMarkdown converts Markdown into Jira wiki markup, for text written
// by people or agents who know Markdown: headings, emphasis, code, links,
// lists, quotes, tables and rules.
func FromMarkdown(src string) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~"):
			fence := trim[:3]
			lang := strings.TrimSpace(trim[3:])
			open := "{code}"
			if lang != "" {
				open = "{code:" + lang + "}"
			}
			out = append(out, open)
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence); i++ {
				out = append(out, lines[i])
			}
			out = append(out, "{code}")
		case strings.HasPrefix(trim, ">"):
			var quote []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">"); i++ {
				q := strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")
				quote = append(quote, strings.TrimPrefix(q, " "))
			}
			i--
			out = append(out, "{quote}", FromMarkdown(strings.Join(quote, "\n")), "{quote}")
		case strings.HasPrefix(trim, "|"):
			var rows []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				rows = append(rows, strings.TrimSpace(lines[i]))
			}
			i--
			out = append(out, table(rows)...)
		case isMarkdownRule(trim):
			out = append(out, "----")
		default:
			out = append(out, block(line))
		}
	}
	return strings.Join(out, "\n")
}

func isMarkdownRule(s string) bool {
	if len(s) < 3 {
		return false
	}
	c := s[0]
	if c != '-' && c != '*' && c != '_' {
		return false
	}
	return strings.Trim(strings.ReplaceAll(s, " ", ""), string(c)) == ""
}

func block(line string) string {
	trim := strings.TrimLeft(line, " \t")
	indent := 0
	for _, r := range line[:len(line)-len(trim)] {
		if r == '\t' {
			indent += 4
		} else {
			indent++
		}
	}
	if n := headingLevel(trim); n > 0 {
		return "h" + string(rune('0'+n)) + ". " + inline(strings.TrimSpace(trim[n:]))
	}
	depth := 1 + indent/2
	if len(trim) > 2 && strings.ContainsRune("-*+", rune(trim[0])) && trim[1] == ' ' {
		return strings.Repeat("*", depth) + " " + inline(trim[2:])
	}
	if n := orderedPrefix(trim); n > 0 {
		return strings.Repeat("#", depth) + " " + inline(strings.TrimSpace(trim[n:]))
	}
	return inline(line)
}

func headingLevel(s string) int {
	n := 0
	for n < len(s) && n < 7 && s[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || n >= len(s) || s[n] != ' ' {
		return 0
	}
	return n
}

func orderedPrefix(s string) int {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 || i+1 >= len(s) || (s[i] != '.' && s[i] != ')') || s[i+1] != ' ' {
		return 0
	}
	return i + 2
}

func table(rows []string) []string {
	var out []string
	for i, row := range rows {
		cells := strings.Split(strings.Trim(row, "|"), "|")
		if isSeparator(cells) {
			continue
		}
		sep := "|"
		if i == 0 && len(rows) > 1 && isSeparator(strings.Split(strings.Trim(rows[1], "|"), "|")) {
			sep = "||"
		}
		var b strings.Builder
		b.WriteString(sep)
		for _, c := range cells {
			b.WriteString(inline(strings.TrimSpace(c)))
			b.WriteString(sep)
		}
		out = append(out, b.String())
	}
	return out
}

func isSeparator(cells []string) bool {
	for _, c := range cells {
		if strings.Trim(strings.TrimSpace(c), ":-") != "" || !strings.Contains(c, "-") {
			return false
		}
	}
	return len(cells) > 0
}

// inline converts emphasis, code, links and images on one line, and
// escapes the characters wiki markup would read as macros or links.
func inline(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		rest := s[i:]
		switch {
		case rest[0] == '\\' && len(rest) > 1:
			b.WriteString(escapeChar(rest[1]))
			i += 2
		case rest[0] == '`':
			if j := strings.IndexByte(rest[1:], '`'); j >= 0 {
				b.WriteString("{{" + rest[1:1+j] + "}}")
				i += j + 2
				continue
			}
			b.WriteByte('`')
			i++
		case strings.HasPrefix(rest, "**") || strings.HasPrefix(rest, "__"):
			if j := strings.Index(rest[2:], rest[:2]); j > 0 {
				b.WriteString("*" + inline(rest[2:2+j]) + "*")
				i += j + 4
				continue
			}
			b.WriteString(rest[:2])
			i += 2
		case strings.HasPrefix(rest, "~~"):
			if j := strings.Index(rest[2:], "~~"); j > 0 {
				b.WriteString("-" + inline(rest[2:2+j]) + "-")
				i += j + 4
				continue
			}
			b.WriteString("~~")
			i += 2
		case (rest[0] == '*' || rest[0] == '_') && emphasisOpens(s, i):
			if j := closing(rest[1:], rest[0]); j > 0 {
				b.WriteString("_" + inline(rest[1:1+j]) + "_")
				i += j + 2
				continue
			}
			b.WriteString(escapeChar(rest[0]))
			i++
		case strings.HasPrefix(rest, "!["):
			if _, url, n, ok := mdLink(rest[1:]); ok {
				b.WriteString("!" + url + "!")
				i += n + 1
				continue
			}
			b.WriteString("!\\[")
			i += 2
		case rest[0] == '[':
			if text, url, n, ok := mdLink(rest); ok {
				b.WriteString("[" + inline(text) + "|" + url + "]")
				i += n
				continue
			}
			b.WriteString(`\[`)
			i++
		case rest[0] == '<' && (strings.HasPrefix(rest, "<http://") || strings.HasPrefix(rest, "<https://")):
			if j := strings.IndexByte(rest, '>'); j > 0 {
				b.WriteString("[" + rest[1:j] + "]")
				i += j + 1
				continue
			}
			b.WriteByte('<')
			i++
		case rest[0] == '{' || rest[0] == '}':
			b.WriteString(escapeChar(rest[0]))
			i++
		default:
			_, size := utf8.DecodeRuneInString(rest)
			b.WriteString(rest[:size])
			i += size
		}
	}
	return b.String()
}

func escapeChar(c byte) string {
	if strings.IndexByte("{}[]*_-+^~?!|#", c) >= 0 {
		return `\` + string(c)
	}
	return string(c)
}

// emphasisOpens reports whether the * or _ at i can open emphasis: text
// follows it, and an underscore does not sit inside a word (snake_case).
func emphasisOpens(s string, i int) bool {
	if i+1 >= len(s) || s[i+1] == ' ' {
		return false
	}
	if s[i] == '_' && i > 0 {
		r, _ := utf8.DecodeLastRuneInString(s[:i])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func closing(s string, c byte) int {
	for j := 1; j < len(s); j++ {
		if s[j] != c || s[j-1] == ' ' {
			continue
		}
		if c == '_' && j+1 < len(s) {
			r, _ := utf8.DecodeRuneInString(s[j+1:])
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				continue
			}
		}
		return j
	}
	return -1
}

// mdLink reads [text](url) at the start of s.
func mdLink(s string) (text, url string, n int, ok bool) {
	depth := 0
	for j := 0; j < len(s); j++ {
		switch s[j] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				if j+1 >= len(s) || s[j+1] != '(' {
					return "", "", 0, false
				}
				k := strings.IndexByte(s[j+2:], ')')
				if k < 0 {
					return "", "", 0, false
				}
				url = strings.TrimSpace(s[j+2 : j+2+k])
				if sp := strings.IndexByte(url, ' '); sp >= 0 {
					url = url[:sp]
				}
				return s[1:j], url, j + 3 + k, url != ""
			}
		}
	}
	return "", "", 0, false
}
