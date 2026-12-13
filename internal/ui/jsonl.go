package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/msaeedsaeedi/again/internal/domain"
)

// RecordTypeRun is the "type" value of a jsonl line describing a completed run.
const RecordTypeRun = "run"

// RecordTypeSummary is the "type" value of the final jsonl line.
const RecordTypeSummary = "summary"

// RunRecordJSONL is a single jsonl line for a completed run. It carries the
// same fields as the entries of the json formatter's "results" array, plus a
// "type" discriminator.
type RunRecordJSONL struct {
	Type string `json:"type"`
	ResultJSON
}

// SummaryRecordJSONL is the last line of a jsonl stream.
type SummaryRecordJSONL struct {
	Type string `json:"type"`
	SummaryJSON
}

// JSONLFormatter streams one JSON object per line as each run completes.
type JSONLFormatter struct {
	encoder *json.Encoder
	mu      sync.Mutex
	results []domain.RunResult // Trimmed, only for the final summary record.
}

func NewJSONLFormatter(out io.Writer) *JSONLFormatter {
	return &JSONLFormatter{
		encoder: json.NewEncoder(out),
	}
}

func (f *JSONLFormatter) GetOutputWriters(runID int) (stdout, stderr io.Writer) {
	return nil, nil
}

func (f *JSONLFormatter) OnStart(runID int) {
	// JSONL formatter doesn't output progress
}

func (f *JSONLFormatter) OnComplete(result domain.RunResult) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.results = append(f.results, trimResult(result))
	record := RunRecordJSONL{
		Type:       RecordTypeRun,
		ResultJSON: newResultJSON(result),
	}

	// Encode writes compact JSON followed by a newline; newlines and other
	// control characters inside stdout/stderr are escaped, so each record
	// always occupies exactly one line.
	if err := f.encoder.Encode(record); err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding JSONL output: %v\n", err)
		os.Exit(1)
	}
}

// OnFinish writes the summary record. Each run was already written as it
// completed.
func (f *JSONLFormatter) OnFinish() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.results) == 0 {
		return
	}
	record := SummaryRecordJSONL{
		Type:        RecordTypeSummary,
		SummaryJSON: newSummaryJSON(domain.Summarize(f.results)),
	}
	if err := f.encoder.Encode(record); err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding JSONL output: %v\n", err)
		os.Exit(1)
	}
}
