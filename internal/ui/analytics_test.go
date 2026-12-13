package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/msaeedsaeedi/again/internal/domain"
	"github.com/muesli/termenv"
)

func newAnalyticsModel(t *testing.T) *Model {
	t.Helper()
	m := NewModel(&domain.RunConfig{Times: 4, Command: []string{"x"}})
	m.width, m.height = 120, 40
	m.results = []domain.RunResult{
		{ID: 1, Success: true, Duration: 10 * time.Millisecond},
		{ID: 2, Success: false, Duration: 40 * time.Millisecond, ExitCode: 1},
		{ID: 3, Success: false, Duration: 30 * time.Millisecond, ExitCode: -1},
	}
	return m
}

func TestAKeyTogglesAnalyticsAndEscCloses(t *testing.T) {
	m := newAnalyticsModel(t)

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if !m.showAnalytics {
		t.Fatal("a did not open analytics")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if m.showAnalytics {
		t.Fatal("a did not close analytics")
	}

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.showAnalytics {
		t.Fatal("esc did not close analytics")
	}
}

func TestQStillQuitsWithAnalyticsOpen(t *testing.T) {
	m := newAnalyticsModel(t)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil || !m.quit {
		t.Fatal("q did not quit while analytics is open")
	}
}

func TestAnalyticsContent(t *testing.T) {
	m := newAnalyticsModel(t)
	out := m.renderAnalytics(64)
	for _, want := range []string{"Analytics", "3 of 4 finished", "Succeeded", "Failed", "p95", "fastest", "slowest", "#002", "cancelled or timed out", "exit 1", "a or esc to close"} {
		if !strings.Contains(out, want) {
			t.Errorf("analytics popup does not contain %q:\n%s", want, out)
		}
	}
}

func TestAnalyticsBeforeAnyRunFinishes(t *testing.T) {
	m := NewModel(&domain.RunConfig{Times: 2, Command: []string{"x"}})
	if out := m.renderAnalytics(64); !strings.Contains(out, "No run has finished yet") {
		t.Errorf("empty analytics:\n%s", out)
	}
}

func TestOverlayKeepsBaseOnEitherSide(t *testing.T) {
	base := strings.Repeat(strings.Repeat("b", 20)+"\n", 9) + strings.Repeat("b", 20)
	popup := "PPPP\nPPPP"
	got := overlayCenter(base, popup, 20, 10)
	lines := strings.Split(got, "\n")

	// Popup is 4 wide and 2 tall: x=8, y=4.
	if lines[4] != "bbbbbbbbPPPPbbbbbbbb" || lines[5] != "bbbbbbbbPPPPbbbbbbbb" {
		t.Errorf("overlay rows wrong:\n%s", got)
	}
	if lines[0] != strings.Repeat("b", 20) {
		t.Errorf("row above popup changed: %q", lines[0])
	}
}

func TestAnalyticsPopupUsesLightBackground(t *testing.T) {
	// The popup must be drawn with the light background colour, not the
	// terminal default, so it reads as a light panel.
	profile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(profile) })

	m := newAnalyticsModel(t)
	out := m.renderAnalytics(64)
	if !strings.Contains(out, "48;5;255") {
		t.Errorf("popup has no light background escape sequence: %q", out[:min(len(out), 120)])
	}
}
