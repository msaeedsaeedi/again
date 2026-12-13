package ui

import (
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/msaeedsaeedi/again/internal/domain"
)

// RawFormatter streams command output unchanged. Status lines go to stderr,
// so stdout only carries what the commands print.
type RawFormatter struct {
	verbosity domain.VerbosityLevel
	mu        sync.Mutex
	results   []domain.RunResult // Trimmed to Success and Duration for the summary.
	command   string
}

func NewRawFormatter(cfg *domain.RunConfig) *RawFormatter {
	return &RawFormatter{verbosity: cfg.Verbosity, command: joinCommand(cfg.Command)}
}

func (f *RawFormatter) GetOutputWriters(runID int) (stdout, stderr io.Writer) {
	return os.Stdout, os.Stderr
}

func (f *RawFormatter) OnStart(runID int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.verbosity == domain.VerbositySilent {
		return
	}
	fmt.Fprintf(os.Stderr, "[ Run %d ]\n", runID)
	if f.verbosity == domain.VerbosityVerbose {
		fmt.Fprintf(os.Stderr, "[ $ %s ]\n", f.command)
	}
}

func (f *RawFormatter) OnComplete(result domain.RunResult) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.results = append(f.results, trimResult(result))
	if f.verbosity == domain.VerbositySilent {
		return
	}

	fmt.Fprintf(os.Stderr, "[ Run %d completed in %v", result.ID, result.Duration)

	if !result.Success {
		if result.Error != nil {
			fmt.Fprintf(os.Stderr, " - FAILED: exit code %d, error: %v", result.ExitCode, result.Error)
		} else {
			fmt.Fprintf(os.Stderr, " - FAILED: exit code %d", result.ExitCode)
		}
	} else {
		fmt.Fprintf(os.Stderr, " - SUCCESS")
	}
	fmt.Fprintln(os.Stderr, " ]")
}

func (f *RawFormatter) OnFinish() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.verbosity == domain.VerbositySilent || len(f.results) == 0 {
		return
	}
	s := domain.Summarize(f.results)
	fmt.Fprintf(os.Stderr, "[ Summary: %d runs, %d succeeded, %d failed, min %v, avg %v, p95 %v, max %v ]\n",
		s.Runs, s.Succeeded, s.Failed, s.Min, s.Avg, s.P95, s.Max)
}
