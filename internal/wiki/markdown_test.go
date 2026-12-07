package wiki

import (
	"strings"
	"testing"
)

func TestFromMarkdown(t *testing.T) {
	cases := []struct{ md, want string }{
		{"## Steps", "h2. Steps"},
		{"**bold** and *it* and _it_", "*bold* and _it_ and _it_"},
		{"run `go test` now", "run {{go test}} now"},
		{"see [the docs](https://x.test/a) or <https://y.test>", "see [the docs|https://x.test/a] or [https://y.test]"},
		{"![chart](https://x.test/c.png)", "!https://x.test/c.png!"},
		{"~~gone~~", "-gone-"},
		{"- one\n  - two\n1. first", "* one\n** two\n# first"},
		{"> quoted\n> more", "{quote}\nquoted\nmore\n{quote}"},
		{"```go\nx := map[string]int{}\n```", "{code:go}\nx := map[string]int{}\n{code}"},
		{"| a | b |\n| --- | --- |\n| 1 | 2 |", "||a||b||\n|1|2|"},
		{"---", "----"},
		{"snake_case_name stays", "snake_case_name stays"},
		{"[WIP] {braces} 5 * 3", `\[WIP] \{braces\} 5 * 3`},
		{`a \*literal\* star`, `a \*literal\* star`},
	}
	for _, c := range cases {
		if got := FromMarkdown(c.md); got != c.want {
			t.Errorf("FromMarkdown(%q)\n got %q\nwant %q", c.md, got, c.want)
		}
	}
}

func TestMarkdownRoundTrip(t *testing.T) {
	md := "## Plan\n\nShip **the export** with `retry=3`.\n\n- check [runbook](https://wiki.test/r)\n- ask _ops_"
	back := ToMarkdown(FromMarkdown(md))
	for _, want := range []string{"## Plan", "**the export**", "`retry=3`", "[runbook](https://wiki.test/r)", "*ops*"} {
		if !strings.Contains(back, want) {
			t.Errorf("round trip lost %q:\n%s", want, back)
		}
	}
}
