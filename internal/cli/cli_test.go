package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunHelp(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"-h"}} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			if code := Run(args, &stdout, &stderr); code != 0 {
				t.Fatalf("Run() code = %d, want 0", code)
			}
			if !strings.Contains(stdout.String(), "sandbox platform distribution") {
				t.Fatalf("Run() stdout = %q, want project description", stdout.String())
			}
			if !strings.Contains(stdout.String(), "completion") {
				t.Fatalf("Run() stdout = %q, want completion command", stdout.String())
			}
			if stderr.Len() != 0 {
				t.Fatalf("Run() stderr = %q, want empty", stderr.String())
			}
		})
	}
}

func TestRunVersion(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"--version"}} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			if code := Run(args, &stdout, &stderr); code != 0 {
				t.Fatalf("Run() code = %d, want 0", code)
			}
			if got := stdout.String(); got != "sbx dev\n" {
				t.Fatalf("Run() stdout = %q, want %q", got, "sbx dev\n")
			}
			if stderr.Len() != 0 {
				t.Fatalf("Run() stderr = %q, want empty", stderr.String())
			}
		})
	}
}

func TestRunVersionRejectsArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := Run([]string{"version", "extra"}, &stdout, &stderr); code != 1 {
		t.Fatalf("Run() code = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("Run() stdout = %q, want empty", stdout.String())
	}
	if got := stderr.String(); !strings.Contains(got, "unknown command") {
		t.Fatalf("Run() stderr = %q, want argument error", got)
	}
}

func TestLifecycleCommandsAreRegistered(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := Run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() code = %d, want 0", code)
	}
	for _, want := range []string{"create", "delete", "down", "exec", "list", "run"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("Run() stdout = %q, want command %q", stdout.String(), want)
		}
	}
}

func TestUpHelpRequiresExplicitContext(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := Run([]string{"up", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() code = %d, want 0", code)
	}
	for _, want := range []string{"--context", "--kubeconfig"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("Run() stdout = %q, want %q", stdout.String(), want)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("Run() stderr = %q, want empty", stderr.String())
	}
}

func TestUpRequiresContextBeforeInstalling(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := Run([]string{"up"}, &stdout, &stderr); code != 1 {
		t.Fatalf("Run() code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), `required flag(s) "context" not set`) {
		t.Fatalf("Run() stderr = %q, want required context error", stderr.String())
	}
}

func TestDoctorHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := Run([]string{"doctor", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() code = %d, want 0", code)
	}
	for _, want := range []string{"--context", "--kubeconfig"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("Run() stdout = %q, want %q", stdout.String(), want)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("Run() stderr = %q, want empty", stderr.String())
	}
}

func TestRunCommandHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := Run([]string{"run", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() code = %d, want 0", code)
	}
	for _, want := range []string{"--context", "--kubeconfig", "--ttl"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("Run() stdout = %q, want %q", stdout.String(), want)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("Run() stderr = %q, want empty", stderr.String())
	}
}

func TestLifecycleCommandHelp(t *testing.T) {
	for _, test := range []struct {
		command string
		wants   []string
	}{
		{command: "create", wants: []string{"--context", "--kubeconfig", "--ttl"}},
		{command: "list", wants: []string{"--context", "--kubeconfig"}},
		{command: "exec", wants: []string{"CLAIM", "COMMAND", "--context", "--kubeconfig"}},
		{command: "delete", wants: []string{"CLAIM", "--context", "--kubeconfig"}},
		{command: "down", wants: []string{"--context", "--kubeconfig"}},
	} {
		t.Run(test.command, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run([]string{test.command, "--help"}, &stdout, &stderr); code != 0 {
				t.Fatalf("Run() code = %d, want 0", code)
			}
			for _, want := range test.wants {
				if !strings.Contains(stdout.String(), want) {
					t.Fatalf("Run() stdout = %q, want %q", stdout.String(), want)
				}
			}
			if stderr.Len() != 0 {
				t.Fatalf("Run() stderr = %q, want empty", stderr.String())
			}
		})
	}
}

func TestCommandExitError(t *testing.T) {
	err := commandExitError{code: 42}
	if got := err.Error(); !strings.Contains(got, "42") {
		t.Fatalf("Error() = %q, want exit status", got)
	}
}
