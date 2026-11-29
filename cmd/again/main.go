package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/msaeedsaeedi/again/internal/app"
	"github.com/msaeedsaeedi/again/internal/domain"
	"github.com/spf13/cobra"
)

const version = "0.1.0-beta"

type options struct {
	times     int
	format    string
	verbosity string
}

func parseCommand(args []string) []string {
	for i, arg := range args {
		if arg == "--" {
			return args[i+1:]
		}
	}
	return args
}

func buildRunConfig(command []string, opts *options) *domain.RunConfig {
	cfg := &domain.RunConfig{
		Command:   command,
		Times:     opts.times,
		Verbosity: domain.VerbosityLevel(opts.verbosity),
		Format:    domain.OutputFormat(opts.format),
	}

	return cfg
}

// exitError asks main to exit with code without printing an error or usage.
type exitError struct{ code int }

func (e *exitError) Error() string { return fmt.Sprintf("exit status %d", e.code) }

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

func run(args []string, opts *options) error {
	command := parseCommand(args)
	cfg := buildRunConfig(command, opts)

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

	orchestrator := app.NewOrchestrator()
	if err := orchestrator.Execute(ctx, cfg); err != nil {
		if errors.Is(err, context.Canceled) {
			println("\n\nExecution cancelled")
			return &exitError{code: cancelExitCode(ctx)}
		}
		return err
	}

	return nil
}

func newRootCmd(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:                "again [flags] -- <command>",
		Short:              "Run commands multiple times",
		Long:               "again - A powerful CLI tool to execute commands multiple times",
		SilenceErrors:      true,
		DisableFlagParsing: false,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(args, opts)
		},
		SilenceUsage: true,
	}

	cmd.Flags().IntVarP(&opts.times, "times", "n", 1, "Number of times to run a command")
	cmd.Flags().StringVarP(&opts.format, "format", "f", "tui", "Output format (tui|json|jsonl|raw)")
	cmd.Flags().StringVarP(&opts.verbosity, "verbosity", "v", "normal", "Verbosity level (silent|normal|verbose)")
	cmd.Version = version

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
		fmt.Fprintln(os.Stderr)
		rootCmd.Usage()
		os.Exit(1)
	}
}
