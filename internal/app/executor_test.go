package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/msaeedsaeedi/again/internal/domain"
	"github.com/msaeedsaeedi/again/internal/infra"
	"github.com/msaeedsaeedi/again/internal/ui"
)

// syncBuffer is a bytes.Buffer safe for concurrent use.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// recordingHandler wraps a handler and snapshots the output written so far
// whenever a run starts.
type recordingHandler struct {
	ResultHandler
	out            *syncBuffer
	outputAtStarts map[int]string
}

func (h *recordingHandler) OnStart(runID int) {
	h.outputAtStarts[runID] = h.out.String()
	h.ResultHandler.OnStart(runID)
}

func TestJSONLStreamsEachRunAsItCompletes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}

	const times = 3
	out := &syncBuffer{}
	handler := &recordingHandler{
		ResultHandler:  ui.NewJSONLFormatter(out),
		out:            out,
		outputAtStarts: map[int]string{},
	}
	cfg := &domain.RunConfig{
		Command: []string{"printf 'hello\\nworld\\n'"},
		Times:   times,
		Format:  domain.FormatJSONL,
	}

	if err := NewSequentialExecutor(infra.NewCommandRunner()).Execute(context.Background(), cfg, handler); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	// The first line must already be written before the last run starts.
	before := handler.outputAtStarts[times]
	if n := strings.Count(before, "\n"); n != times-1 {
		t.Fatalf("before run %d started, got %d lines, want %d: %q", times, n, times-1, before)
	}

	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != times {
		t.Fatalf("got %d lines, want %d: %q", len(lines), times, out.String())
	}
	for i, line := range lines {
		var rec struct {
			Type    string `json:"type"`
			ID      int    `json:"id"`
			Success bool   `json:"success"`
			Stdout  string `json:"stdout"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("line %d is not valid JSON: %v: %q", i+1, err, line)
		}
		if rec.Type != "run" || rec.ID != i+1 || !rec.Success || rec.Stdout != "hello\nworld\n" {
			t.Errorf("line %d: unexpected record %+v", i+1, rec)
		}
	}
}

func TestGetFormatterJSONL(t *testing.T) {
	if _, ok := getFormatter(&domain.RunConfig{Format: domain.FormatJSONL}).(*ui.JSONLFormatter); !ok {
		t.Fatal("getFormatter did not return a JSONLFormatter for jsonl")
	}
}

// countingHandler records how the executor drives a ResultHandler.
type countingHandler struct {
	completed int
	finished  int
}

func (h *countingHandler) OnStart(int)                              {}
func (h *countingHandler) OnComplete(domain.RunResult)              { h.completed++ }
func (h *countingHandler) OnFinish()                                { h.finished++ }
func (h *countingHandler) GetOutputWriters() (io.Writer, io.Writer) { return nil, nil }

func TestExecuteReportsCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}

	tests := []struct {
		name          string
		times         int
		cancelAfter   time.Duration // 0 cancels before Execute starts
		wantCompleted int
	}{
		{name: "before the first run", times: 3, cancelAfter: 0, wantCompleted: 0},
		{name: "during a middle run", times: 3, cancelAfter: 150 * time.Millisecond, wantCompleted: 1},
		{name: "during the last run", times: 1, cancelAfter: 150 * time.Millisecond, wantCompleted: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.cancelAfter == 0 {
				cancel()
			} else {
				time.AfterFunc(tt.cancelAfter, cancel)
			}

			handler := &countingHandler{}
			cfg := &domain.RunConfig{Command: []string{"sleep 5"}, Times: tt.times}

			err := NewSequentialExecutor(infra.NewCommandRunner()).Execute(ctx, cfg, handler)

			if !errors.Is(err, context.Canceled) {
				t.Fatalf("Execute returned %v, want context.Canceled", err)
			}
			if handler.finished != 1 {
				t.Errorf("OnFinish called %d times, want 1", handler.finished)
			}
			if handler.completed != tt.wantCompleted {
				t.Errorf("OnComplete called %d times, want %d", handler.completed, tt.wantCompleted)
			}
		})
	}
}

func TestExecuteReturnsNilWhenNotCancelled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell command")
	}

	handler := &countingHandler{}
	cfg := &domain.RunConfig{Command: []string{"true"}, Times: 2}

	if err := NewSequentialExecutor(infra.NewCommandRunner()).Execute(context.Background(), cfg, handler); err != nil {
		t.Fatalf("Execute returned %v, want nil", err)
	}
	if handler.completed != 2 || handler.finished != 1 {
		t.Errorf("completed=%d finished=%d, want 2 and 1", handler.completed, handler.finished)
	}
}
