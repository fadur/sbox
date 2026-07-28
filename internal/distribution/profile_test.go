package distribution

import (
	"encoding/json"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
)

func TestRouterSecretManifestEncodesToken(t *testing.T) {
	manifest, err := RouterSecretManifest("synthetic-token")
	if err != nil {
		t.Fatalf("RouterSecretManifest() error = %v", err)
	}
	var secret corev1.Secret
	if err := json.Unmarshal(manifest, &secret); err != nil {
		t.Fatalf("unmarshal Secret: %v", err)
	}
	if got := string(secret.Data[RouterSecretKey]); got != "synthetic-token" {
		t.Fatalf("Secret token = %q, want synthetic token", got)
	}
}

func TestProfileManifestPinsImagesAndDefaults(t *testing.T) {
	raw, err := ProfileManifest()
	if err != nil {
		t.Fatalf("ProfileManifest() error = %v", err)
	}
	manifest := string(raw)

	for _, want := range []string{
		routerImage,
		runtimeImage,
		`"name":"` + WarmPoolName + `"`,
		`"name":"` + RouterSecretName + `"`,
		`"replicas":0`,
		`"app":"sandbox-router"`,
		`"tcpSocket":{"port":"runtime"}`,
	} {
		if !strings.Contains(manifest, want) {
			t.Fatalf("ProfileManifest() missing %q", want)
		}
	}
	for _, unwanted := range []string{":latest", "${"} {
		if strings.Contains(manifest, unwanted) {
			t.Fatalf("ProfileManifest() contains unpinned value %q", unwanted)
		}
	}
}
