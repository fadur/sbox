// Package cli defines the sbx command-line interface.
package cli

import (
	"fmt"
	"io"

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

	root.AddCommand(newVersionCommand())
	return root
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
