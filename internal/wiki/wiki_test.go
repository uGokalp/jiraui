package wiki

import (
	"strings"
	"testing"
)

func TestToMarkdown(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"empty", "", ""},
		{"plain text", "hello world", "hello world"},
		{"crlf paragraphs", "one\r\n\r\ntwo", "one\n\ntwo"},
		{"single newline is hard break", "line one\nline two", "line one\\\nline two"},
		{"wrapped sentence joins", "The export stalls once a ledger passes forty thousand rows and\nthe worker never logs it.", "The export stalls once a ledger passes forty thousand rows and the worker never logs it."},
		{"long line ending a sentence breaks", "The export stalls once a ledger passes forty thousand rows today.\nthe worker never logs it.", "The export stalls once a ledger passes forty thousand rows today.\\\nthe worker never logs it."},
		{"wrapped line before a capital breaks", "The export stalls once a ledger passes forty thousand rows and\nThe worker never logs it.", "The export stalls once a ledger passes forty thousand rows and\\\nThe worker never logs it."},
		{"explicit line break", "a\\\\b", "a\\\nb"},
		{"repeated line breaks collapse", "a\\\\\\\\b", "a\\\nb"},

		{"h1", "h1. Title", "# Title"},
		{"h3 with markup", "h3. The *big* one", "### The **big** one"},
		{"h6", "h6. Small", "###### Small"},
		{"heading needs space", "h1.Title", "h1.Title"},
		{"heading then paragraph", "h2. Head\ntext", "## Head\n\ntext"},

		{"bold", "a *bold* word", "a **bold** word"},
		{"italic", "an _italic_ word", "an *italic* word"},
		{"strike", "a -gone- word", "a ~~gone~~ word"},
		{"underline", "an +under+ word", "an under word"},
		{"superscript", "x ^2^", "x 2"},
		{"subscript", "H ~2~ O", "H 2 O"},
		{"citation", "??Someone??", "*— Someone*"},
		{"nested effects", "*_both_*", "***both***"},
		{"effect with punctuation", "(*bold*), _it_.", "(**bold**), *it*."},
		{"multi word bold", "*very bold text*", "**very bold text**"},
		{"unclosed bold", "a *b c", "a \\*b c"},
		{"space after marker", "a * b * c", "a \\* b \\* c"},
		{"multiplication", "2*3*4", "2\\*3\\*4"},
		{"hyphenated", "a-b-c and file-names", "a-b-c and file-names"},
		{"date", "on 2026-12-07 ok", "on 2026-12-07 ok"},
		{"snake case", "use snake_case_names here", "use snake\\_case\\_names here"},
		{"dunder", "call __init__ now", "call \\_\\_init\\_\\_ now"},
		{"cli flag", "pass --verbose -v", "pass --verbose -v"},
		{"plus plus", "C++ and +1", "C++ and +1"},
		{"double question", "What?? really??", "What?? really??"},
		{"strike around number", "-1- item", "~~1~~ item"},

		{"monospace", "run {{go test}} now", "run `go test` now"},
		{"monospace with backtick", "{{a`b}}", "``a`b``"},
		{"monospace starting with backtick", "{{`x}}", "`` `x ``"},
		{"monospace keeps markup", "{{*not bold*}}", "`*not bold*`"},
		{"monospace with pipe", "{{a|b}}", "`a|b`"},

		{"em dash", "a --- b", "a — b"},
		{"en dash", "a -- b", "a – b"},
		{"dash not standalone", "a--b", "a--b"},
		{"rule", "above\n----\nbelow", "above\n\n---\n\nbelow"},
		{"long rule", "-----", "---"},

		{"bullet list", "* one\n* two", "- one\n- two"},
		{"dash list", "- one\n- two", "- one\n- two"},
		{"numbered list", "# one\n# two", "1. one\n1. two"},
		{"nested bullets", "* a\n** b\n*** c\n* d", "- a\n  - b\n    - c\n- d"},
		{"nested numbered", "# a\n## b\n# c", "1. a\n   1. b\n1. c"},
		{"mixed nesting", "# step\n#* detail\n#* more\n# next", "1. step\n   - detail\n   - more\n1. next"},
		{"bullet under number under bullet", "* a\n*# b\n*#* c", "- a\n  1. b\n     - c"},
		{"list depth jump", "* a\n*** b", "- a\n  - b"},
		{"list starting deep", "** a\n** b", "- a\n- b"},
		{"list continuation", "* a\nmore\n* b", "- a\\\n  more\n- b"},
		{"list after paragraph", "intro\n* a", "intro\n\n- a"},
		{"list item markup", "* *bold* and [x|http://x.io]", "- **bold** and [x](http://x.io)"},
		{"list item starting with hash", "* #1 thing", "- #1 thing"},
		{"bold line is not list", "*bold* start", "**bold** start"},

		{"table with header", "||A||B||\n|1|2|", "| A | B |\n| --- | --- |\n| 1 | 2 |"},
		{"table without header", "|1|2|\n|3|4|", "|  |  |\n| --- | --- |\n| 1 | 2 |\n| 3 | 4 |"},
		{"table with link", "||Name||Link||\n|x|[docs|http://d.io/a]|", "| Name | Link |\n| --- | --- |\n| x | [docs](http://d.io/a) |"},
		{"table monospace pipe", "|{{a|b}}|c|", "|  |  |\n| --- | --- |\n| `a\\|b` | c |"},
		{"table escaped pipe", "|a\\|b|c|", "|  |  |\n| --- | --- |\n| a\\|b | c |"},
		{"table ragged", "||A||B||C||\n|1|", "| A | B | C |\n| --- | --- | --- |\n| 1 |  |  |"},
		{"table row header", "||A||B||\n||x|1|", "| A | B |\n| --- | --- |\n| **x** | 1 |"},
		{"table missing closing pipe", "|a|b\n\ntext", "|  |  |\n| --- | --- |\n| a | b |\n\ntext"},
		{"table then paragraph", "|a|\ntext", "|  |\n| --- |\n| a |\n\ntext"},
		{"table inline markup", "|*b*|_i_|", "|  |  |\n| --- | --- |\n| **b** | *i* |"},
		{"table image thumbnail", "|!s.png|thumbnail!|x|", "|  |  |\n| --- | --- |\n| \\[image: s.png\\] | x |"},
		{"table mention", "|[~bob]|", "|  |\n| --- |\n| @bob |"},

		{"code block", "{code}\nx := *y*\n{code}", "```\nx := *y*\n```"},
		{"code with language", "{code:java}\nint a;\n{code}", "```java\nint a;\n```"},
		{"code with title", "{code:title=Foo.java|borderStyle=solid}\nclass Foo {}\n{code}", "**Foo.java**\n\n```\nclass Foo {}\n```"},
		{"code language param", "{code:language=go|title=x}\nfmt{code}", "**x**\n\n```go\nfmt\n```"},
		{"code with backticks", "{code}\na ``` b ````\n{code}", "`````\na ``` b ````\n`````"},
		{"code verbatim", "{code}\n*stars* _u_ [l|http://x] {{m}} h1. x\n# not list\n{code}", "```\n*stars* _u_ [l|http://x] {{m}} h1. x\n# not list\n```"},
		{"noformat", "{noformat}\n<b>raw</b>\n{noformat}", "```\n<b>raw</b>\n```"},
		{"code inline on one line", "{code}a(){code}", "```\na()\n```"},
		{"unclosed code", "before\n{code}\nx *y*\nz", "before\n\n```\nx *y*\nz\n```"},
		{"code between paragraphs", "a\n{code}\nb\n{code}\nc", "a\n\n```\nb\n```\n\nc"},
		{"empty code", "{code}{code}", "```\n```"},
		{"code language none", "{code:none}\nx\n{code}", "```\nx\n```"},
		{"double brace code is monospace", "{{code}}", "`code`"},

		{"quote macro", "{quote}\nwise words\n{quote}", "> wise words"},
		{"quote multi paragraph", "{quote}\na\n\nb\n{quote}", "> a\n>\n> b"},
		{"quote with code", "{quote}\n{code}\n{quote}\n{code}\n{quote}", "> ```\n> {quote}\n> ```"},
		{"bq", "bq. quoted *text*", "> quoted **text**"},
		{"panel with title", "{panel:title=Heads up|borderStyle=dashed}\nbody\n{panel}", "> **Heads up**\n>\n> body"},
		{"panel without title", "{panel}\nbody\n{panel}", "> body"},
		{"info", "{info}\nFYI\n{info}", "> **Info:**\n>\n> FYI"},
		{"note", "{note}\nCareful\n{note}", "> **Note:**\n>\n> Careful"},
		{"warning with title", "{warning:title=Danger}\nHot\n{warning}", "> **Danger**\n>\n> Hot"},
		{"tip", "{tip}\nTry it\n{tip}", "> **Tip:**\n>\n> Try it"},
		{"nested panel and list", "{panel:title=T}\n* a\n* b\n{panel}", "> **T**\n>\n> - a\n> - b"},
		{"color", "{color:red}alert{color} now", "alert now"},
		{"color hex", "{color:#ff0000}*hot*{color}", "**hot**"},
		{"anchor", "{anchor:top}Top", "Top"},
		{"unknown macro literal", "{status} ok", "{status} ok"},

		{"bare link", "[http://example.com]", "<http://example.com>"},
		{"labeled link", "[Example|http://example.com/a?b=c]", "[Example](http://example.com/a?b=c)"},
		{"link with tooltip", "[Ex|http://e.com|tip]", "[Ex](http://e.com)"},
		{"link label markup", "[*Bold* label|https://x.io]", "[**Bold** label](https://x.io)"},
		{"link with parens", "[w|http://w.org/A_(b)]", "[w](http://w.org/A_%28b%29)"},
		{"mailto labeled", "[mail me|mailto:a@b.com]", "[mail me](mailto:a@b.com)"},
		{"mailto bare", "[mailto:a@b.com]", "[a@b.com](mailto:a@b.com)"},
		{"anchor link", "[#section]", "section"},
		{"anchor link labeled", "[Go|#section]", "Go"},
		{"attachment link", "[^log_file.txt]", "`log_file.txt`"},
		{"attachment labeled", "[the log|^log.txt]", "the log"},
		{"mention", "ping [~jdoe] please", "ping @jdoe please"},
		{"mention account id", "[~accountid:5b10a2844c20165700ede21g]", "@5b10a2844c20165700ede21g"},
		{"mention underscore", "[~john_doe]", "@john\\_doe"},
		{"issue key link", "see [PROJ-123]", "see PROJ-123"},
		{"issue key text", "see PROJ-123 now", "see PROJ-123 now"},
		{"bracket not link", "array[0] and [ ] box", "array\\[0\\] and \\[ \\] box"},
		{"wiki page link", "[Home|SPACE:Home]", "Home"},
		{"unclosed bracket", "a [b", "a \\[b"},

		{"bare url", "see http://example.com/path.", "see http://example.com/path."},
		{"bare url with underscore", "go https://x.io/a_b_c now", "go <https://x.io/a_b_c> now"},
		{"bare url not struck", "http://x.io/-a-/b", "http://x.io/-a-/b"},
		{"bold url", "*http://x.io*", "**http://x.io**"},
		{"url in parens", "(see http://x.io/a)", "(see http://x.io/a)"},

		{"attachment image", "!screenshot.png!", "\\[image: screenshot.png\\]"},
		{"attachment image thumbnail", "!shot.PNG|thumbnail!", "\\[image: shot.PNG\\]"},
		{"attachment image options", "!a b.jpg|width=300,height=200!", "\\[image: a b.jpg\\]"},
		{"remote image", "!http://x.io/i/y.png!", "![y.png](http://x.io/i/y.png)"},
		{"remote image options", "!https://x.io/y.gif|align=right!", "![y.gif](https://x.io/y.gif)"},
		{"exclamations not image", "Wow! That is great!", "Wow! That is great!"},
		{"exclamation no ext", "hey !there! you", "hey !there! you"},

		{"emoticons", "(/) (x) (!) (?) (i) (y) (n) (on) (off) (*) (+) (-) (flag)", "✓ ✗ ⚠ ❓ ℹ 👍 👎 💡 💡 ★ ➕ ➖ 🚩"},
		{"smiley untouched", "nice :) and :(", "nice :) and :("},
		{"function call not emoticon", "f(x) and g(i)", "f(x) and g(i)"},

		{"escaped star", "\\*literal\\*", "\\*literal\\*"},
		{"escaped brace", "\\{code}", "{code}"},
		{"escaped bracket", "\\[not a link]", "\\[not a link\\]"},
		{"trailing backslash", "a\\", "a\\\\"},
		{"html is escaped", "<script>alert(1)</script>", "\\<script>alert(1)\\</script>"},
		{"entity escaped", "AT&amp;T & co", "AT\\&amp;T & co"},
		{"backtick escaped", "use `x`", "use \\`x\\`"},
		{"tilde escaped", "~/path", "\\~/path"},
		{"leading hash not heading", "\\# not heading", "\\# not heading"},
		{"hash word", "#hashtag", "#hashtag"},
		{"leading number", "1. not a list", "1\\. not a list"},
		{"leading number paren", "2) also", "2\\) also"},
		{"year", "2026. was good", "2026\\. was good"},
		{"leading gt", "> not quote", "\\> not quote"},
		{"leading plus", "+ not list", "\\+ not list"},
		{"setext equals", "Title\n===", "Title\\\n\\==="},
		{"leading dash after break", "a\\\\- b", "a\\\n\\- b"},
		{"lone dash", "-", "\\-"},
		{"delimiter-like", "a|b\n--|--", "a|b\\\n\\--|--"},
		{"indented line", "    indented", "indented"},
		{"heading trailing hash", "h1. Issue #", "# Issue \\#"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ToMarkdown(tt.in); got != tt.want {
				t.Errorf("ToMarkdown(%q)\n got: %q\nwant: %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestBugReport(t *testing.T) {
	in := strings.Join([]string{
		"h2. Summary",
		"Saving a *draft* fails for users in the _beta_ group. Reported by [~alice] in [OPS-42].",
		"",
		"h2. Steps to reproduce",
		"# Open {{Settings > Drafts}}",
		"# Click *Save*",
		"## Wait ~5s",
		"#* Observe the spinner (!)",
		"# See the error",
		"",
		"h2. Logs",
		"{code:java}",
		"java.lang.NullPointerException: *draft* was null",
		"    at com.acme.Drafts.save(Drafts.java:42)",
		"{code}",
		"",
		"||Env||Version||Status||",
		"|prod|1.2.3|(x)|",
		"|staging|[1.2.4|https://ci.acme.io/build/124]|(/)|",
		"",
		"{note:title=Workaround}",
		"Use the old_editor flag until 2026-12-07.",
		"{note}",
		"",
		"See !error.png|thumbnail! and http://status.acme.io/.",
	}, "\r\n")
	want := strings.Join([]string{
		"## Summary",
		"",
		"Saving a **draft** fails for users in the *beta* group. Reported by @alice in OPS-42.",
		"",
		"## Steps to reproduce",
		"",
		"1. Open `Settings > Drafts`",
		"1. Click **Save**",
		"   1. Wait \\~5s",
		"   - Observe the spinner ⚠",
		"1. See the error",
		"",
		"## Logs",
		"",
		"```java",
		"java.lang.NullPointerException: *draft* was null",
		"    at com.acme.Drafts.save(Drafts.java:42)",
		"```",
		"",
		"| Env | Version | Status |",
		"| --- | --- | --- |",
		"| prod | 1.2.3 | ✗ |",
		"| staging | [1.2.4](https://ci.acme.io/build/124) | ✓ |",
		"",
		"> **Workaround**",
		">",
		"> Use the old\\_editor flag until 2026-12-07.",
		"",
		"See \\[image: error.png\\] and http://status.acme.io/.",
	}, "\n")
	if got := ToMarkdown(in); got != want {
		t.Errorf("got:\n%s\n\nwant:\n%s", got, want)
	}
}

func TestPlain(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"empty", "", ""},
		{"effects", "*bold* _it_ -gone- +u+ {{mono}}", "bold it gone u mono"},
		{"heading and paragraphs", "h1. Title\n\nBody line\nnext", "Title Body line next"},
		{"links", "[label|http://x.io] [http://y.io] [~bob] [^f.txt] [ABC-1]", "label http://y.io @bob f.txt ABC-1"},
		{"list", "* a\n** b\n# c", "a b c"},
		{"table", "||A||B||\n|1|2|", "A B 1 2"},
		{"code", "{code:go}\nx := 1\n{code}", "x := 1"},
		{"panel", "{note}\nCareful\n{note}", "Note: Careful"},
		{"escapes kept literal", "snake_case 2*3 <b>", "snake_case 2*3 <b>"},
		{"image", "!a.png!", "[image: a.png]"},
		{"color and breaks", "{color:red}a{color}\\\\b", "a b"},
		{"citation", "??Bob??", "— Bob"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Plain(tt.in); got != tt.want {
				t.Errorf("Plain(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestLargeInputIsLinear(t *testing.T) {
	for _, unit := range []string{"[", "*a ", "{{", "!x ", "-a ", "{code:", "{quote}", "(", "http://x ", "_", "|"} {
		in := strings.Repeat(unit, 20000)
		_ = ToMarkdown(in)
		_ = Plain(in)
	}
}

func FuzzToMarkdown(f *testing.F) {
	for _, seed := range []string{
		"h1. x\n* a\n** b\n||a||b||\n|c|[d|http://e]|",
		"{code}x{code}{quote}{panel:title=t}y{panel}{quote}",
		"*a _b -c- d_ e* {{f}} [~g] !h.png! (/) \\\\ --- --",
		"{code", "[", "!", "{{", "\\", "|", "*", "#", "\xff\xfe",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		_ = ToMarkdown(s)
		_ = Plain(s)
	})
}

func TestIssueKeysLinkToKnownProjects(t *testing.T) {
	o := Options{IsProject: func(k string) bool { return k == "PLAT" || k == "BILL" }}
	cases := []struct{ in, want string }{
		{"Blocked by PLAT-131.", "Blocked by [PLAT-131](/issue/PLAT-131)."},
		{"See [PLAT-7] and [the bug|BILL-20]", "See [PLAT-7](/issue/PLAT-7) and [the bug](/issue/BILL-20)"},
		{"UTF-8 and SHA-256 stay text", "UTF-8 and SHA-256 stay text"},
		{"[PLAT-1 notes|https://x.test/a]", "[PLAT-1 notes](https://x.test/a)"},
		{"{{PLAT-9}} is code", "`PLAT-9` is code"},
		{"XPLAT-9 and PLAT-9x stay", "XPLAT-9 and PLAT-9x stay"},
		{"https://jira.test/browse/PLAT-3", "https://jira.test/browse/PLAT-3"},
	}
	for _, tc := range cases {
		if got := ToMarkdownWith(tc.in, o); got != tc.want {
			t.Errorf("ToMarkdownWith(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if got := ToMarkdown("PLAT-131"); got != "PLAT-131" {
		t.Errorf("without options got %q", got)
	}
}
