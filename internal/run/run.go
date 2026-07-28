// Package run executes commands in leased sandboxes from the current Sbox
// distribution.
package run

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-logr/logr"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	sandboxv1beta1 "sigs.k8s.io/agent-sandbox/api/v1beta1"
	upstream "sigs.k8s.io/agent-sandbox/clients/go/sandbox"
	extv1beta1 "sigs.k8s.io/agent-sandbox/extensions/api/v1beta1"

	"github.com/fadur/sbox/internal/distribution"
)

const MaxTTL = 24 * time.Hour

// Config selects the cluster and lease for one command.
type Config struct {
	Context    string
	Kubeconfig string
	TTL        time.Duration
}

// Execute creates a leased sandbox, runs a command, and deletes the sandbox on
// normal completion. The lease remains the cleanup backstop if the client
// disappears.
func Execute(
	ctx context.Context,
	cfg Config,
	args []string,
	stdout io.Writer,
	stderr io.Writer,
) (exitCode int, retErr error) {
	if cfg.Context == "" {
		return 1, errors.New("an explicit Kubernetes context is required")
	}
	if cfg.TTL <= 0 || cfg.TTL > MaxTTL {
		return 1, fmt.Errorf("TTL must be greater than zero and no more than %s", MaxTTL)
	}
	if len(args) == 0 {
		return 1, errors.New("command is required")
	}

	restConfig, err := loadRESTConfig(cfg)
	if err != nil {
		return 1, err
	}
	helper, err := upstream.NewK8sHelper(restConfig, logr.Discard())
	if err != nil {
		return 1, fmt.Errorf("create Kubernetes client: %w", err)
	}

	secret, err := helper.CoreClient.Secrets(distribution.Namespace).Get(
		ctx,
		distribution.RouterSecretName,
		metav1.GetOptions{},
	)
	if err != nil {
		return 1, fmt.Errorf("read router authentication secret: %w", err)
	}
	token := string(secret.Data[distribution.RouterSecretKey])
	if token == "" {
		return 1, errors.New("router authentication secret contains no token")
	}

	expiresAt := metav1.NewTime(time.Now().UTC().Add(cfg.TTL))
	claim := &extv1beta1.SandboxClaim{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: "sbox-run-",
			Namespace:    distribution.Namespace,
			Labels: map[string]string{
				sandboxv1beta1.CreatedByLabel: "sbox",
			},
		},
		Spec: extv1beta1.SandboxClaimSpec{
			WarmPoolRef: extv1beta1.SandboxWarmPoolRef{
				Name: distribution.WarmPoolName,
			},
			Lifecycle: &extv1beta1.Lifecycle{
				ShutdownTime:   &expiresAt,
				ShutdownPolicy: extv1beta1.ShutdownPolicyDeleteForeground,
			},
		},
	}
	created, err := helper.ExtensionsClient.SandboxClaims(distribution.Namespace).Create(
		ctx,
		claim,
		metav1.CreateOptions{},
	)
	if err != nil {
		return 1, fmt.Errorf("create leased sandbox claim: %w", err)
	}

	claimed := true
	defer func() {
		if !claimed {
			return
		}
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := helper.ExtensionsClient.SandboxClaims(distribution.Namespace).Delete(
			cleanupCtx,
			created.Name,
			metav1.DeleteOptions{},
		)
		if err != nil && retErr == nil {
			retErr = fmt.Errorf("delete sandbox claim %q: %w", created.Name, err)
		}
	}()

	client, err := upstream.NewClient(ctx, upstream.Options{
		WarmPoolName: distribution.WarmPoolName,
		Namespace:    distribution.Namespace,
		K8sHelper:    helper,
		HTTPTransport: bearerTransport{
			token: token,
			base:  http.DefaultTransport,
		},
		Quiet: true,
	})
	if err != nil {
		return 1, fmt.Errorf("create sandbox runtime client: %w", err)
	}

	if err := waitForReady(ctx, helper, created.Name, expiresAt.Time); err != nil {
		return 1, err
	}
	sandbox, err := client.GetSandbox(ctx, created.Name, distribution.Namespace)
	if err != nil {
		return 1, fmt.Errorf("open leased sandbox: %w", err)
	}
	fmt.Fprintf(stderr, "sandbox %s expires %s\n", created.Name, expiresAt.Format(time.RFC3339))

	result, err := sandbox.Run(ctx, shellCommand(args))
	if err != nil {
		return 1, fmt.Errorf("execute sandbox command: %w", err)
	}
	if _, err := io.WriteString(stdout, result.Stdout); err != nil {
		return 1, fmt.Errorf("write command stdout: %w", err)
	}
	if _, err := io.WriteString(stderr, result.Stderr); err != nil {
		return 1, fmt.Errorf("write command stderr: %w", err)
	}

	if err := sandbox.Close(context.Background()); err != nil {
		return result.ExitCode, fmt.Errorf("delete sandbox after command: %w", err)
	}
	claimed = false
	return result.ExitCode, nil
}

func waitForReady(
	ctx context.Context,
	helper *upstream.K8sHelper,
	claimName string,
	expiresAt time.Time,
) error {
	deadline := time.Now().Add(3 * time.Minute)
	if expiresAt.Before(deadline) {
		deadline = expiresAt
	}
	waitCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for {
		claim, err := helper.ExtensionsClient.SandboxClaims(distribution.Namespace).Get(
			waitCtx,
			claimName,
			metav1.GetOptions{},
		)
		if err != nil {
			return fmt.Errorf("observe leased sandbox claim: %w", err)
		}
		if sandboxName := claim.Status.SandboxStatus.Name; sandboxName != "" {
			sandbox, getErr := helper.AgentsClient.Sandboxes(distribution.Namespace).Get(
				waitCtx,
				sandboxName,
				metav1.GetOptions{},
			)
			switch {
			case k8serrors.IsNotFound(getErr):
			case getErr != nil:
				return fmt.Errorf("observe sandbox readiness: %w", getErr)
			case sandboxReady(sandbox.Status.Conditions):
				return nil
			}
		}

		select {
		case <-waitCtx.Done():
			return fmt.Errorf("sandbox did not become ready before its lease deadline: %w", waitCtx.Err())
		case <-ticker.C:
		}
	}
}

func sandboxReady(conditions []metav1.Condition) bool {
	for _, condition := range conditions {
		if condition.Type == string(sandboxv1beta1.SandboxConditionReady) &&
			condition.Status == metav1.ConditionTrue {
			return true
		}
	}
	return false
}

func loadRESTConfig(cfg Config) (*rest.Config, error) {
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	if cfg.Kubeconfig != "" {
		loadingRules.ExplicitPath = cfg.Kubeconfig
	}
	overrides := &clientcmd.ConfigOverrides{CurrentContext: cfg.Context}
	restConfig, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		loadingRules,
		overrides,
	).ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("load Kubernetes context %q: %w", cfg.Context, err)
	}
	return restConfig, nil
}

func shellCommand(args []string) string {
	quoted := make([]string, len(args))
	for index, arg := range args {
		quoted[index] = "'" + strings.ReplaceAll(arg, "'", `'"'"'`) + "'"
	}
	return strings.Join(quoted, " ")
}

type bearerTransport struct {
	token string
	base  http.RoundTripper
}

func (transport bearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	cloned := request.Clone(request.Context())
	cloned.Header = request.Header.Clone()
	cloned.Header.Set("Authorization", "Bearer "+transport.token)
	return transport.base.RoundTrip(cloned)
}
