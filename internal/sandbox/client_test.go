package sandbox

import (
	"io"
	"net/http"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	sandboxv1beta1 "sigs.k8s.io/agent-sandbox/api/v1beta1"
)

func TestShellCommandPreservesArguments(t *testing.T) {
	args := []string{"sh", "-lc", "printf '%s' \"$HOME\""}
	got := shellCommand(args)
	want := `'sh' '-lc' 'printf '"'"'%s'"'"' "$HOME"'`
	if got != want {
		t.Fatalf("shellCommand() = %q, want %q", got, want)
	}
}

func TestSandboxReadyRequiresTrueReadyCondition(t *testing.T) {
	conditions := []metav1.Condition{
		{
			Type:   string(sandboxv1beta1.SandboxConditionReady),
			Status: metav1.ConditionFalse,
		},
		{
			Type:   "Unrelated",
			Status: metav1.ConditionTrue,
		},
	}
	if sandboxReady(conditions) {
		t.Fatal("sandboxReady() = true before Ready condition")
	}
	conditions[0].Status = metav1.ConditionTrue
	if !sandboxReady(conditions) {
		t.Fatal("sandboxReady() = false for true Ready condition")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}

func TestBearerTransportAddsAuthorizationWithoutMutatingRequest(t *testing.T) {
	request, err := http.NewRequest(http.MethodGet, "http://example.invalid", nil)
	if err != nil {
		t.Fatal(err)
	}

	transport := bearerTransport{
		token: "synthetic-token",
		base: roundTripFunc(func(got *http.Request) (*http.Response, error) {
			if value := got.Header.Get("Authorization"); value != "Bearer synthetic-token" {
				t.Fatalf("Authorization = %q", value)
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader("ok")),
			}, nil
		}),
	}

	response, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatalf("RoundTrip() error = %v", err)
	}
	response.Body.Close()
	if value := request.Header.Get("Authorization"); value != "" {
		t.Fatalf("original Authorization = %q, want empty", value)
	}
}
