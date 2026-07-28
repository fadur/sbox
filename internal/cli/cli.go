// Package cli defines the sbx command-line interface.
package cli

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/fadur/sbox/internal/install"
	sandboxrun "github.com/fadur/sbox/internal/run"
	"github.com/fadur/sbox/internal/version"
	"github.com/spf13/cobra"
)

// New constructs a new sbx command tree.
func New(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "sbx",
		Short:         "An opinionated sandbox platform distribution for coding agents",
		SilenceErrors: true,
		SilenceUsage:  true,
		Version:       version.Current(),
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetVersionTemplate("{{.Version}}\n")

	root.AddCommand(newDoctorCommand(), newRunCommand(), newUpCommand(), newVersionCommand())
	return root
}

func newRunCommand() *cobra.Command {
	var cfg sandboxrun.Config

	command := &cobra.Command{
		Use:   "run -- COMMAND [ARG...]",
		Short: "Run a command in a leased sandbox",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			exitCode, err := sandboxrun.Execute(
				command.Context(),
				cfg,
				args,
				command.OutOrStdout(),
				command.ErrOrStderr(),
			)
			if err != nil {
				return err
			}
			if exitCode != 0 {
				return commandExitError{code: exitCode}
			}
			return nil
		},
	}

	flags := command.Flags()
	flags.StringVar(&cfg.Context, "context", "", "explicit Kubernetes context (required)")
	flags.StringVar(&cfg.Kubeconfig, "kubeconfig", "", "kubeconfig file; defaults to kubectl resolution")
	flags.DurationVar(&cfg.TTL, "ttl", 30*time.Minute, "absolute sandbox lease")
	_ = command.MarkFlagRequired("context")
	return command
}

func newDoctorCommand() *cobra.Command {
	var contextName string
	var kubeconfig string

	command := &cobra.Command{
		Use:   "doctor",
		Short: "Check whether the Sbox distribution is ready",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			return install.Default().Doctor(
				command.Context(),
				contextName,
				kubeconfig,
				command.OutOrStdout(),
			)
		},
	}

	flags := command.Flags()
	flags.StringVar(&contextName, "context", "", "explicit Kubernetes context (required)")
	flags.StringVar(&kubeconfig, "kubeconfig", "", "kubeconfig file; defaults to kubectl resolution")
	_ = command.MarkFlagRequired("context")
	return command
}

func newUpCommand() *cobra.Command {
	var contextName string
	var kubeconfig string

	command := &cobra.Command{
		Use:   "up",
		Short: "Install the pinned Sbox distribution",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			return install.Default().Up(
				command.Context(),
				contextName,
				kubeconfig,
				command.OutOrStdout(),
				command.ErrOrStderr(),
			)
		},
	}

	flags := command.Flags()
	flags.StringVar(&contextName, "context", "", "explicit Kubernetes context (required)")
	flags.StringVar(&kubeconfig, "kubeconfig", "", "kubeconfig file; defaults to kubectl resolution")
	_ = command.MarkFlagRequired("context")
	return command
}

// Run executes the command-line interface and returns a process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	command := New(stdout, stderr)
	command.SetArgs(args)

	if err := command.Execute(); err != nil {
		fmt.Fprintln(stderr, err)
		var exitErr commandExitError
		if errors.As(err, &exitErr) {
			return exitErr.code
		}
		return 1
	}
	return 0
}

type commandExitError struct {
	code int
}

func (err commandExitError) Error() string {
	return fmt.Sprintf("sandbox command exited with status %d", err.code)
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		Run: func(command *cobra.Command, _ []string) {
			fmt.Fprintln(command.OutOrStdout(), version.Current())
		},
	}
}
