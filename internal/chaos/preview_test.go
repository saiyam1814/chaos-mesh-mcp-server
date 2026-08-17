package chaos

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

func TestPreviewPodSelector(t *testing.T) {
	pods := []runtime.Object{
		testPod("test", "web-a", "web", "node-a", corev1.PodRunning),
		testPod("test", "web-b", "web", "node-b", corev1.PodRunning),
		testPod("test", "db", "db", "node-a", corev1.PodPending),
	}
	client := testClient("test", false, pods, testCRD("PodChaos", "podchaos"))
	result, err := client.Preview(context.Background(), PreviewInput{YAML: `
apiVersion: chaos-mesh.org/v1alpha1
kind: PodChaos
metadata:
  name: kill-half
  namespace: test
spec:
  action: pod-kill
  mode: fixed-percent
  value: "50"
  selector:
    labelSelectors:
      app: web
    podPhaseSelectors:
    - Running
`})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Supported || result.EligibleCount != 2 || result.Selection.Minimum != 1 || result.Selection.Maximum != 1 || !result.Selection.Exact {
		t.Fatalf("unexpected preview: %#v", result)
	}
	if len(result.EligiblePods) != 2 || result.EligiblePods[0].Name != "web-a" || result.EligiblePods[1].Name != "web-b" {
		t.Fatalf("unexpected targets: %#v", result.EligiblePods)
	}
	if len(result.Warnings) == 0 || !strings.Contains(result.Warnings[len(result.Warnings)-1], "candidates") {
		t.Fatalf("missing randomized identity warning: %#v", result.Warnings)
	}
}

func TestPreviewExpressionSelectorExists(t *testing.T) {
	matching := testPod("test", "matching", "web", "node-a", corev1.PodRunning)
	notMatching := testPod("test", "not-matching", "web", "node-a", corev1.PodRunning)
	notMatching.Labels = nil
	client := testClient("test", false, []runtime.Object{matching, notMatching}, testCRD("PodChaos", "podchaos"))
	result, err := client.Preview(context.Background(), PreviewInput{YAML: `
apiVersion: chaos-mesh.org/v1alpha1
kind: PodChaos
metadata:
  name: expression
  namespace: test
spec:
  mode: all
  selector:
    expressionSelectors:
    - key: app
      operator: Exists
`})
	if err != nil {
		t.Fatal(err)
	}
	if result.EligibleCount != 1 || result.EligiblePods[0].Name != "matching" {
		t.Fatalf("unexpected expression selector result: %#v", result)
	}
}

func TestPreviewRandomMaxPercentRange(t *testing.T) {
	pods := []runtime.Object{
		testPod("test", "a", "web", "node-a", corev1.PodRunning),
		testPod("test", "b", "web", "node-a", corev1.PodRunning),
		testPod("test", "c", "web", "node-a", corev1.PodRunning),
	}
	client := testClient("test", false, pods, testCRD("StressChaos", "stresschaos"))
	result, err := client.Preview(context.Background(), PreviewInput{YAML: `
apiVersion: chaos-mesh.org/v1alpha1
kind: StressChaos
metadata:
  name: stress
  namespace: test
spec:
  mode: random-max-percent
  value: "50"
  selector:
    labelSelectors:
      app: web
`})
	if err != nil {
		t.Fatal(err)
	}
	if result.Selection.Minimum != 0 || result.Selection.Maximum != 2 || result.Selection.Exact {
		t.Fatalf("unexpected selection range: %#v", result.Selection)
	}
}

func TestPreviewExplicitPodsOverridesOtherSelectors(t *testing.T) {
	pods := []runtime.Object{
		testPod("test", "selected", "db", "node-a", corev1.PodPending),
		testPod("test", "ignored", "web", "node-a", corev1.PodRunning),
	}
	client := testClient("test", false, pods, testCRD("PodChaos", "podchaos"))
	result, err := client.Preview(context.Background(), PreviewInput{YAML: `
apiVersion: chaos-mesh.org/v1alpha1
kind: PodChaos
metadata:
  name: explicit
  namespace: test
spec:
  mode: all
  selector:
    pods:
      test:
      - selected
    labelSelectors:
      app: web
`})
	if err != nil {
		t.Fatal(err)
	}
	if result.EligibleCount != 1 || result.EligiblePods[0].Name != "selected" {
		t.Fatalf("unexpected explicit pod result: %#v", result)
	}
	if len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "ignores") {
		t.Fatalf("missing override warning: %#v", result.Warnings)
	}
}

func TestPreviewUnsupportedSelectorLocation(t *testing.T) {
	client := testClient("test", false, nil, testCRD("EnvoyGatewayChaos", "envoygatewaychaos"))
	result, err := client.Preview(context.Background(), PreviewInput{YAML: `
apiVersion: chaos-mesh.org/v1alpha1
kind: EnvoyGatewayChaos
metadata:
  name: abort
  namespace: test
spec:
  target:
    namespace: test
    kind: HTTPRoute
    route: backend
  fault:
    abort:
      httpStatus: 503
      percentage: 100
`})
	if err != nil {
		t.Fatal(err)
	}
	if result.Supported || !strings.Contains(result.Reason, "spec.selector") {
		t.Fatalf("unexpected unsupported preview: %#v", result)
	}
}

func TestPreviewRejectsOutOfScopeSelector(t *testing.T) {
	client := testClient("test", false, nil, testCRD("PodChaos", "podchaos"))
	_, err := client.Preview(context.Background(), PreviewInput{YAML: `
apiVersion: chaos-mesh.org/v1alpha1
kind: PodChaos
metadata:
  name: kill
  namespace: test
spec:
  mode: all
  selector:
    namespaces:
    - other
`})
	if err == nil || !strings.Contains(err.Error(), "outside configured scope") {
		t.Fatalf("expected namespace scope error, got %v", err)
	}
}

func TestPreviewRejectsMultipleDocuments(t *testing.T) {
	client := testClient("test", false, nil, testCRD("PodChaos", "podchaos"))
	_, err := client.Preview(context.Background(), PreviewInput{YAML: `
apiVersion: chaos-mesh.org/v1alpha1
kind: PodChaos
---
apiVersion: chaos-mesh.org/v1alpha1
kind: PodChaos
`})
	if err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("expected document count error, got %v", err)
	}
}
