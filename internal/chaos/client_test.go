package chaos

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubernetesfake "k8s.io/client-go/kubernetes/fake"
)

func TestDiscoverAndSchema(t *testing.T) {
	client := testClient("test", false, nil, testCRD("StressChaos", "stresschaos"), testCRD("PodChaos", "podchaos"), testCRD("Workflow", "workflows"))
	result, err := client.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Kinds) != 2 || result.Kinds[0].Kind != "PodChaos" || result.Kinds[1].Kind != "StressChaos" {
		t.Fatalf("unexpected discovery result: %#v", result.Kinds)
	}
	schema, err := client.Schema(context.Background(), SchemaInput{Kind: "podchaos"})
	if err != nil {
		t.Fatal(err)
	}
	if schema.Kind != "PodChaos" || schema.APIVersion != "chaos-mesh.org/v1alpha1" || schema.SpecSchema["type"] != "object" {
		t.Fatalf("unexpected schema: %#v", schema)
	}
}

func TestGenerateDoesNotWriteToCluster(t *testing.T) {
	client := testClient("test", false, nil, testCRD("PodChaos", "podchaos"))
	result, err := client.Generate(context.Background(), GenerateInput{
		Kind:      "PodChaos",
		Name:      "kill-one",
		Namespace: "test",
		Spec: map[string]any{
			"action": "pod-kill",
			"mode":   "one",
			"selector": map[string]any{
				"labelSelectors": map[string]any{"app": "web"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"apiVersion: chaos-mesh.org/v1alpha1", "kind: PodChaos", "name: kill-one", "namespace: test"} {
		if !strings.Contains(result.YAML, expected) {
			t.Fatalf("generated YAML does not contain %q:\n%s", expected, result.YAML)
		}
	}
	for _, action := range client.dynamic.(*dynamicfake.FakeDynamicClient).Actions() {
		switch action.GetVerb() {
		case "create", "update", "patch", "delete", "deletecollection":
			t.Fatalf("unexpected mutating action: %s", action.GetVerb())
		}
	}
	if len(client.kube.(*kubernetesfake.Clientset).Actions()) != 0 {
		t.Fatalf("YAML generation unexpectedly used the Kubernetes core client")
	}
}

func TestGenerateRejectsOutOfScopeNamespace(t *testing.T) {
	client := testClient("test", false, nil, testCRD("PodChaos", "podchaos"))
	_, err := client.Generate(context.Background(), GenerateInput{Kind: "PodChaos", Name: "kill-one", Namespace: "other", Spec: map[string]any{}})
	if err == nil || !strings.Contains(err.Error(), "outside configured scope") {
		t.Fatalf("expected namespace scope error, got %v", err)
	}
}

func TestGenerateRejectsOversizedDocument(t *testing.T) {
	client := testClient("test", false, nil, testCRD("PodChaos", "podchaos"))
	_, err := client.Generate(context.Background(), GenerateInput{
		Kind: "PodChaos",
		Name: "oversized",
		Spec: map[string]any{"payload": strings.Repeat("x", maxDocumentSize)},
	})
	if err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Fatalf("expected size limit error, got %v", err)
	}
}

func testClient(namespace string, allNamespaces bool, pods []runtime.Object, crds ...runtime.Object) *Client {
	dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		crdResource: "CustomResourceDefinitionList",
	}, crds...)
	return NewWithClients(kubernetesfake.NewSimpleClientset(pods...), dynamicClient, namespace, allNamespaces)
}

func testCRD(kind, plural string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apiextensions.k8s.io/v1",
		"kind":       "CustomResourceDefinition",
		"metadata":   map[string]any{"name": plural + ".chaos-mesh.org"},
		"spec": map[string]any{
			"group": "chaos-mesh.org",
			"names": map[string]any{"kind": kind, "plural": plural},
			"scope": "Namespaced",
			"versions": []any{map[string]any{
				"name":    "v1alpha1",
				"served":  true,
				"storage": true,
				"schema": map[string]any{"openAPIV3Schema": map[string]any{
					"type":        "object",
					"description": kind + " schema",
					"properties":  map[string]any{"spec": map[string]any{"type": "object"}},
				}},
			}},
		},
	}}
}

func testPod(namespace, name, app, node string, phase corev1.PodPhase) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name, Labels: map[string]string{"app": app}},
		Spec:       corev1.PodSpec{NodeName: node},
		Status:     corev1.PodStatus{Phase: phase},
	}
}
