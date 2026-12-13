package ui

import (
	"encoding/base64"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/msaeedsaeedi/again/internal/domain"
)

// joinCommand renders the command for display.
func joinCommand(command []string) string {
	return strings.Join(command, " ")
}

// trimResult keeps only what the summary needs, so long batches do not hold
// every run's output in memory.
func trimResult(r domain.RunResult) domain.RunResult {
	return domain.RunResult{ID: r.ID, Success: r.Success, Duration: r.Duration}
}

// SummaryJSON is the machine-readable form of domain.Summary. Durations are
// fractional milliseconds, like duration_ms on each run.
type SummaryJSON struct {
	Runs      int     `json:"runs"`
	Succeeded int     `json:"succeeded"`
	Failed    int     `json:"failed"`
	MinMs     float64 `json:"min_ms"`
	MaxMs     float64 `json:"max_ms"`
	AvgMs     float64 `json:"avg_ms"`
	P95Ms     float64 `json:"p95_ms"`
}

func newSummaryJSON(s domain.Summary) SummaryJSON {
	return SummaryJSON{
		Runs:      s.Runs,
		Succeeded: s.Succeeded,
		Failed:    s.Failed,
		MinMs:     durationMs(s.Min),
		MaxMs:     durationMs(s.Max),
		AvgMs:     durationMs(s.Avg),
		P95Ms:     durationMs(s.P95),
	}
}

func durationMs(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}

// encodeOutput returns the output as text for JSON. When the bytes are not
// valid UTF-8, the text replaces invalid sequences with U+FFFD and the
// base64 string holds the exact bytes. The base64 is empty for valid UTF-8.
func encodeOutput(b []byte) (text, b64 string) {
	if utf8.Valid(b) {
		return string(b), ""
	}
	return strings.ToValidUTF8(string(b), "�"), base64.StdEncoding.EncodeToString(b)
}
