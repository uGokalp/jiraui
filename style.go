package main

import "github.com/egoist/mygo/ui"

// colors are Kite's own, in light and dark windows: Jira's navy and blue,
// on the soft cards GoRex and Kero use.
type colors struct {
	bgTop, bgMid, bgBottom, bgTint ui.Color
	card, cardBorder, shadow       ui.Color
	text, textMuted, textFaint     ui.Color
	hover, pressed                 ui.Color
	track, trackBorder, tabActive  ui.Color
	tabSep                         ui.Color
	panel, panelBorder, panelSel   ui.Color
	backdrop                       ui.Color
	line                           ui.Color
	accent                         ui.Color
	good, warn, bad, neutral       ui.Color
}

var lightColors = colors{
	bgTop: ui.Hex("#e7f0ff"), bgMid: ui.Hex("#f4f5f7"), bgBottom: ui.Hex("#eef1f4"),
	bgTint:     ui.RGBA(12, 102, 228, 0.05),
	card:       ui.RGBA(255, 255, 255, 0.94),
	cardBorder: ui.RGBA(9, 30, 66, 0.08),
	shadow:     ui.RGBA(9, 30, 66, 0.08),

	text: ui.Hex("#172b4d"), textMuted: ui.Hex("#44546f"), textFaint: ui.Hex("#626f86"),
	hover: ui.RGBA(9, 30, 66, 0.06), pressed: ui.RGBA(9, 30, 66, 0.1),

	track: ui.RGBA(255, 255, 255, 0.55), trackBorder: ui.RGBA(255, 255, 255, 0.8),
	tabActive: ui.RGBA(255, 255, 255, 0.98), tabSep: ui.RGBA(9, 30, 66, 0.14),

	panel: ui.RGBA(255, 255, 255, 0.98), panelBorder: ui.RGBA(9, 30, 66, 0.1),
	panelSel: ui.RGBA(12, 102, 228, 0.12), backdrop: ui.RGBA(9, 30, 66, 0.18),
	line:   ui.RGBA(9, 30, 66, 0.08),
	accent: ui.Hex("#0c66e4"),
	good:   ui.Hex("#1f845a"), warn: ui.Hex("#b38600"), bad: ui.Hex("#c9372c"), neutral: ui.Hex("#626f86"),
}

var darkColors = colors{
	bgTop: ui.Hex("#1c2b41"), bgMid: ui.Hex("#1d2125"), bgBottom: ui.Hex("#161a1d"),
	bgTint:     ui.RGBA(87, 157, 255, 0.06),
	card:       ui.RGBA(32, 38, 44, 0.94),
	cardBorder: ui.RGBA(255, 255, 255, 0.08),
	shadow:     ui.RGBA(0, 0, 0, 0.35),

	text: ui.Hex("#dee4ea"), textMuted: ui.Hex("#9fadbc"), textFaint: ui.Hex("#738496"),
	hover: ui.RGBA(255, 255, 255, 0.06), pressed: ui.RGBA(255, 255, 255, 0.1),

	track: ui.RGBA(255, 255, 255, 0.06), trackBorder: ui.RGBA(255, 255, 255, 0.08),
	tabActive: ui.RGBA(255, 255, 255, 0.12), tabSep: ui.RGBA(255, 255, 255, 0.14),

	panel: ui.RGBA(34, 39, 43, 0.98), panelBorder: ui.RGBA(255, 255, 255, 0.1),
	panelSel: ui.RGBA(87, 157, 255, 0.18), backdrop: ui.RGBA(0, 0, 0, 0.45),
	line:   ui.RGBA(255, 255, 255, 0.08),
	accent: ui.Hex("#579dff"),
	good:   ui.Hex("#4bce97"), warn: ui.Hex("#f5cd47"), bad: ui.Hex("#f87168"), neutral: ui.Hex("#9fadbc"),
}

func colorsOf(c *ui.Context) *colors {
	if c.Theme().Dark {
		return &darkColors
	}
	return &lightColors
}

func paintBackground(p *ui.Painter, r ui.Rect, k *colors) {
	h1 := r.H * 0.42
	p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: h1 + 1}, ui.LinearGradient{From: k.bgTop, To: k.bgMid, Angle: 180}, 0)
	p.FillGradient(ui.Rect{X: r.X, Y: r.Y + h1, W: r.W, H: r.H - h1}, ui.LinearGradient{From: k.bgMid, To: k.bgBottom, Angle: 180}, 0)
	clear := k.bgTint
	clear.A = 0
	p.FillGradient(r, ui.LinearGradient{From: k.bgTint, To: clear, Angle: 90, Start: 0, End: 0.55}, 0)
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
