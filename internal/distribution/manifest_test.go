package distribution

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) Do(request *http.Request) (*http.Response, error) {
	return function(request)
}

func TestAgentSandboxManifestRejectsUnexpectedStatus(t *testing.T) {
	client := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.String() != AgentSandboxURL {
			t.Fatalf("request URL = %q, want %q", request.URL, AgentSandboxURL)
		}
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Status:     "404 Not Found",
			Body:       io.NopCloser(strings.NewReader("not found")),
		}, nil
	})

	_, err := AgentSandboxManifest(context.Background(), client)
	if err == nil || !strings.Contains(err.Error(), "unexpected HTTP status 404 Not Found") {
		t.Fatalf("AgentSandboxManifest() error = %v, want HTTP status error", err)
	}
}

func TestAgentSandboxManifestRejectsWrongSize(t *testing.T) {
	client := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Body:       io.NopCloser(bytes.NewReader([]byte("not the release manifest"))),
		}, nil
	})

	_, err := AgentSandboxManifest(context.Background(), client)
	if err == nil || !strings.Contains(err.Error(), "does not match pinned size") {
		t.Fatalf("AgentSandboxManifest() error = %v, want size error", err)
	}
}

func TestVerifyManifestAcceptsExpectedArtifact(t *testing.T) {
	manifest := []byte("release artifact")
	const checksum = "133cfccb5b503cf4040c95f3dfad56d07c1574283a1e39066b594f6ee33711ba"

	if err := verifyManifest(manifest, len(manifest), checksum); err != nil {
		t.Fatalf("verifyManifest() error = %v", err)
	}
}
