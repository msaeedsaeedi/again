package app

import (
	"context"
	"errors"
	"io"
	"os"
	"runtime"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/msaeedsaeedi/again/internal/domain"
	"github.com/msaeedsaeedi/again/internal/infra"
	"github.com/msaeedsaeedi/again/internal/ui"
)

// doneExecutor closes done once the wrapped executor returns.
type doneExecutor struct {
	Executor
	done chan struct{}
}

func (e doneExecutor) Execute(ctx context.Context, cfg *domain.RunConfig, h ResultHandler) error {
	defer close(e.done)
	return e.Executor.Execute(ctx, cfg, h)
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

func TestExecuteTUIQuit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}

	tests := []struct {
		name          string
		key           string
		afterFinish   bool
		wantCancelled bool
	}{
		{name: "q during the batch", key: "q", wantCancelled: true},
		{name: "ctrl+c during the batch", key: "\x03", wantCancelled: true},
		{name: "q after the last run finished", key: "q", afterFinish: true},
		{name: "ctrl+c after the last run finished", key: "\x03", afterFinish: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Run 1 finishes; with afterFinish every run does, otherwise run 2
			// sleeps so the batch is still going when the key arrives.
			cfg := &domain.RunConfig{Command: []string{"true"}, Times: 2, Format: domain.FormatTUI}
			var started string
			if !tt.afterFinish {
				var command string
				command, started = slowFromRun(t, 2)
				cfg.Command, cfg.Times = []string{command}, 3
			}

			in, keys := io.Pipe()
			defer keys.Close()
			tui := ui.NewTUIFormatter(cfg, tea.WithInput(in), tea.WithOutput(io.Discard))
			done := make(chan struct{})
			executor := doneExecutor{Executor: NewSequentialExecutor(infra.NewCommandRunner()), done: done}

			result := make(chan error, 1)
			go func() { result <- NewOrchestrator().executeTUI(t.Context(), executor, cfg, tui) }()

			if tt.afterFinish {
				select {
				case <-done:
				case <-time.After(5 * time.Second):
					t.Fatal("batch did not finish")
				}
			} else {
				waitForFile(t, started)
			}
			go keys.Write([]byte(tt.key)) // blocks until the program reads it

			select {
			case err := <-result:
				if got := errors.Is(err, context.Canceled); got != tt.wantCancelled {
					t.Errorf("executeTUI returned %v, want cancelled = %v", err, tt.wantCancelled)
				}
				if !tt.wantCancelled && err != nil {
					t.Errorf("executeTUI returned %v, want nil", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("executeTUI did not return after quitting")
			}
		})
	}
}
