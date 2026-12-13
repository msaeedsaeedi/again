package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/msaeedsaeedi/again/internal/domain"
	"github.com/muesli/termenv"
)

func TestAppendLogTimestampMatchesLineStyle(t *testing.T) {
	// lipgloss disables colors when stdout is not a terminal, so force a
	// profile that renders the styles we want to compare.
	profile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(profile) })

	tests := []struct {
		name  string
		isErr bool
		style lipgloss.Style
	}{
		{name: "error line", isErr: true, style: styleFailure},
		{name: "normal line", style: styleDim},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewModel(&domain.RunConfig{Times: 1})
			m.appendLog(streamMsg{text: "line", isErr: tt.isErr, runID: 1})

			if got := len(m.runLogs[1]); got != 1 {
				t.Fatalf("got %d log entries, want 1", got)
			}

			entry := m.runLogs[1][0]
			wantTS := tt.style.Render("[" + entry.timestamp.Format("15:04:05") + "] ")
			if !strings.HasPrefix(entry.text, wantTS) {
				t.Errorf("timestamp style:\ngot:  %q\nwant prefix: %q", entry.text, wantTS)
			}
			if got, want := strings.TrimPrefix(entry.text, wantTS), tt.style.Render("line"); got != want {
				t.Errorf("line style:\ngot:  %q\nwant: %q", got, want)
			}
		})
	}
}

func TestTruncateLineKeepsOneRow(t *testing.T) {
	line := strings.Repeat("x", 200)
	got := truncateLine(line, 40)
	if w := lipgloss.Width(got); w > 40 {
		t.Errorf("truncated width = %d, want at most 40", w)
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("truncated line %q does not end with an ellipsis", got)
	}
}

func TestRenderLogsClampsScrollOffset(t *testing.T) {
	m := NewModel(&domain.RunConfig{Times: 1, Command: []string{"x"}})
	m.autoScroll = false
	m.scrollOffset = 999999 // What "end" leaves behind.
	for i := 0; i < 100; i++ {
		m.appendLog(streamMsg{text: "line", runID: 1})
	}

	var sb strings.Builder
	m.renderLogsSection(&sb, m.runs[0], 100, 40)

	logAreaHeight := max(5, 40-15)
	if want := 100 - logAreaHeight; m.scrollOffset != want {
		t.Errorf("scrollOffset = %d after render, want %d (clamped)", m.scrollOffset, want)
	}
}

func TestPageUpMovesFromEnd(t *testing.T) {
	m := NewModel(&domain.RunConfig{Times: 1, Command: []string{"x"}})
	m.autoScroll = false
	m.scrollOffset = 999999
	for i := 0; i < 100; i++ {
		m.appendLog(streamMsg{text: "line", runID: 1})
	}
	var sb strings.Builder
	m.renderLogsSection(&sb, m.runs[0], 100, 40) // Clamp, as View does.

	before := m.scrollOffset
	m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	if m.scrollOffset != before-10 {
		t.Errorf("after page up scrollOffset = %d, want %d", m.scrollOffset, before-10)
	}
}

func TestSanitizeLogLine(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{name: "plain text unchanged", in: "hello", want: "hello"},
		{name: "carriage return removed", in: "aaaa\rBB", want: "aaaaBB"},
		{name: "clear screen removed", in: "\x1b[2Jclear", want: "clear"},
		{name: "cursor movement removed", in: "\x1b[1;1Hx", want: "x"},
		{name: "window title removed", in: "\x1b]0;title\x07after", want: "after"},
		{name: "SGR colours kept", in: "\x1b[31mred\x1b[0m", want: "\x1b[31mred\x1b[0m"},
		{name: "tab expanded", in: "a\tb", want: "a    b"},
		{name: "bell removed", in: "ding\x07", want: "ding"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sanitizeLogLine(tt.in); got != tt.want {
				t.Errorf("sanitizeLogLine(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
