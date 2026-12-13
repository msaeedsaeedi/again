package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/msaeedsaeedi/again/internal/app"
	"github.com/msaeedsaeedi/again/internal/domain"
	"github.com/msaeedsaeedi/again/internal/infra"
	"github.com/spf13/cobra"
)

const version = "1.0.1"

// exitStoppedEarly is the exit status when --stop-on-error ends the batch
// after a failed run.
const exitStoppedEarly = 3

type options struct {
	times       int
	format      string
	formatSet   bool // The user passed --format, so the default is not applied.
	verbosity   string
	timeout     time.Duration
	workdir     string
	jobs        int
	stopOnError bool
}

// usageError is an invalid argument or flag. main prints the usage text with
// it. Runtime errors are printed without the usage text.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

func buildRunConfig(command []string, opts *options) *domain.RunConfig {
	return &domain.RunConfig{
		Command:     command,
		Times:       opts.times,
		Verbosity:   domain.VerbosityLevel(opts.verbosity),
		Format:      domain.OutputFormat(opts.format),
		Timeout:     opts.timeout,
		WorkDir:     opts.workdir,
		Jobs:        opts.jobs,
		StopOnError: opts.stopOnError,
	}
}

// exitError asks main to exit with code without printing an error or usage.
type exitError struct {
	code int
	msg  string
}

func (e *exitError) Error() string { return e.msg }

// signalCause is the cancellation cause recorded when a signal stops the batch.
type signalCause struct{ sig os.Signal }

func (c signalCause) Error() string { return "received signal " + c.sig.String() }

// cancelExitCode follows the shell convention of 128 plus the signal number:
// 130 for SIGINT and 143 for SIGTERM. A cancellation without a signal, such as
// quitting the TUI before the batch finishes, exits 130 like Ctrl+C.
func cancelExitCode(ctx context.Context) int {
	var cause signalCause
	if errors.As(context.Cause(ctx), &cause) {
		if sig, ok := cause.sig.(syscall.Signal); ok {
			return 128 + int(sig)
		}
	}
	return 128 + int(syscall.SIGINT)
}

// isTerminal reports whether f is a character device, such as a terminal.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// nested reports whether this again was started by another again, which sets
// infra.NestedEnv for every command it runs.
func nested() bool {
	return os.Getenv(infra.NestedEnvName) == "1"
}

// resolveFormat picks the output format. Without --format, the TUI is used
// when a person is watching the terminal. Nested calls and piped output use
// raw. An explicit tui is refused when it cannot draw.
func resolveFormat(opts *options) (string, error) {
	if !opts.formatSet {
		if nested() || !isTerminal(os.Stdout) {
			return string(domain.FormatRaw), nil
		}
		return string(domain.FormatTUI), nil
	}
	if domain.OutputFormat(opts.format) != domain.FormatTUI {
		return opts.format, nil
	}
	if nested() {
		return "", errors.New("the tui format cannot run inside another again; use -f raw, json or jsonl")
	}
	if !isTerminal(os.Stdout) {
		return "", errors.New("the tui format needs a terminal on stdout; use -f raw, json or jsonl")
	}
	return opts.format, nil
}

func run(args []string, opts *options) error {
	// Cobra has already removed the first "--". Everything left, including
	// any further "--" or flags, is the command, so nested again calls and
	// commands with their own "--" keep their arguments.
	if len(args) == 0 {
		return usageError{errors.New("command cannot be empty")}
	}

	format, err := resolveFormat(opts)
	if err != nil {
		return err
	}
	opts.format = format

	cfg := buildRunConfig(args, opts)
	if err := domain.NewConfigValidator().Validate(cfg); err != nil {
		if errors.Is(err, domain.ErrWorkDir) {
			return err
		}
		return usageError{err}
	}

	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)
	go func() {
		select {
		case sig := <-sigs:
			cancel(signalCause{sig})
		case <-ctx.Done():
		}
	}()

	quiet := cfg.Verbosity == domain.VerbositySilent
	orchestrator := app.NewOrchestrator()
	if err := orchestrator.Execute(ctx, cfg); err != nil {
		if errors.Is(err, context.Canceled) {
			if !quiet {
				fmt.Fprintln(os.Stderr, "\n\nExecution cancelled")
			}
			return &exitError{code: cancelExitCode(ctx), msg: "execution cancelled"}
		}
		if errors.Is(err, app.ErrStoppedEarly) {
			if !quiet {
				fmt.Fprintln(os.Stderr, "Batch stopped after a failed run (--stop-on-error)")
			}
			return &exitError{code: exitStoppedEarly, msg: "stopped early"}
		}
		return err
	}

	return nil
}

func newRootCmd(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "again [flags] -- <command>",
		Short: "Run commands multiple times",
		Long: `again - A powerful CLI tool to execute commands multiple times.

Put the command after "--", so its own flags are not read as again's flags:
  again -n 10 -- git log --oneline -- path`,
		Example: `  again -n 10 -- echo "Hello World"
  again -n 50 -f json -- go test ./...
  again -n 100 -j 4 -s -- ./flaky-test.sh
  again -n 5 --timeout 2s -C ./service -- ./check.sh`,
		SilenceErrors: true,
		SilenceUsage:  true,
		Version:       version,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.formatSet = cmd.Flags().Changed("format")
			return run(args, opts)
		},
	}

	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return usageError{err}
	})

	cmd.Flags().IntVarP(&opts.times, "times", "n", 1, "Number of times to run the command")
	cmd.Flags().StringVarP(&opts.format, "format", "f", "tui", "Output format (tui|json|jsonl|raw); defaults to tui on a terminal, raw otherwise")
	cmd.Flags().StringVarP(&opts.verbosity, "verbosity", "v", "normal", "Verbosity level (silent|normal|verbose)")
	cmd.Flags().IntVarP(&opts.jobs, "jobs", "j", 1, "Number of runs to execute in parallel")
	cmd.Flags().DurationVar(&opts.timeout, "timeout", 0, "Stop a run that takes longer than this (e.g. 500ms, 2s); 0 means no limit")
	cmd.Flags().StringVarP(&opts.workdir, "workdir", "C", "", "Directory to run the command in")
	cmd.Flags().BoolVarP(&opts.stopOnError, "stop-on-error", "s", false, "Stop the batch after the first failed run")

	return cmd
}

func main() {
	opts := &options{}
	rootCmd := newRootCmd(opts)
	if err := rootCmd.Execute(); err != nil {
		var ee *exitError
		if errors.As(err, &ee) {
			os.Exit(ee.code)
		}
		fmt.Fprintln(os.Stderr, "Error:", err)
		var ue usageError
		if errors.As(err, &ue) {
			fmt.Fprintln(os.Stderr)
			rootCmd.Usage()
		}
		os.Exit(1)
	}
}
