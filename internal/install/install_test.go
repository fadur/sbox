package install

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"
)

type recordingRunner struct {
	args  []string
	stdin []byte
}

func (runner *recordingRunner) Run(
	_ context.Context,
	args []string,
	stdin io.Reader,
	_ io.Writer,
	_ io.Writer,
) error {
	runner.args = append([]string(nil), args...)
	runner.stdin, _ = io.ReadAll(stdin)
	return nil
}

func TestUpRequiresExplicitContext(t *testing.T) {
	err := (Installer{}).Up(context.Background(), "", "", io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "explicit Kubernetes context") {
		t.Fatalf("Up() error = %v, want explicit context error", err)
	}
}

func TestUpAppliesVerifiedManifest(t *testing.T) {
	manifest := []byte("verified manifest")
	runner := &recordingRunner{}
	installer := Installer{
		FetchManifest: func(context.Context) ([]byte, error) {
			return manifest, nil
		},
		CommandRunner: runner,
	}

	var stdout strings.Builder
	err := installer.Up(
		context.Background(),
		"example-context",
		"/example/kubeconfig",
		&stdout,
		io.Discard,
	)
	if err != nil {
		t.Fatalf("Up() error = %v", err)
	}
	wantArgs := []string{
		"--context", "example-context",
		"--kubeconfig", "/example/kubeconfig",
		"apply", "-f", "-",
	}
	if !reflect.DeepEqual(runner.args, wantArgs) {
		t.Fatalf("runner args = %v, want %v", runner.args, wantArgs)
	}
	if !reflect.DeepEqual(runner.stdin, manifest) {
		t.Fatalf("runner stdin = %q, want %q", runner.stdin, manifest)
	}
	if !strings.Contains(stdout.String(), "agent-sandbox") {
		t.Fatalf("Up() stdout = %q, want installed component", stdout.String())
	}
}
