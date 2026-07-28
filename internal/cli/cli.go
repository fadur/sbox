// Package cli defines the sbx command-line interface.
package cli

import (
	"fmt"
	"io"

	"github.com/fadur/sbox/internal/install"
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

	root.AddCommand(newDoctorCommand(), newUpCommand(), newVersionCommand())
	return root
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
		return 1
	}
	return 0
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
