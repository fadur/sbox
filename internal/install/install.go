// Package install applies the current Sbox distribution to a Kubernetes
// cluster selected by the operator.
package install

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"time"

	"github.com/fadur/sbox/internal/distribution"
)

// CommandRunner executes an external command with the supplied standard
// streams.
type CommandRunner interface {
	Run(context.Context, []string, io.Reader, io.Writer, io.Writer) error
}

// ManifestFetcher returns a previously verified distribution manifest.
type ManifestFetcher func(context.Context) ([]byte, error)

// Installer installs the pinned distribution.
type Installer struct {
	FetchManifest ManifestFetcher
	CommandRunner CommandRunner
}

// Up applies the current distribution using an explicit Kubernetes context.
func (installer Installer) Up(
	ctx context.Context,
	contextName string,
	kubeconfig string,
	stdout io.Writer,
	stderr io.Writer,
) error {
	if contextName == "" {
		return fmt.Errorf("an explicit Kubernetes context is required")
	}

	manifest, err := installer.FetchManifest(ctx)
	if err != nil {
		return err
	}

	args := []string{"--context", contextName}
	if kubeconfig != "" {
		args = append(args, "--kubeconfig", kubeconfig)
	}
	args = append(args, "apply", "-f", "-")

	if err := installer.CommandRunner.Run(ctx, args, bytes.NewReader(manifest), stdout, stderr); err != nil {
		return fmt.Errorf("apply Sbox distribution: %w", err)
	}

	fmt.Fprintf(stdout, "Sbox distribution installed (agent-sandbox %s)\n", distribution.AgentSandboxVersion)
	return nil
}

// ExecKubectl runs the kubectl executable found on PATH.
type ExecKubectl struct{}

// Run implements CommandRunner.
func (ExecKubectl) Run(
	ctx context.Context,
	args []string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
) error {
	path, err := exec.LookPath("kubectl")
	if err != nil {
		return fmt.Errorf("find kubectl on PATH: %w", err)
	}

	command := exec.CommandContext(ctx, path, args...)
	command.Stdin = stdin
	command.Stdout = stdout
	command.Stderr = stderr
	return command.Run()
}

// Default returns the production installer.
func Default() Installer {
	return Installer{
		FetchManifest: func(ctx context.Context) ([]byte, error) {
			return distribution.AgentSandboxManifest(ctx, &http.Client{Timeout: 2 * time.Minute})
		},
		CommandRunner: ExecKubectl{},
	}
}
