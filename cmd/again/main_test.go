//go:build !windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/msaeedsaeedi/again/internal/ui"
)

// runMainEnv makes the test binary run main() instead of the tests, so the
// tests below can exercise the real process: its exit status and its output.
const runMainEnv = "AGAIN_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

func TestCancelExitCode(t *testing.T) {
	tests := []struct {
		name  string
		cause error
		want  int
	}{
		{name: "SIGINT", cause: signalCause{os.Interrupt}, want: 130},
		{name: "SIGTERM", cause: signalCause{syscall.SIGTERM}, want: 143},
		{name: "no signal, such as quitting the TUI", cause: nil, want: 130},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(context.Background())
			cancel(tt.cause)

			if got := cancelExitCode(ctx); got != tt.want {
				t.Errorf("cancelExitCode = %d, want %d", got, tt.want)
			}
		})
	}
}

// slowFromRun returns a shell command that finishes immediately until run
// number n, then signals that it started and sleeps. The returned path exists
// once the slow run is running.
func slowFromRun(t *testing.T, n int) (command, started string) {
	t.Helper()
	dir := t.TempDir()
	counter, started := dir+"/counter", dir+"/started"
	command = fmt.Sprintf(
		`echo x >> '%s'; if [ "$(wc -l < '%s' | tr -d ' ')" -ge %d ]; then touch '%s'; sleep 5; fi`,
		counter, counter, n, started)
	return command, started
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return
		}
	}
	t.Fatalf("%s was not created", path)
}

// runWithSignal runs a batch of times runs where run slowFrom and later sleep,
// delivers sig to this process once run slowFrom is running, and returns what
// run reports.
func runWithSignal(t *testing.T, sig syscall.Signal, times, slowFrom int) error {
	t.Helper()

	command, started := slowFromRun(t, slowFrom)
	done := make(chan error, 1)
	go func() {
		done <- run([]string{command}, &options{times: times, format: "raw", verbosity: "normal"})
	}()

	waitForFile(t, started)
	if err := syscall.Kill(os.Getpid(), sig); err != nil {
		t.Fatalf("kill: %v", err)
	}

	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("run did not return after the signal")
		return nil
	}
}

func TestRunExitsNonZeroWhenInterrupted(t *testing.T) {
	tests := []struct {
		name     string
		sig      syscall.Signal
		times    int
		slowFrom int
		want     int
	}{
		{name: "SIGTERM during the last run", sig: syscall.SIGTERM, times: 1, slowFrom: 1, want: 143},
		{name: "SIGTERM during a middle run", sig: syscall.SIGTERM, times: 3, slowFrom: 2, want: 143},
		{name: "SIGINT during the last run", sig: syscall.SIGINT, times: 2, slowFrom: 2, want: 130},
		{name: "SIGINT during a middle run", sig: syscall.SIGINT, times: 3, slowFrom: 2, want: 130},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := runWithSignal(t, tt.sig, tt.times, tt.slowFrom)

			var ee *exitError
			if !errors.As(err, &ee) {
				t.Fatalf("run returned %v, want an *exitError", err)
			}
			if ee.code != tt.want {
				t.Errorf("exit code = %d, want %d", ee.code, tt.want)
			}
		})
	}
}

func TestRunSucceedsWithoutInterruption(t *testing.T) {
	err := run([]string{"true"}, &options{times: 2, format: "raw", verbosity: "normal"})
	if err != nil {
		t.Fatalf("run returned %v, want nil", err)
	}
}

// interruptProcess runs main() in a child process with args, sends sig once
// run 2 of the batch is running, and returns the exit code, stdout and stderr.
func interruptProcess(t *testing.T, sig syscall.Signal, format string, started string, command string) (code int, stdout, stderr string) {
	t.Helper()

	cmd := exec.Command(os.Args[0], "--times", "3", "--format", format, "--", command)
	cmd.Env = append(os.Environ(), runMainEnv+"=1")
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	exited := false
	defer func() {
		if !exited {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()

	waitForFile(t, started)
	if err := cmd.Process.Signal(sig); err != nil {
		t.Fatalf("signal: %v", err)
	}

	waitErr := make(chan error, 1)
	go func() { waitErr <- cmd.Wait() }()
	select {
	case err := <-waitErr:
		exited = true
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("wait returned %v, want an *exec.ExitError", err)
		}
		return ee.ExitCode(), outBuf.String(), errBuf.String()
	case <-time.After(10 * time.Second):
		t.Fatal("process did not exit after the signal")
		return 0, "", ""
	}
}

func TestProcessExitsNonZeroWhenInterrupted(t *testing.T) {
	tests := []struct {
		name   string
		format string
		sig    syscall.Signal
		want   int
		// checkStdout validates what the interrupted process printed to stdout.
		checkStdout func(t *testing.T, stdout string)
	}{
		{name: "raw SIGINT", format: "raw", sig: syscall.SIGINT, want: 130},
		{name: "raw SIGTERM", format: "raw", sig: syscall.SIGTERM, want: 143},
		{name: "json SIGTERM", format: "json", sig: syscall.SIGTERM, want: 143, checkStdout: checkCancelledJSON},
		{name: "jsonl SIGINT", format: "jsonl", sig: syscall.SIGINT, want: 130, checkStdout: checkCancelledJSONL},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Run 1 finishes, run 2 is running when the signal arrives.
			command, started := slowFromRun(t, 2)
			code, stdout, stderr := interruptProcess(t, tt.sig, tt.format, started, command)

			if code != tt.want {
				t.Errorf("exit code = %d, want %d", code, tt.want)
			}
			// Cancellation is not a usage error: no error line, no help text.
			for _, unwanted := range []string{"Usage:", "Flags:", "Error:"} {
				if strings.Contains(stdout+stderr, unwanted) {
					t.Errorf("output contains %q:\nstdout: %q\nstderr: %q", unwanted, stdout, stderr)
				}
			}
			if tt.checkStdout != nil {
				tt.checkStdout(t, stdout)
			}
		})
	}
}

// checkCancelledJSON expects the collected results: run 1 done, run 2 cancelled.
func checkCancelledJSON(t *testing.T, stdout string) {
	t.Helper()
	var got struct {
		Results []ui.ResultJSON `json:"results"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not valid JSON: %v: %q", err, stdout)
	}
	if len(got.Results) != 2 || !got.Results[0].Success || got.Results[1].Error != "cancelled" {
		t.Errorf("unexpected results: %+v", got.Results)
	}
}

// checkCancelledJSONL expects one valid record per line: run 1 done, run 2 cancelled.
func checkCancelledJSONL(t *testing.T, stdout string) {
	t.Helper()
	var lines []string
	for _, line := range strings.Split(strings.TrimSuffix(stdout, "\n"), "\n") {
		if !strings.Contains(line, `"type":"summary"`) {
			lines = append(lines, line)
		}
	}
	if len(lines) != 2 {
		t.Fatalf("got %d run lines, want 2: %q", len(lines), stdout)
	}
	var recs [2]ui.RunRecordJSONL
	for i, line := range lines {
		if err := json.Unmarshal([]byte(line), &recs[i]); err != nil {
			t.Fatalf("line %d is not valid JSON: %v: %q", i+1, err, line)
		}
	}
	if !recs[0].Success || recs[1].Error != "cancelled" {
		t.Errorf("unexpected records: %+v", recs)
	}
}
