package app

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"

	"github.com/msaeedsaeedi/again/internal/domain"
	"github.com/msaeedsaeedi/again/internal/infra"
)

// ErrStoppedEarly is returned when a run fails and --stop-on-error is set, so
// the batch ends before every run has been started.
var ErrStoppedEarly = errors.New("batch stopped early after a failed run")

type ResultHandler interface {
	OnStart(runID int)
	OnComplete(result domain.RunResult)
	OnFinish()
	// GetOutputWriters returns the writers that receive the live output of
	// the given run. Each run gets its own writers, so runs can overlap.
	GetOutputWriters(runID int) (stdout, stderr io.Writer)
}

type Executor interface {
	Execute(ctx context.Context, cfg *domain.RunConfig, handler ResultHandler) error
}

type SequentialExecutor struct {
	runner *infra.CommandRunner
}

func NewSequentialExecutor(runner *infra.CommandRunner) *SequentialExecutor {
	return &SequentialExecutor{
		runner: runner,
	}
}

// Execute runs the command cfg.Times times using cfg.Jobs workers. With one
// job the runs happen in order. With more, runs may overlap and complete out
// of order. Once stop is set (by a failed run and --stop-on-error), no new
// runs start, but runs already in progress finish.
func (e *SequentialExecutor) Execute(ctx context.Context, cfg *domain.RunConfig, handler ResultHandler) error {
	jobs := max(1, cfg.Jobs)

	ids := make(chan int)
	stop := make(chan struct{})
	var stopOnce sync.Once
	var stoppedEarly atomic.Bool

	go func() {
		defer close(ids)
		for i := 1; i <= cfg.Times; i++ {
			select {
			case ids <- i:
			case <-ctx.Done():
				return
			case <-stop:
				return
			}
		}
	}()

	var wg sync.WaitGroup
	for w := 0; w < jobs; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range ids {
				if ctx.Err() != nil {
					return
				}
				handler.OnStart(id)
				stdoutWriter, stderrWriter := handler.GetOutputWriters(id)
				result := e.runner.Run(ctx, cfg, id, stdoutWriter, stderrWriter)
				handler.OnComplete(result)

				if !result.Success && cfg.StopOnError {
					stoppedEarly.Store(true)
					stopOnce.Do(func() { close(stop) })
				}
			}
		}()
	}
	wg.Wait()

	// A cancellation that interrupted the final run is not seen by the workers,
	// so report it here. Read it before OnFinish, which can be slow, so a signal
	// that arrives later does not fail a finished batch.
	err := ctx.Err()
	handler.OnFinish()
	if err == nil && stoppedEarly.Load() {
		return ErrStoppedEarly
	}
	return err
}

func NewExecutor(cfg *domain.RunConfig, runner *infra.CommandRunner) Executor {
	return NewSequentialExecutor(runner)
}
