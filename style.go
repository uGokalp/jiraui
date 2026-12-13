package main

import s "github.com/egoist/mygo/style"

// colors follow a Mac window: gray chrome, a white sheet of content, and
// almost no color until a status needs it.
type colors struct {
	chrome, canvas             s.Color
	card, cardBorder, shadow   s.Color
	well                       s.Color
	text, textMuted, textFaint s.Color
	hover, pressed             s.Color
	track, tabActive, tabSep   s.Color
	panelBorder, panelSel      s.Color
	glassTint, backdrop        s.Color
	veil, group, cardHover     s.Color
	line                       s.Color
	accent, epic               s.Color
	good, warn, bad, neutral   s.Color
}

var lightColors = colors{
	chrome: s.Hex("#ececef"), canvas: s.Hex("#ffffff"),
	card: s.Hex("#ffffff"), cardBorder: s.RGBA(0, 0, 0, 0.08),
	shadow: s.RGBA(0, 0, 0, 0.06),
	well:   s.Hex("#f5f5f7"),

	text: s.Hex("#1d1d1f"), textMuted: s.Hex("#6e6e73"), textFaint: s.Hex("#8e8e93"),
	hover: s.RGBA(0, 0, 0, 0.045), pressed: s.RGBA(0, 0, 0, 0.08),

	track: s.RGBA(0, 0, 0, 0.06), tabActive: s.Hex("#ffffff"), tabSep: s.RGBA(0, 0, 0, 0.12),

	panelBorder: s.RGBA(255, 255, 255, 0.7),
	panelSel:    s.RGBA(0, 0, 0, 0.06),
	glassTint:   s.RGBA(255, 255, 255, 0.42),
	veil:        s.RGBA(228, 228, 232, 0.5),
	group:       s.Hex("#f7f7f9"),
	cardHover:   s.Hex("#fafafb"),
	backdrop:    s.RGBA(0, 0, 0, 0.12),
	line:        s.RGBA(0, 0, 0, 0.08),
	accent:      s.Hex("#5e6ad2"), epic: s.Hex("#8250df"),
	good: s.Hex("#248a3d"), warn: s.Hex("#b25000"), bad: s.Hex("#d70015"), neutral: s.Hex("#8e8e93"),
}

var darkColors = colors{
	chrome: s.Hex("#18181a"), canvas: s.Hex("#1c1c1e"),
	card: s.Hex("#2a2a2d"), cardBorder: s.RGBA(255, 255, 255, 0.08),
	shadow: s.RGBA(0, 0, 0, 0.4),
	well:   s.Hex("#141416"),

	text: s.Hex("#f5f5f7"), textMuted: s.Hex("#aeaeb2"), textFaint: s.Hex("#8e8e93"),
	hover: s.RGBA(255, 255, 255, 0.06), pressed: s.RGBA(255, 255, 255, 0.1),

	track: s.RGBA(255, 255, 255, 0.08), tabActive: s.Hex("#2a2a2d"), tabSep: s.RGBA(255, 255, 255, 0.16),

	panelBorder: s.RGBA(255, 255, 255, 0.14),
	panelSel:    s.RGBA(255, 255, 255, 0.1),
	glassTint:   s.RGBA(40, 40, 42, 0.45),
	veil:        s.RGBA(12, 12, 14, 0.62),
	group:       s.Hex("#242427"),
	cardHover:   s.Hex("#313135"),
	backdrop:    s.RGBA(0, 0, 0, 0.35),
	line:        s.RGBA(255, 255, 255, 0.1),
	accent:      s.Hex("#828fff"), epic: s.Hex("#b392f0"),
	good: s.Hex("#30d158"), warn: s.Hex("#ff9f0a"), bad: s.Hex("#ff453a"), neutral: s.Hex("#8e8e93"),
}

// k is the palette. Each color is a light and a dark pair the window
// resolves as it paints, and the accent is the system's.
var k = func() *colors {
	l, d := lightColors, darkColors
	pair := func(a, b s.Color) s.Color { return s.LightDark(a, b) }
	return &colors{
		chrome: pair(l.chrome, d.chrome), canvas: pair(l.canvas, d.canvas),
		card: pair(l.card, d.card), cardBorder: pair(l.cardBorder, d.cardBorder), shadow: pair(l.shadow, d.shadow),
		well: pair(l.well, d.well),
		text: pair(l.text, d.text), textMuted: pair(l.textMuted, d.textMuted), textFaint: pair(l.textFaint, d.textFaint),
		hover: pair(l.hover, d.hover), pressed: pair(l.pressed, d.pressed),
		track: pair(l.track, d.track), tabActive: pair(l.tabActive, d.tabActive), tabSep: pair(l.tabSep, d.tabSep),
		panelBorder: pair(l.panelBorder, d.panelBorder), panelSel: pair(l.panelSel, d.panelSel),
		glassTint: pair(l.glassTint, d.glassTint), backdrop: pair(l.backdrop, d.backdrop),
		veil: pair(l.veil, d.veil), group: pair(l.group, d.group), cardHover: pair(l.cardHover, d.cardHover),
		line:   pair(l.line, d.line),
		accent: s.Palette.Accent, epic: pair(l.epic, d.epic),
		good: pair(l.good, d.good), warn: pair(l.warn, d.warn), bad: pair(l.bad, d.bad), neutral: pair(l.neutral, d.neutral),
	}
}()

func statusColors(category, name string) (fg, bg s.Color) {
	switch category {
	case "done":
		return k.good, k.good.Alpha(0.14)
	case "indeterminate":
		if stringsContains(name, "review") {
			return k.warn, k.warn.Alpha(0.16)
		}
		return k.accent, k.accent.Alpha(0.14)
	default:
		return k.neutral, k.neutral.Alpha(0.14)
	}
}

func typeColor(kind string) s.Color {
	switch kind {
	case "Bug":
		return k.bad
	case "Story":
		return k.accent
	case "Epic":
		return k.epic
	default:
		return k.good
	}
}

func priorityColor(p string) s.Color {
	switch p {
	case "Highest", "High":
		return k.bad
	case "Medium":
		return k.warn
	default:
		return k.textFaint
	}
}

func stringsContains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || containsFold(s, sub))
}

func containsFold(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if equalFoldASCII(s[i:i+len(sub)], sub) {
			return true
		}
	}
	return false
}

func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if x >= 'A' && x <= 'Z' {
			x += 'a' - 'A'
		}
		if y >= 'A' && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}
