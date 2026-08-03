package install

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/fadur/sbox/internal/distribution"
)

type recordingRunner struct {
	calls  [][]string
	stdins [][]byte
	output map[int]string
	err    error
	failAt int
}

func (runner *recordingRunner) Run(
	_ context.Context,
	args []string,
	stdin io.Reader,
	stdout io.Writer,
	_ io.Writer,
) error {
	runner.calls = append(runner.calls, append([]string(nil), args...))
	var content []byte
	if stdin != nil {
		content, _ = io.ReadAll(stdin)
	}
	runner.stdins = append(runner.stdins, content)
	if output := runner.output[len(runner.calls)-1]; output != "" {
		_, _ = io.WriteString(stdout, output)
	}
	if runner.err != nil && len(runner.calls)-1 == runner.failAt {
		return runner.err
	}
	return nil
}

func TestDownRemovesOnlySboxProfile(t *testing.T) {
	runner := &recordingRunner{}
	installer := Installer{CommandRunner: runner}
	var stdout strings.Builder

	err := installer.Down(
		context.Background(),
		"example-context",
		"/example/kubeconfig",
		&stdout,
		io.Discard,
	)
	if err != nil {
		t.Fatalf("Down() error = %v", err)
	}
	if len(runner.calls) != 3 {
		t.Fatalf("runner calls = %d, want 3", len(runner.calls))
	}
	if !strings.Contains(strings.Join(runner.calls[0], " "), "created-by=sbox") {
		t.Fatalf("claim inspection args = %v, want Sbox ownership selector", runner.calls[0])
	}
	if !reflect.DeepEqual(
		runner.calls[1],
		[]string{
			"--context", "example-context",
			"--kubeconfig", "/example/kubeconfig",
			"delete", "--ignore-not-found", "-f", "-",
		},
	) {
		t.Fatalf("profile delete args = %v", runner.calls[1])
	}
	if strings.Contains(string(runner.stdins[1]), "CustomResourceDefinition") {
		t.Fatal("profile delete unexpectedly contains upstream CRDs")
	}
	if !strings.Contains(stdout.String(), "shared agent-sandbox components remain") {
		t.Fatalf("Down() stdout = %q, want shared-component notice", stdout.String())
	}
}

func TestDownRefusesWhileClaimsExist(t *testing.T) {
	runner := &recordingRunner{
		output: map[int]string{
			0: "sandboxclaim.extensions.agents.x-k8s.io/sbox-active\n",
		},
	}
	installer := Installer{CommandRunner: runner}

	err := installer.Down(
		context.Background(),
		"example-context",
		"",
		io.Discard,
		io.Discard,
	)
	if err == nil || !strings.Contains(err.Error(), "sandbox claims exist") {
		t.Fatalf("Down() error = %v, want active-claim refusal", err)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("runner calls = %d, want inspection only", len(runner.calls))
	}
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
		NewToken: func() (string, error) {
			return "synthetic-token", nil
		},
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
	if len(runner.calls) != 4 {
		t.Fatalf("runner calls = %d, want 4", len(runner.calls))
	}
	if !reflect.DeepEqual(runner.calls[0], wantArgs) {
		t.Fatalf("upstream apply args = %v, want %v", runner.calls[0], wantArgs)
	}
	if !reflect.DeepEqual(runner.stdins[0], manifest) {
		t.Fatalf("runner stdin = %q, want %q", runner.stdins[0], manifest)
	}
	if !strings.Contains(string(runner.stdins[2]), "sbox-router-auth") {
		t.Fatalf("secret manifest = %q, want router secret", runner.stdins[2])
	}
	profile, err := distribution.ProfileManifest()
	if err != nil {
		t.Fatalf("ProfileManifest() error = %v", err)
	}
	if !reflect.DeepEqual(runner.stdins[3], profile) {
		t.Fatalf("profile manifest differs from distribution profile")
	}
	if !strings.Contains(stdout.String(), "agent-sandbox") {
		t.Fatalf("Up() stdout = %q, want installed component", stdout.String())
	}
}

func TestDoctorChecksDistributionWithoutInput(t *testing.T) {
	runner := &recordingRunner{}
	installer := Installer{CommandRunner: runner}
	var stdout strings.Builder

	err := installer.Doctor(
		context.Background(),
		"example-context",
		"/example/kubeconfig",
		&stdout,
	)
	if err != nil {
		t.Fatalf("Doctor() error = %v", err)
	}

	if len(runner.calls) != 6 {
		t.Fatalf("runner calls = %d, want 6", len(runner.calls))
	}
	wantContextCall := []string{
		"--kubeconfig", "/example/kubeconfig",
		"config", "get-contexts", "example-context", "--output=name",
	}
	if !reflect.DeepEqual(runner.calls[0], wantContextCall) {
		t.Fatalf("context call = %v, want %v", runner.calls[0], wantContextCall)
	}
	for index, call := range runner.calls[1:] {
		if len(call) < 4 || !reflect.DeepEqual(
			call[:4],
			[]string{"--context", "example-context", "--kubeconfig", "/example/kubeconfig"},
		) {
			t.Fatalf("runner call %d = %v, want explicit target", index, call)
		}
		if len(runner.stdins[index+1]) != 0 {
			t.Fatalf("runner stdin %d = %q, want empty", index, runner.stdins[index+1])
		}
	}
	if !strings.Contains(stdout.String(), "Sbox is ready") {
		t.Fatalf("Doctor() stdout = %q, want ready result", stdout.String())
	}
}

func TestDoctorStopsAtFirstFailedCheck(t *testing.T) {
	runner := &recordingRunner{err: errors.New("synthetic kubectl failure")}
	installer := Installer{CommandRunner: runner}
	var stdout strings.Builder

	err := installer.Doctor(
		context.Background(),
		"example-context",
		"",
		&stdout,
	)
	if err == nil || !strings.Contains(err.Error(), `Kubernetes context "example-context" is unavailable`) {
		t.Fatalf("Doctor() error = %v, want unavailable context", err)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("runner calls = %d, want 1", len(runner.calls))
	}
	if got := stdout.String(); got != "[fail] Kubernetes context \"example-context\"\n" {
		t.Fatalf("Doctor() stdout = %q, want failed context", got)
	}
}

func TestDoctorReportsFailedReadinessCheck(t *testing.T) {
	runner := &recordingRunner{
		err:    errors.New("synthetic kubectl failure"),
		failAt: 1,
	}
	installer := Installer{CommandRunner: runner}
	var stdout strings.Builder

	err := installer.Doctor(
		context.Background(),
		"example-context",
		"",
		&stdout,
	)
	if err == nil || !strings.Contains(err.Error(), "Kubernetes API is ready") {
		t.Fatalf("Doctor() error = %v, want failed API check", err)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("runner calls = %d, want 2", len(runner.calls))
	}
	wantOutput := "" +
		"[ok] Kubernetes context \"example-context\"\n" +
		"[fail] Kubernetes API is ready\n"
	if got := stdout.String(); got != wantOutput {
		t.Fatalf("Doctor() stdout = %q, want %q", got, wantOutput)
	}
}
