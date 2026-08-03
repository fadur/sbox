// Package cli defines the sbx command-line interface.
package cli

import (
	"errors"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/fadur/sbox/internal/install"
	sandboxclient "github.com/fadur/sbox/internal/sandbox"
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

	root.AddCommand(
		newCreateCommand(),
		newDeleteCommand(),
		newDoctorCommand(),
		newDownCommand(),
		newExecCommand(),
		newListCommand(),
		newRunCommand(),
		newUpCommand(),
		newVersionCommand(),
	)
	return root
}

func newRunCommand() *cobra.Command {
	var cfg sandboxclient.Config
	var ttl time.Duration

	command := &cobra.Command{
		Use:   "run -- COMMAND [ARG...]",
		Short: "Run a command in a leased sandbox",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			client, err := sandboxclient.New(command.Context(), cfg)
			if err != nil {
				return err
			}
			claim, result, err := client.Run(command.Context(), ttl, args)
			if claim != nil {
				fmt.Fprintf(command.ErrOrStderr(), "sandbox %s expires %s\n", claim.Name, claim.ExpiresAt.Format(time.RFC3339))
			}
			if err != nil {
				return err
			}
			return writeExecution(command, result)
		},
	}

	addTargetFlags(command, &cfg)
	command.Flags().DurationVar(&ttl, "ttl", 30*time.Minute, "absolute sandbox lease")
	return command
}

func newCreateCommand() *cobra.Command {
	var cfg sandboxclient.Config
	var ttl time.Duration
	command := &cobra.Command{
		Use:   "create",
		Short: "Create a leased sandbox",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			client, err := sandboxclient.New(command.Context(), cfg)
			if err != nil {
				return err
			}
			claim, err := client.Create(command.Context(), ttl)
			if err != nil {
				return err
			}
			fmt.Fprintln(command.OutOrStdout(), claim.Name)
			fmt.Fprintf(command.ErrOrStderr(), "expires %s\n", claim.ExpiresAt.Format(time.RFC3339))
			return nil
		},
	}
	addTargetFlags(command, &cfg)
	command.Flags().DurationVar(&ttl, "ttl", 30*time.Minute, "absolute sandbox lease")
	return command
}

func newListCommand() *cobra.Command {
	var cfg sandboxclient.Config
	command := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List leased sandboxes",
		Args:    cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			client, err := sandboxclient.New(command.Context(), cfg)
			if err != nil {
				return err
			}
			claims, err := client.List(command.Context())
			if err != nil {
				return err
			}
			writer := tabwriter.NewWriter(command.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(writer, "NAME\tREADY\tEXPIRES")
			for _, claim := range claims {
				expires := "-"
				if !claim.ExpiresAt.IsZero() {
					expires = claim.ExpiresAt.UTC().Format(time.RFC3339)
				}
				fmt.Fprintf(writer, "%s\t%t\t%s\n", claim.Name, claim.Ready, expires)
			}
			return writer.Flush()
		},
	}
	addTargetFlags(command, &cfg)
	return command
}

func newExecCommand() *cobra.Command {
	var cfg sandboxclient.Config
	command := &cobra.Command{
		Use:   "exec CLAIM -- COMMAND [ARG...]",
		Short: "Execute a command in an existing sandbox",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(command *cobra.Command, args []string) error {
			client, err := sandboxclient.New(command.Context(), cfg)
			if err != nil {
				return err
			}
			result, err := client.Exec(command.Context(), args[0], args[1:])
			if err != nil {
				return err
			}
			return writeExecution(command, result)
		},
	}
	addTargetFlags(command, &cfg)
	return command
}

func newDeleteCommand() *cobra.Command {
	var cfg sandboxclient.Config
	command := &cobra.Command{
		Use:     "delete CLAIM",
		Aliases: []string{"rm"},
		Short:   "Delete a leased sandbox",
		Args:    cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			client, err := sandboxclient.New(command.Context(), cfg)
			if err != nil {
				return err
			}
			if err := client.Delete(command.Context(), args[0]); err != nil {
				return err
			}
			fmt.Fprintf(command.OutOrStdout(), "sandbox %s deleted\n", args[0])
			return nil
		},
	}
	addTargetFlags(command, &cfg)
	return command
}

func addTargetFlags(command *cobra.Command, cfg *sandboxclient.Config) {
	flags := command.Flags()
	flags.StringVar(&cfg.Context, "context", "", "explicit Kubernetes context (required)")
	flags.StringVar(&cfg.Kubeconfig, "kubeconfig", "", "kubeconfig file; defaults to kubectl resolution")
	_ = command.MarkFlagRequired("context")
}

func writeExecution(command *cobra.Command, result *sandboxclient.Execution) error {
	fmt.Fprint(command.OutOrStdout(), result.Stdout)
	fmt.Fprint(command.ErrOrStderr(), result.Stderr)
	if result.ExitCode != 0 {
		return commandExitError{code: result.ExitCode}
	}
	return nil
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

func newDownCommand() *cobra.Command {
	var contextName string
	var kubeconfig string

	command := &cobra.Command{
		Use:   "down",
		Short: "Remove the Sbox profile from a cluster",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			return install.Default().Down(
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
