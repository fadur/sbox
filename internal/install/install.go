// Package install applies the current Sbox distribution to a Kubernetes
// cluster selected by the operator.
package install

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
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
	NewToken      func() (string, error)
}

// Down removes Sbox-owned profile resources. It intentionally leaves the
// shared upstream controller and CRDs installed.
func (installer Installer) Down(
	ctx context.Context,
	contextName string,
	kubeconfig string,
	stdout io.Writer,
	stderr io.Writer,
) error {
	if contextName == "" {
		return fmt.Errorf("an explicit Kubernetes context is required")
	}

	var active bytes.Buffer
	err := installer.CommandRunner.Run(
		ctx,
		kubectlArgs(
			contextName,
			kubeconfig,
			"--namespace", distribution.Namespace,
			"get", "sandboxclaims.extensions.agents.x-k8s.io",
			"--selector", "agents.x-k8s.io/created-by=sbox",
			"--output=name",
		),
		nil,
		&active,
		stderr,
	)
	if err != nil {
		return fmt.Errorf("inspect active Sbox claims: %w", err)
	}
	if strings.TrimSpace(active.String()) != "" {
		return errors.New("refusing to remove Sbox while sandbox claims exist; delete them first")
	}

	profile, err := distribution.ProfileManifest()
	if err != nil {
		return fmt.Errorf("serialize Sbox profile: %w", err)
	}
	err = installer.CommandRunner.Run(
		ctx,
		kubectlArgs(contextName, kubeconfig, "delete", "--ignore-not-found", "-f", "-"),
		bytes.NewReader(profile),
		stdout,
		stderr,
	)
	if err != nil {
		return fmt.Errorf("remove Sbox profile: %w", err)
	}
	err = installer.CommandRunner.Run(
		ctx,
		kubectlArgs(
			contextName,
			kubeconfig,
			"--namespace", distribution.Namespace,
			"delete", "secret", distribution.RouterSecretName,
			"--ignore-not-found",
		),
		nil,
		stdout,
		stderr,
	)
	if err != nil {
		return fmt.Errorf("remove router authentication secret: %w", err)
	}

	fmt.Fprintln(stdout, "Sbox profile removed; shared agent-sandbox components remain installed")
	return nil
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

	if err := installer.apply(ctx, args, manifest, stdout, stderr); err != nil {
		return fmt.Errorf("apply upstream distribution: %w", err)
	}

	if err := installer.ensureRouterSecret(ctx, contextName, kubeconfig, stdout, stderr); err != nil {
		return err
	}

	profile, err := distribution.ProfileManifest()
	if err != nil {
		return fmt.Errorf("serialize Sbox profile: %w", err)
	}
	if err := installer.apply(ctx, args, profile, stdout, stderr); err != nil {
		return fmt.Errorf("apply Sbox profile: %w", err)
	}

	fmt.Fprintf(stdout, "Sbox distribution installed (agent-sandbox %s)\n", distribution.AgentSandboxVersion)
	return nil
}

func (installer Installer) apply(
	ctx context.Context,
	args []string,
	manifest []byte,
	stdout io.Writer,
	stderr io.Writer,
) error {
	return installer.CommandRunner.Run(ctx, args, bytes.NewReader(manifest), stdout, stderr)
}

func (installer Installer) ensureRouterSecret(
	ctx context.Context,
	contextName string,
	kubeconfig string,
	stdout io.Writer,
	stderr io.Writer,
) error {
	var existing bytes.Buffer
	err := installer.CommandRunner.Run(
		ctx,
		kubectlArgs(
			contextName,
			kubeconfig,
			"--namespace", distribution.Namespace,
			"get", "secret", distribution.RouterSecretName,
			"--ignore-not-found",
			"--output=name",
		),
		nil,
		&existing,
		stderr,
	)
	if err != nil {
		return fmt.Errorf("inspect router authentication secret: %w", err)
	}
	if strings.TrimSpace(existing.String()) != "" {
		return nil
	}

	token, err := installer.NewToken()
	if err != nil {
		return fmt.Errorf("generate router authentication token: %w", err)
	}
	secretManifest, err := distribution.RouterSecretManifest(token)
	if err != nil {
		return fmt.Errorf("serialize router authentication secret: %w", err)
	}
	err = installer.CommandRunner.Run(
		ctx,
		kubectlArgs(contextName, kubeconfig, "create", "-f", "-"),
		bytes.NewReader(secretManifest),
		stdout,
		stderr,
	)
	if err != nil {
		return fmt.Errorf("create router authentication secret: %w", err)
	}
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
		{
			name: "Sbox router is ready",
			args: []string{
				"--namespace", distribution.Namespace,
				"rollout", "status",
				"deployment/sbox-router",
				"--timeout=0s",
			},
		},
		{
			name: "Sbox default runtime is installed",
			args: []string{
				"--namespace", distribution.Namespace,
				"get",
				"sandboxtemplate.extensions.agents.x-k8s.io/" + distribution.WarmPoolName,
				"sandboxwarmpool.extensions.agents.x-k8s.io/" + distribution.WarmPoolName,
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
		NewToken: func() (string, error) {
			random := make([]byte, 32)
			if _, err := rand.Read(random); err != nil {
				return "", err
			}
			return base64.RawURLEncoding.EncodeToString(random), nil
		},
	}
}
