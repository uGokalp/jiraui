package main

import "github.com/egoist/mygo/ui"

// colors follow a Mac window: gray chrome, a white sheet of content, and
// almost no color until a status needs it.
type colors struct {
	chrome, canvas             ui.Color
	card, cardBorder, shadow   ui.Color
	well                       ui.Color
	text, textMuted, textFaint ui.Color
	hover, pressed             ui.Color
	track, tabActive, tabSep   ui.Color
	panelBorder, panelSel      ui.Color
	glassTint, backdrop        ui.Color
	line                       ui.Color
	accent, epic               ui.Color
	good, warn, bad, neutral   ui.Color
}

var lightColors = colors{
	chrome: ui.Hex("#ececef"), canvas: ui.Hex("#ffffff"),
	card: ui.Hex("#ffffff"), cardBorder: ui.RGBA(0, 0, 0, 0.08),
	shadow: ui.RGBA(0, 0, 0, 0.06),
	well:   ui.Hex("#f5f5f7"),

	text: ui.Hex("#1d1d1f"), textMuted: ui.Hex("#6e6e73"), textFaint: ui.Hex("#8e8e93"),
	hover: ui.RGBA(0, 0, 0, 0.045), pressed: ui.RGBA(0, 0, 0, 0.08),

	track: ui.RGBA(0, 0, 0, 0.06), tabActive: ui.Hex("#ffffff"), tabSep: ui.RGBA(0, 0, 0, 0.12),

	panelBorder: ui.RGBA(255, 255, 255, 0.7),
	panelSel:    ui.RGBA(0, 0, 0, 0.06),
	glassTint:   ui.RGBA(255, 255, 255, 0.42),
	backdrop:    ui.RGBA(0, 0, 0, 0.12),
	line:        ui.RGBA(0, 0, 0, 0.08),
	accent:      ui.Hex("#5e6ad2"), epic: ui.Hex("#8250df"),
	good: ui.Hex("#248a3d"), warn: ui.Hex("#b25000"), bad: ui.Hex("#d70015"), neutral: ui.Hex("#8e8e93"),
}

var darkColors = colors{
	chrome: ui.Hex("#2a2a2c"), canvas: ui.Hex("#1c1c1e"),
	card: ui.Hex("#2c2c2e"), cardBorder: ui.RGBA(255, 255, 255, 0.08),
	shadow: ui.RGBA(0, 0, 0, 0.4),
	well:   ui.Hex("#232325"),

	text: ui.Hex("#f5f5f7"), textMuted: ui.Hex("#aeaeb2"), textFaint: ui.Hex("#8e8e93"),
	hover: ui.RGBA(255, 255, 255, 0.06), pressed: ui.RGBA(255, 255, 255, 0.1),

	track: ui.RGBA(255, 255, 255, 0.08), tabActive: ui.RGBA(255, 255, 255, 0.14), tabSep: ui.RGBA(255, 255, 255, 0.16),

	panelBorder: ui.RGBA(255, 255, 255, 0.14),
	panelSel:    ui.RGBA(255, 255, 255, 0.1),
	glassTint:   ui.RGBA(40, 40, 42, 0.45),
	backdrop:    ui.RGBA(0, 0, 0, 0.35),
	line:        ui.RGBA(255, 255, 255, 0.1),
	accent:      ui.Hex("#828fff"), epic: ui.Hex("#b392f0"),
	good: ui.Hex("#30d158"), warn: ui.Hex("#ff9f0a"), bad: ui.Hex("#ff453a"), neutral: ui.Hex("#8e8e93"),
}

// frameColors is the palette for the frame being built. The accent follows
// the theme, so a selected row, a sidebar item and an in-progress mark
// are the same blue.
var frameColors colors

func colorsOf(c *ui.Context) *colors {
	if c.Theme().Dark {
		frameColors = darkColors
	} else {
		frameColors = lightColors
	}
	if accent := c.Theme().Accent; accent.A != 0 {
		frameColors.accent = accent
	}
	return &frameColors
}

func statusColors(k *colors, category, name string) (fg, bg ui.Color) {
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

func typeColor(k *colors, kind string) ui.Color {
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

func priorityColor(k *colors, p string) ui.Color {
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
