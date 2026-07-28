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

var requiredCRDs = []string{
	"sandboxes.agents.x-k8s.io",
	"sandboxclaims.extensions.agents.x-k8s.io",
	"sandboxtemplates.extensions.agents.x-k8s.io",
	"sandboxwarmpools.extensions.agents.x-k8s.io",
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

	args := kubectlArgs(contextName, kubeconfig, "apply", "-f", "-")

	if err := installer.CommandRunner.Run(ctx, args, bytes.NewReader(manifest), stdout, stderr); err != nil {
		return fmt.Errorf("apply Sbox distribution: %w", err)
	}

	fmt.Fprintf(stdout, "Sbox distribution installed (agent-sandbox %s)\n", distribution.AgentSandboxVersion)
	return nil
}

// Doctor checks whether the pinned distribution is ready without changing the
// cluster.
func (installer Installer) Doctor(
	ctx context.Context,
	contextName string,
	kubeconfig string,
	stdout io.Writer,
) error {
	if contextName == "" {
		return fmt.Errorf("an explicit Kubernetes context is required")
	}

	var contextOutput bytes.Buffer
	err := installer.CommandRunner.Run(
		ctx,
		kubeconfigArgs(
			kubeconfig,
			"config", "get-contexts", contextName, "--output=name",
		),
		nil,
		&contextOutput,
		&contextOutput,
	)
	if err != nil {
		fmt.Fprintf(stdout, "[fail] Kubernetes context %q\n", contextName)
		return fmt.Errorf(
			"Kubernetes context %q is unavailable; verify the name and kubeconfig: %w",
			contextName,
			err,
		)
	}
	fmt.Fprintf(stdout, "[ok] Kubernetes context %q\n", contextName)

	checks := []struct {
		name string
		args []string
	}{
		{
			name: "Kubernetes API is ready",
			args: []string{"get", "--raw=/readyz"},
		},
		{
			name: "agent-sandbox CRDs are installed",
			args: append([]string{"get", "customresourcedefinitions.apiextensions.k8s.io"}, requiredCRDs...),
		},
		{
			name: "agent-sandbox controller is ready",
			args: []string{
				"--namespace", "agent-sandbox-system",
				"rollout", "status",
				"deployment/agent-sandbox-controller",
				"--timeout=0s",
			},
		},
	}

	for _, check := range checks {
		var commandOutput bytes.Buffer
		err := installer.CommandRunner.Run(
			ctx,
			kubectlArgs(contextName, kubeconfig, check.args...),
			nil,
			&commandOutput,
			&commandOutput,
		)
		if err != nil {
			fmt.Fprintf(stdout, "[fail] %s\n", check.name)
			return fmt.Errorf("%s: kubectl check failed: %w", check.name, err)
		}
		fmt.Fprintf(stdout, "[ok] %s\n", check.name)
	}

	fmt.Fprintln(stdout, "Sbox is ready")
	return nil
}

func kubectlArgs(contextName, kubeconfig string, args ...string) []string {
	result := []string{"--context", contextName}
	return append(result, kubeconfigArgs(kubeconfig, args...)...)
}

func kubeconfigArgs(kubeconfig string, args ...string) []string {
	var result []string
	if kubeconfig != "" {
		result = append(result, "--kubeconfig", kubeconfig)
	}
	return append(result, args...)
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
