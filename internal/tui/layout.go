package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

// truncateANSI safely truncates any plain or ANSI-styled string to maxW visible terminal cells,
// preserving reset sequences so Lipgloss cellbuf.Wrap never wraps lines unexpectedly.
func truncateANSI(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= maxW {
		return s
	}
	if maxW <= 1 {
		return ansi.Truncate(s, maxW, "")
	}
	return ansi.Truncate(s, maxW, "…")
}

// truncateANSIOrPlain replaces the legacy helper with true ANSI-aware truncation.
func truncateANSIOrPlain(s string, maxW int) string {
	return truncateANSI(s, maxW)
}

func truncateWidth(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= maxW {
		return s
	}
	if maxW <= 1 {
		return "…"
	}
	return runewidth.Truncate(s, maxW, "…")
}

// renderRowLine renders a single table header or cursor/selected row strictly clamped to innerW
// BEFORE calling style.Width(innerW).Render, preventing Lipgloss cellbuf.Wrap from splitting wide rows.
func renderRowLine(st lipgloss.Style, row string, innerW int) string {
	return st.Width(innerW).Render(truncateANSI(row, innerW))
}

// joinLR places left and right on a single line of exact maxW visible width,
// truncating gracefully when innerW is narrow so it NEVER wraps onto 2 lines.
func joinLR(left, right string, innerW int) string {
	if innerW <= 0 {
		return ""
	}
	lw := ansi.StringWidth(left)
	rw := ansi.StringWidth(right)
	if right == "" || lw+2 > innerW {
		return truncateANSI(left, innerW)
	}
	if lw+1+rw <= innerW {
		return left + strings.Repeat(" ", innerW-lw-rw) + right
	}
	availLeft := innerW - rw - 2
	if availLeft >= 10 {
		lTrunc := truncateANSI(left, availLeft)
		gap := maxInt(1, innerW-ansi.StringWidth(lTrunc)-rw)
		return truncateANSI(lTrunc+strings.Repeat(" ", gap)+right, innerW)
	}
	return truncateANSI(left, innerW)
}

// renderPaneBox enforces strict outerW x outerH geometry on any bordered Lipgloss style:
// every inner line is ANSI-truncated to innerW and the slice is padded/clamped to innerH,
// guaranteeing lipgloss.Height == outerH and lipgloss.Width == outerW with zero border drift.
func renderPaneBox(boxStyle lipgloss.Style, outerW, outerH int, content string) string {
	if outerW < 6 || outerH < 3 {
		return ""
	}
	hFrame := boxStyle.GetHorizontalFrameSize() // border + padding
	vFrame := boxStyle.GetVerticalFrameSize()
	hBorder := boxStyle.GetHorizontalBorderSize()

	innerW := maxInt(1, outerW-hFrame)
	innerH := maxInt(1, outerH-vFrame)

	rawLines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	fixed := make([]string, 0, innerH)
	for i := 0; i < len(rawLines) && len(fixed) < innerH; i++ {
		fixed = append(fixed, truncateANSI(rawLines[i], innerW))
	}
	for len(fixed) < innerH {
		fixed = append(fixed, "")
	}

	return boxStyle.
		Width(maxInt(1, outerW-hBorder)).
		Height(innerH).
		Render(strings.Join(fixed, "\n"))
}

// renderFixedBar renders a 1-line top/tape/footer bar clamped strictly to width and 1 line high.
func renderFixedBar(barStyle lipgloss.Style, outerW int, line string) string {
	if outerW <= 2 {
		return ""
	}
	innerW := maxInt(1, outerW-barStyle.GetHorizontalFrameSize())
	oneLine := strings.ReplaceAll(line, "\n", " ")
	clamped := truncateANSI(oneLine, innerW)
	return barStyle.Width(outerW).Render(clamped)
}

// wrapPlainText word-wraps plain prose paragraphs to maxW columns for news & mail readers.
func wrapPlainText(text string, maxW int) []string {
	if maxW <= 6 {
		return []string{truncateWidth(text, maxW)}
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}
	var lines []string
	cur := words[0]
	for _, w := range words[1:] {
		if runewidth.StringWidth(cur)+1+runewidth.StringWidth(w) <= maxW {
			cur += " " + w
		} else {
			lines = append(lines, truncateWidth(cur, maxW))
			cur = w
		}
	}
	lines = append(lines, truncateWidth(cur, maxW))
	return lines
}

// formatRelTime formats timestamps concisely for Bloomberg wire & desk mail ("now", "4m", "2h", "Dec 11").
func formatRelTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < 45*time.Second:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	default:
		return t.Local().Format("Jan 02")
	}
}

// renderHeatCell formats a numeric value as a colored Bloomberg/Renaissance heatmap cell.
func renderHeatCell(val float64, text string, width int, markBase bool, s Styles) string {
	cell := padLeft(truncateWidth(text, width), width)
	if markBase {
		return s.PillActive.Render(truncateWidth(text, maxInt(2, width-2)))
	}
	switch {
	case val >= 1.2:
		return s.Positive.Bold(true).Render(cell)
	case val > 0.05:
		return s.Positive.Render(cell)
	case val <= -0.8:
		return s.Negative.Bold(true).Render(cell)
	case val < -0.05:
		return s.Negative.Render(cell)
	default:
		return s.Muted.Render(cell)
	}
}
