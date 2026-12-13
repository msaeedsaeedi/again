package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"sync"

	"github.com/msaeedsaeedi/again/internal/domain"
)

type ResultJSON struct {
	ID           int     `json:"id"`
	ExitCode     int     `json:"exit_code"`
	Success      bool    `json:"success"`
	Duration     float64 `json:"duration_ms"`
	Stdout       string  `json:"stdout,omitempty"`
	StdoutBase64 string  `json:"stdout_base64,omitempty"`
	Stderr       string  `json:"stderr,omitempty"`
	StderrBase64 string  `json:"stderr_base64,omitempty"`
	Error        string  `json:"error,omitempty"`
}

// newResultJSON converts a run result into its JSON representation.
// It is shared by the json and jsonl formatters so both emit the same fields.
func newResultJSON(res domain.RunResult) ResultJSON {
	out := ResultJSON{
		ID:       res.ID,
		ExitCode: res.ExitCode,
		Success:  res.Success,
		Duration: durationMs(res.Duration),
	}
	out.Stdout, out.StdoutBase64 = encodeOutput(res.Stdout)
	out.Stderr, out.StderrBase64 = encodeOutput(res.Stderr)
	if res.Error != nil {
		out.Error = res.Error.Error()
	}
	return out
}

// JSONFormatter collects every run and prints one document at the end.
type JSONFormatter struct {
	config  *domain.RunConfig
	results []domain.RunResult
	mu      sync.Mutex
}

func NewJSONFormatter(cfg *domain.RunConfig) *JSONFormatter {
	return &JSONFormatter{
		config:  cfg,
		results: make([]domain.RunResult, 0),
	}
}

func (f *JSONFormatter) GetOutputWriters(runID int) (stdout, stderr io.Writer) {
	return nil, nil
}

func (f *JSONFormatter) OnStart(runID int) {
	// JSON formatter doesn't output progress
}

func (f *JSONFormatter) OnComplete(result domain.RunResult) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.results = append(f.results, result)
}

// OnFinish writes the document. Parallel runs complete out of order, so the
// results are sorted by id to keep the output stable.
func (f *JSONFormatter) OnFinish() {
	f.mu.Lock()
	defer f.mu.Unlock()

	sort.Slice(f.results, func(i, j int) bool { return f.results[i].ID < f.results[j].ID })
	results := make([]ResultJSON, 0, len(f.results))
	for _, res := range f.results {
		results = append(results, newResultJSON(res))
	}

	doc := struct {
		Results []ResultJSON `json:"results"`
		Summary SummaryJSON  `json:"summary"`
	}{
		Results: results,
		Summary: newSummaryJSON(domain.Summarize(f.results)),
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(doc); err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding JSON output: %v\n", err)
		os.Exit(1)
	}
}
