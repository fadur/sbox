// Package sandbox manages leased sandboxes in the current Sbox distribution.
package sandbox

import (
	"context"
	"errors"
	"fmt"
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

// Config selects a Kubernetes cluster.
type Config struct {
	Context    string
	Kubeconfig string
}

// Claim is the user-facing lifecycle state of one Sbox sandbox.
type Claim struct {
	Name      string
	Ready     bool
	ExpiresAt time.Time
}

// Execution is the result of one synchronous command.
type Execution struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

// Client manages Sbox claims through Kubernetes and attaches to their upstream
// runtime.
type Client struct {
	helper  *upstream.K8sHelper
	runtime *upstream.Client
}

// New connects to an explicitly selected Kubernetes context.
func New(ctx context.Context, cfg Config) (*Client, error) {
	if cfg.Context == "" {
		return nil, errors.New("an explicit Kubernetes context is required")
	}

	restConfig, err := loadRESTConfig(cfg)
	if err != nil {
		return nil, err
	}
	helper, err := upstream.NewK8sHelper(restConfig, logr.Discard())
	if err != nil {
		return nil, fmt.Errorf("create Kubernetes client: %w", err)
	}

	secret, err := helper.CoreClient.Secrets(distribution.Namespace).Get(
		ctx,
		distribution.RouterSecretName,
		metav1.GetOptions{},
	)
	if err != nil {
		return nil, fmt.Errorf("read router authentication secret: %w", err)
	}
	token := string(secret.Data[distribution.RouterSecretKey])
	if token == "" {
		return nil, errors.New("router authentication secret contains no token")
	}

	runtimeClient, err := upstream.NewClient(ctx, upstream.Options{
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
		return nil, fmt.Errorf("create sandbox runtime client: %w", err)
	}

	return &Client{helper: helper, runtime: runtimeClient}, nil
}

// Run creates a leased sandbox, executes one command, and removes the sandbox.
func (client *Client) Run(
	ctx context.Context,
	ttl time.Duration,
	args []string,
) (claim *Claim, execution *Execution, returnErr error) {
	claim, err := client.Create(ctx, ttl)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := client.Delete(cleanupCtx, claim.Name); err != nil && returnErr == nil {
			returnErr = fmt.Errorf("clean up sandbox after command: %w", err)
		}
	}()

	execution, returnErr = client.Exec(ctx, claim.Name, args)
	return claim, execution, returnErr
}

// Create provisions a ready sandbox with a mandatory absolute lease.
func (client *Client) Create(ctx context.Context, ttl time.Duration) (*Claim, error) {
	if ttl <= 0 || ttl > MaxTTL {
		return nil, fmt.Errorf("TTL must be greater than zero and no more than %s", MaxTTL)
	}

	expiresAt := metav1.NewTime(time.Now().UTC().Add(ttl))
	claim := &extv1beta1.SandboxClaim{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: "sbox-",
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
	created, err := client.helper.ExtensionsClient.SandboxClaims(distribution.Namespace).Create(
		ctx,
		claim,
		metav1.CreateOptions{},
	)
	if err != nil {
		return nil, fmt.Errorf("create leased sandbox claim: %w", err)
	}

	if err := waitForReady(ctx, client.helper, created.Name, expiresAt.Time); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = client.Delete(cleanupCtx, created.Name)
		return nil, err
	}

	return &Claim{Name: created.Name, Ready: true, ExpiresAt: expiresAt.Time}, nil
}

// List returns Sbox-created claims stored in Kubernetes.
func (client *Client) List(ctx context.Context) ([]Claim, error) {
	claims, err := client.helper.ExtensionsClient.SandboxClaims(distribution.Namespace).List(
		ctx,
		metav1.ListOptions{
			LabelSelector: sandboxv1beta1.CreatedByLabel + "=sbox",
		},
	)
	if err != nil {
		return nil, fmt.Errorf("list sandbox claims: %w", err)
	}

	result := make([]Claim, 0, len(claims.Items))
	for _, item := range claims.Items {
		claim := Claim{Name: item.Name, Ready: claimReady(item.Status.Conditions)}
		if item.Spec.Lifecycle != nil && item.Spec.Lifecycle.ShutdownTime != nil {
			claim.ExpiresAt = item.Spec.Lifecycle.ShutdownTime.Time
		}
		result = append(result, claim)
	}
	return result, nil
}

// Exec attaches to an existing claim and runs one synchronous command without
// deleting the sandbox.
func (client *Client) Exec(ctx context.Context, claimName string, args []string) (*Execution, error) {
	if claimName == "" {
		return nil, errors.New("sandbox claim name is required")
	}
	if len(args) == 0 {
		return nil, errors.New("command is required")
	}

	handle, err := client.runtime.GetSandbox(ctx, claimName, distribution.Namespace)
	if err != nil {
		return nil, fmt.Errorf("open sandbox %q: %w", claimName, err)
	}
	defer func() {
		_ = handle.Disconnect(context.Background())
	}()

	result, err := handle.Run(ctx, shellCommand(args))
	if err != nil {
		return nil, fmt.Errorf("execute in sandbox %q: %w", claimName, err)
	}
	return &Execution{
		ExitCode: result.ExitCode,
		Stdout:   result.Stdout,
		Stderr:   result.Stderr,
	}, nil
}

// Delete removes a claim and its owned sandbox resources.
func (client *Client) Delete(ctx context.Context, claimName string) error {
	if claimName == "" {
		return errors.New("sandbox claim name is required")
	}
	propagation := metav1.DeletePropagationForeground
	err := client.helper.ExtensionsClient.SandboxClaims(distribution.Namespace).Delete(
		ctx,
		claimName,
		metav1.DeleteOptions{PropagationPolicy: &propagation},
	)
	if k8serrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete sandbox claim %q: %w", claimName, err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		_, err := client.helper.ExtensionsClient.SandboxClaims(distribution.Namespace).Get(
			waitCtx,
			claimName,
			metav1.GetOptions{},
		)
		if k8serrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("observe deletion of sandbox claim %q: %w", claimName, err)
		}
		select {
		case <-waitCtx.Done():
			return fmt.Errorf("wait for sandbox claim %q deletion: %w", claimName, waitCtx.Err())
		case <-ticker.C:
		}
	}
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

func claimReady(conditions []metav1.Condition) bool {
	for _, condition := range conditions {
		if condition.Type == string(sandboxv1beta1.SandboxConditionReady) &&
			condition.Status == metav1.ConditionTrue {
			return true
		}
	}
	return false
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
