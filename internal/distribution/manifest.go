// Package distribution defines the upstream artifacts in the current Sbox
// distribution.
package distribution

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
)

const (
	AgentSandboxVersion = "v0.5.2"
	AgentSandboxURL     = "https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v0.5.2/sandbox-with-extensions.yaml"
	AgentSandboxSHA256  = "4c78181a5ad4c659688a3183a9275281160547973544115229325ad2f8aeeeaa"
	AgentSandboxSize    = 822830
)

// HTTPClient is the part of http.Client needed to retrieve a distribution
// artifact.
type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

// AgentSandboxManifest retrieves and verifies the pinned upstream manifest.
func AgentSandboxManifest(ctx context.Context, client HTTPClient) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, AgentSandboxURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create agent-sandbox manifest request: %w", err)
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download agent-sandbox manifest: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download agent-sandbox manifest: unexpected HTTP status %s", response.Status)
	}

	manifest, err := io.ReadAll(io.LimitReader(response.Body, AgentSandboxSize+1))
	if err != nil {
		return nil, fmt.Errorf("read agent-sandbox manifest: %w", err)
	}
	if err := verifyManifest(manifest, AgentSandboxSize, AgentSandboxSHA256); err != nil {
		return nil, fmt.Errorf("verify agent-sandbox manifest: %w", err)
	}

	return manifest, nil
}

func verifyManifest(manifest []byte, expectedSize int, expectedSHA256 string) error {
	if len(manifest) != expectedSize {
		return fmt.Errorf(
			"size %d does not match pinned size %d",
			len(manifest),
			expectedSize,
		)
	}

	checksum := fmt.Sprintf("%x", sha256.Sum256(manifest))
	if checksum != expectedSHA256 {
		return fmt.Errorf("SHA-256 checksum does not match pinned release")
	}
	return nil
}
