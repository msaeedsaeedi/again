//go:build !windows

package main

import (
	"context"
	"errors"
	"os"
	"syscall"
	"testing"
	"time"
)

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

// runWithSignal starts a long batch, delivers sig to this process once the
// batch is running, and returns what run reports.
func runWithSignal(t *testing.T, sig syscall.Signal, times int) error {
	t.Helper()

	done := make(chan error, 1)
	go func() {
		done <- run([]string{"--", "sleep 5"}, &options{times: times, format: "raw", verbosity: "normal"})
	}()

	time.Sleep(300 * time.Millisecond)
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
		name  string
		sig   syscall.Signal
		times int
		want  int
	}{
		{name: "SIGTERM during the last run", sig: syscall.SIGTERM, times: 1, want: 143},
		{name: "SIGTERM during a middle run", sig: syscall.SIGTERM, times: 3, want: 143},
		{name: "SIGINT during the last run", sig: syscall.SIGINT, times: 1, want: 130},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := runWithSignal(t, tt.sig, tt.times)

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
	err := run([]string{"--", "true"}, &options{times: 2, format: "raw", verbosity: "normal"})
	if err != nil {
		t.Fatalf("run returned %v, want nil", err)
	}
}
