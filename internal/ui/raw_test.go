package ui

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/msaeedsaeedi/again/internal/domain"
)

// captureStreams runs fn with os.Stdout and os.Stderr redirected and returns
// what each received.
func captureStreams(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	origOut, origErr := os.Stdout, os.Stderr
	t.Cleanup(func() { os.Stdout, os.Stderr = origOut, origErr })

	outR, outW, _ := os.Pipe()
	errR, errW, _ := os.Pipe()
	os.Stdout, os.Stderr = outW, errW

	outDone := make(chan string)
	errDone := make(chan string)
	go func() { b, _ := io.ReadAll(outR); outDone <- string(b) }()
	go func() { b, _ := io.ReadAll(errR); errDone <- string(b) }()

	fn()

	outW.Close()
	errW.Close()
	os.Stdout, os.Stderr = origOut, origErr
	return <-outDone, <-errDone
}

func rawFormatter(level domain.VerbosityLevel) *RawFormatter {
	return NewRawFormatter(&domain.RunConfig{Command: []string{"echo", "hi"}, Times: 1, Verbosity: level})
}

func TestRawStatusNeverWritesToStdout(t *testing.T) {
	stdout, stderr := captureStreams(t, func() {
		f := rawFormatter(domain.VerbosityNormal)
		f.OnStart(1)
		f.OnComplete(domain.RunResult{ID: 1, Success: true, Duration: time.Millisecond})
		f.OnFinish()
	})
	if stdout != "" {
		t.Errorf("stdout = %q, want nothing (status belongs on stderr)", stdout)
	}
	if !strings.Contains(stderr, "[ Run 1 completed") || !strings.Contains(stderr, " ]\n") {
		t.Errorf("stderr = %q, want the run status with its closing bracket", stderr)
	}
}

func TestRawVerbosity(t *testing.T) {
	run := func(level domain.VerbosityLevel) (string, string) {
		return captureStreams(t, func() {
			f := rawFormatter(level)
			f.OnStart(1)
			f.OnComplete(domain.RunResult{ID: 1, Success: true})
			f.OnFinish()
		})
	}

	_, silent := run(domain.VerbositySilent)
	if silent != "" {
		t.Errorf("silent wrote status: %q", silent)
	}

	_, normal := run(domain.VerbosityNormal)
	if strings.Contains(normal, "$ echo hi") {
		t.Errorf("normal printed the command line: %q", normal)
	}
	if !strings.Contains(normal, "[ Summary:") {
		t.Errorf("normal has no summary: %q", normal)
	}

	_, verbose := run(domain.VerbosityVerbose)
	if !strings.Contains(verbose, "[ $ echo hi ]") {
		t.Errorf("verbose did not print the command line: %q", verbose)
	}
}
