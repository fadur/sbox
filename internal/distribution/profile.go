package distribution

import (
	"encoding/json"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
	sandboxv1beta1 "sigs.k8s.io/agent-sandbox/api/v1beta1"
	extv1beta1 "sigs.k8s.io/agent-sandbox/extensions/api/v1beta1"
)

const (
	Namespace        = "agent-sandbox-system"
	RouterSecretName = "sbox-router-auth"
	RouterSecretKey  = "auth-token"
	WarmPoolName     = "sbox-default"

	routerImage = "us-central1-docker.pkg.dev/k8s-staging-images/agent-sandbox/sandbox-router@" +
		"sha256:fd69cd155ce2a28f75236f7fc265f780217fb10598bb91df064fc3f1a8b68629"
	runtimeImage = "registry.k8s.io/agent-sandbox/python-runtime-sandbox:v0.5.2"
)

// RouterSecretManifest serializes the router bearer token as a Kubernetes
// Secret.
func RouterSecretManifest(token string) ([]byte, error) {
	secret := corev1.Secret{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "v1",
			Kind:       "Secret",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      RouterSecretName,
			Namespace: Namespace,
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			RouterSecretKey: []byte(token),
		},
	}
	return json.Marshal(secret)
}

// ProfileManifest serializes the typed resources in the Sbox local profile as
// a Kubernetes List accepted by kubectl apply.
func ProfileManifest() ([]byte, error) {
	selectorLabels := map[string]string{"app.kubernetes.io/name": "sbox-router"}
	podLabels := map[string]string{
		"app.kubernetes.io/name": "sbox-router",
		"app":                    "sandbox-router",
	}
	resources := []any{
		corev1.Service{
			TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Service"},
			ObjectMeta: metav1.ObjectMeta{
				Name:      "sandbox-router-svc",
				Namespace: Namespace,
			},
			Spec: corev1.ServiceSpec{
				Selector: selectorLabels,
				Ports: []corev1.ServicePort{{
					Name:       "http",
					Port:       8080,
					TargetPort: intstr.FromString("http"),
				}},
			},
		},
		appsv1.Deployment{
			TypeMeta: metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
			ObjectMeta: metav1.ObjectMeta{
				Name:      "sbox-router",
				Namespace: Namespace,
			},
			Spec: appsv1.DeploymentSpec{
				Replicas: ptr.To[int32](1),
				Selector: &metav1.LabelSelector{MatchLabels: selectorLabels},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: podLabels},
					Spec: corev1.PodSpec{
						SecurityContext: &corev1.PodSecurityContext{
							RunAsNonRoot: ptr.To(true),
							RunAsUser:    ptr.To[int64](1000),
							RunAsGroup:   ptr.To[int64](1000),
							SeccompProfile: &corev1.SeccompProfile{
								Type: corev1.SeccompProfileTypeRuntimeDefault,
							},
						},
						Containers: []corev1.Container{{
							Name:  "router",
							Image: routerImage,
							Env: []corev1.EnvVar{
								{
									Name: "ROUTER_AUTH_TOKEN",
									ValueFrom: &corev1.EnvVarSource{
										SecretKeyRef: &corev1.SecretKeySelector{
											LocalObjectReference: corev1.LocalObjectReference{Name: RouterSecretName},
											Key:                  RouterSecretKey,
										},
									},
								},
								{Name: "PROXY_TIMEOUT_SECONDS", Value: "180"},
							},
							Ports: []corev1.ContainerPort{{
								Name:          "http",
								ContainerPort: 8080,
							}},
							ReadinessProbe: httpProbe("/healthz", "http"),
							LivenessProbe:  httpProbe("/healthz", "http"),
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("100m"),
									corev1.ResourceMemory: resource.MustParse("128Mi"),
								},
								Limits: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("1"),
									corev1.ResourceMemory: resource.MustParse("1Gi"),
								},
							},
							SecurityContext: &corev1.SecurityContext{
								AllowPrivilegeEscalation: ptr.To(false),
								ReadOnlyRootFilesystem:   ptr.To(true),
								Capabilities: &corev1.Capabilities{
									Drop: []corev1.Capability{"ALL"},
								},
							},
						}},
					},
				},
			},
		},
		extv1beta1.SandboxTemplate{
			TypeMeta: metav1.TypeMeta{
				APIVersion: extv1beta1.GroupVersion.String(),
				Kind:       "SandboxTemplate",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      WarmPoolName,
				Namespace: Namespace,
			},
			Spec: extv1beta1.SandboxTemplateSpec{
				SandboxBlueprint: sandboxv1beta1.SandboxBlueprint{
					PodTemplate: sandboxv1beta1.PodTemplate{
						Spec: corev1.PodSpec{
							AutomountServiceAccountToken: ptr.To(false),
							RestartPolicy:                corev1.RestartPolicyOnFailure,
							Containers: []corev1.Container{{
								Name:  "runtime",
								Image: runtimeImage,
								Ports: []corev1.ContainerPort{{
									Name:          "runtime",
									ContainerPort: 8888,
								}},
								ReadinessProbe: httpProbe("/", "runtime"),
								LivenessProbe:  tcpProbe("runtime"),
								Resources: corev1.ResourceRequirements{
									Requests: corev1.ResourceList{
										corev1.ResourceCPU:              resource.MustParse("250m"),
										corev1.ResourceMemory:           resource.MustParse("512Mi"),
										corev1.ResourceEphemeralStorage: resource.MustParse("512Mi"),
									},
									Limits: corev1.ResourceList{
										corev1.ResourceCPU:              resource.MustParse("2"),
										corev1.ResourceMemory:           resource.MustParse("2Gi"),
										corev1.ResourceEphemeralStorage: resource.MustParse("4Gi"),
									},
								},
								SecurityContext: &corev1.SecurityContext{
									AllowPrivilegeEscalation: ptr.To(false),
									Capabilities: &corev1.Capabilities{
										Drop: []corev1.Capability{"ALL"},
									},
								},
							}},
						},
					},
				},
			},
		},
		extv1beta1.SandboxWarmPool{
			TypeMeta: metav1.TypeMeta{
				APIVersion: extv1beta1.GroupVersion.String(),
				Kind:       "SandboxWarmPool",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      WarmPoolName,
				Namespace: Namespace,
			},
			Spec: extv1beta1.SandboxWarmPoolSpec{
				Replicas: ptr.To[int32](0),
				TemplateRef: extv1beta1.SandboxTemplateRef{
					Name: WarmPoolName,
				},
			},
		},
	}

	items := make([]runtime.RawExtension, 0, len(resources))
	for _, object := range resources {
		raw, err := json.Marshal(object)
		if err != nil {
			return nil, err
		}
		items = append(items, runtime.RawExtension{Raw: raw})
	}

	list := corev1.List{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "List"},
		Items:    items,
	}
	return json.Marshal(list)
}

func httpProbe(path, port string) *corev1.Probe {
	return &corev1.Probe{
		ProbeHandler: corev1.ProbeHandler{
			HTTPGet: &corev1.HTTPGetAction{
				Path: path,
				Port: intstr.FromString(port),
			},
		},
		PeriodSeconds: 5,
	}
}

func tcpProbe(port string) *corev1.Probe {
	return &corev1.Probe{
		ProbeHandler: corev1.ProbeHandler{
			TCPSocket: &corev1.TCPSocketAction{
				Port: intstr.FromString(port),
			},
		},
		PeriodSeconds: 5,
	}
}
