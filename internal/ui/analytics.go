package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/msaeedsaeedi/again/internal/domain"
)

// The analytics popup is drawn on a light background, so its colours are dark
// text on light cells rather than the terminal's own.
var (
	popupBg      = lipgloss.Color("255")
	popupText    = lipgloss.Color("236")
	popupMuted   = lipgloss.Color("242")
	popupAccent  = lipgloss.Color("25")
	popupFail    = lipgloss.Color("160")
	popupSuccess = lipgloss.Color("28")

	stylePopupBox    = lipgloss.NewStyle().Background(popupBg).Foreground(popupText).Padding(1, 3).Border(lipgloss.RoundedBorder()).BorderBackground(popupBg).BorderForeground(popupMuted)
	stylePopupTitle  = lipgloss.NewStyle().Background(popupBg).Foreground(popupAccent).Bold(true)
	stylePopupHead   = lipgloss.NewStyle().Background(popupBg).Foreground(popupText).Bold(true)
	stylePopupText   = lipgloss.NewStyle().Background(popupBg).Foreground(popupText)
	stylePopupMuted  = lipgloss.NewStyle().Background(popupBg).Foreground(popupMuted)
	stylePopupFail   = lipgloss.NewStyle().Background(popupBg).Foreground(popupFail)
	stylePopupPassed = lipgloss.NewStyle().Background(popupBg).Foreground(popupSuccess)
)

// renderAnalytics draws the analytics popup at the given outer width. It
// reads the results finished so far, so it stays useful while runs continue.
func (m *Model) renderAnalytics(width int) string {
	inner := max(20, width-8) // Border and padding take 8 columns.
	row := func(label, value string) string {
		return stylePopupMuted.Render(fmt.Sprintf("%-14s", label)) + stylePopupText.Render(value)
	}

	var b strings.Builder
	b.WriteString(stylePopupTitle.Render("Analytics") + "\n\n")

	total := m.cfg.Times
	done := len(m.results)
	b.WriteString(row("Runs", fmt.Sprintf("%d of %d finished", done, total)) + "\n")

	if done == 0 {
		b.WriteString("\n" + stylePopupMuted.Render("No run has finished yet."))
		return stylePopupBox.Width(inner + 6).Render(b.String())
	}

	s := domain.Summarize(m.results)
	failRate := 100 * float64(s.Failed) / float64(s.Runs)
	b.WriteString(row("Succeeded", stylePopupPassed.Render(fmt.Sprintf("%d", s.Succeeded))) + "\n")
	b.WriteString(row("Failed", stylePopupFail.Render(fmt.Sprintf("%d  (%.1f%%)", s.Failed, failRate))) + "\n")

	b.WriteString("\n" + stylePopupHead.Render("Duration") + "\n")
	b.WriteString(row("min", fmtDuration(s.Min)) + "\n")
	b.WriteString(row("avg", fmtDuration(s.Avg)) + "\n")
	b.WriteString(row("max", fmtDuration(s.Max)) + "\n")
	b.WriteString(row("p50", fmtDuration(domain.Percentile(m.results, 50))) + "\n")
	b.WriteString(row("p90", fmtDuration(domain.Percentile(m.results, 90))) + "\n")
	b.WriteString(row("p95", fmtDuration(domain.Percentile(m.results, 95))) + "\n")
	b.WriteString(row("p99", fmtDuration(domain.Percentile(m.results, 99))) + "\n")

	fastest, slowest := extremes(m.results)
	b.WriteString("\n" + stylePopupHead.Render("Runs") + "\n")
	b.WriteString(row("fastest", fmt.Sprintf("#%03d  %s", fastest.ID, fmtDuration(fastest.Duration))) + "\n")
	b.WriteString(row("slowest", fmt.Sprintf("#%03d  %s", slowest.ID, fmtDuration(slowest.Duration))) + "\n")

	if s.Failed > 0 {
		b.WriteString("\n" + stylePopupHead.Render("Failures by exit code") + "\n")
		for _, line := range failureBreakdown(m.results) {
			b.WriteString(stylePopupText.Render("  "+line) + "\n")
		}
	}

	b.WriteString("\n" + stylePopupMuted.Render("a or esc to close"))
	return stylePopupBox.Width(inner + 6).Render(strings.TrimRight(b.String(), "\n"))
}

// extremes returns the fastest and slowest finished runs. results is not empty.
func extremes(results []domain.RunResult) (fastest, slowest domain.RunResult) {
	fastest, slowest = results[0], results[0]
	for _, r := range results[1:] {
		if r.Duration < fastest.Duration {
			fastest = r
		}
		if r.Duration > slowest.Duration {
			slowest = r
		}
	}
	return fastest, slowest
}

// failureBreakdown counts failed runs per exit code. Runs cancelled or timed
// out have exit code -1 and are labelled that way.
func failureBreakdown(results []domain.RunResult) []string {
	counts := map[int]int{}
	for _, r := range results {
		if !r.Success {
			counts[r.ExitCode]++
		}
	}
	codes := make([]int, 0, len(counts))
	for c := range counts {
		codes = append(codes, c)
	}
	sort.Ints(codes)

	lines := make([]string, 0, len(codes))
	for _, c := range codes {
		label := fmt.Sprintf("exit %d", c)
		if c == -1 {
			label = "cancelled or timed out"
		}
		lines = append(lines, fmt.Sprintf("%-22s %d", label, counts[c]))
	}
	return lines
}

// fmtDuration rounds to a readable precision.
func fmtDuration(d time.Duration) string {
	switch {
	case d >= time.Second:
		return d.Round(time.Millisecond).String()
	case d >= time.Millisecond:
		return d.Round(10 * time.Microsecond).String()
	default:
		return d.Round(time.Microsecond).String()
	}
}

// overlayCenter draws popup over base, centred in a width by height area. The
// base shows on either side of the popup, so the screen stays visible.
func overlayCenter(base, popup string, width, height int) string {
	lines := strings.Split(base, "\n")
	popupLines := strings.Split(popup, "\n")
	pw := lipgloss.Width(popup)
	ph := len(popupLines)

	x0 := max(0, (width-pw)/2)
	y0 := max(0, (height-ph)/2)

	for len(lines) < y0+ph {
		lines = append(lines, "")
	}
	for i, pl := range popupLines {
		row := y0 + i
		left := ansi.Truncate(lines[row], x0, "")
		if gap := x0 - lipgloss.Width(left); gap > 0 {
			left += strings.Repeat(" ", gap)
		}
		right := ansi.TruncateLeft(lines[row], x0+pw, "")
		lines[row] = left + pl + right
	}
	return strings.Join(lines, "\n")
}
