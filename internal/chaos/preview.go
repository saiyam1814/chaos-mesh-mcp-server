package chaos

import (
	"context"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/labels"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
)

func (c *Client) Preview(ctx context.Context, input PreviewInput) (PreviewResult, error) {
	ctx, cancel := c.requestContext(ctx)
	defer cancel()
	object, err := decodeExperiment(input.YAML)
	if err != nil {
		return PreviewResult{}, err
	}
	_, info, err := c.findKind(ctx, object.GetKind())
	if err != nil {
		return PreviewResult{}, err
	}
	if object.GetAPIVersion() != info.APIVersion {
		return PreviewResult{}, fmt.Errorf("kind %s is served as %s, not %s", info.Kind, info.APIVersion, object.GetAPIVersion())
	}
	namespace, err := c.allowedNamespace(object.GetNamespace())
	if err != nil {
		return PreviewResult{}, err
	}
	result := PreviewResult{
		APIVersion: object.GetAPIVersion(),
		Kind:       info.Kind,
		Namespace:  namespace,
		Selection:  SelectionRange{Exact: true},
	}
	selector, found, err := unstructured.NestedMap(object.Object, "spec", "selector")
	if err != nil {
		return PreviewResult{}, fmt.Errorf("read spec.selector: %w", err)
	}
	if !found {
		result.Reason = "This kind does not expose the pod selector at spec.selector."
		return result, nil
	}
	mode, found, err := unstructured.NestedString(object.Object, "spec", "mode")
	if err != nil || !found || mode == "" {
		return PreviewResult{}, fmt.Errorf("spec.mode is required for pod target preview")
	}
	value, _, err := unstructured.NestedString(object.Object, "spec", "value")
	if err != nil {
		return PreviewResult{}, fmt.Errorf("read spec.value: %w", err)
	}
	pods, warnings, err := c.selectPods(ctx, selector, namespace)
	if err != nil {
		return PreviewResult{}, err
	}
	selection, err := selectionRange(mode, value, len(pods))
	if err != nil {
		return PreviewResult{}, err
	}
	result.Supported = true
	result.Mode = mode
	result.Value = value
	result.EligibleCount = len(pods)
	result.Selection = selection
	result.Warnings = warnings
	if len(pods) == 0 {
		result.Warnings = append(result.Warnings, "No pods currently match this selector. Chaos Mesh would not be able to inject the experiment.")
	} else if mode != "all" {
		result.Warnings = append(result.Warnings, "Eligible pods are candidates. Chaos Mesh chooses pod identities during reconciliation, so this preview does not predict the exact pods.")
	}
	for i := range pods {
		result.EligiblePods = append(result.EligiblePods, PodTarget{
			Namespace: pods[i].Namespace,
			Name:      pods[i].Name,
			Node:      pods[i].Spec.NodeName,
			Phase:     string(pods[i].Status.Phase),
		})
	}
	return result, nil
}

func decodeExperiment(data string) (*unstructured.Unstructured, error) {
	if strings.TrimSpace(data) == "" {
		return nil, fmt.Errorf("yaml is required")
	}
	if len(data) > maxDocumentSize {
		return nil, fmt.Errorf("yaml exceeds the 1 MiB limit")
	}
	decoder := utilyaml.NewYAMLOrJSONDecoder(strings.NewReader(data), 4096)
	object := map[string]any{}
	if err := decoder.Decode(&object); err != nil {
		return nil, fmt.Errorf("decode experiment YAML: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return nil, fmt.Errorf("decode trailing YAML: %w", err)
		}
		return nil, fmt.Errorf("exactly one YAML document is supported")
	}
	result := &unstructured.Unstructured{Object: object}
	if result.GetAPIVersion() == "" || result.GetKind() == "" {
		return nil, fmt.Errorf("apiVersion and kind are required")
	}
	return result, nil
}

func (c *Client) selectPods(ctx context.Context, selector map[string]any, experimentNamespace string) ([]corev1.Pod, []string, error) {
	explicit, found, err := unstructured.NestedMap(selector, "pods")
	if err != nil {
		return nil, nil, fmt.Errorf("read selector.pods: %w", err)
	}
	if found && len(explicit) > 0 {
		pods, err := c.selectExplicitPods(ctx, explicit)
		return pods, []string{"selector.pods is set, so Chaos Mesh ignores the other selector fields."}, err
	}
	namespaces, found, err := unstructured.NestedStringSlice(selector, "namespaces")
	if err != nil {
		return nil, nil, fmt.Errorf("read selector.namespaces: %w", err)
	}
	if !found || len(namespaces) == 0 {
		namespaces = []string{experimentNamespace}
	}
	labelSelector, err := podLabelSelector(selector)
	if err != nil {
		return nil, nil, err
	}
	fieldSelectors, _, err := unstructured.NestedStringMap(selector, "fieldSelectors")
	if err != nil {
		return nil, nil, fmt.Errorf("read selector.fieldSelectors: %w", err)
	}
	annotationSelectors, _, err := unstructured.NestedStringMap(selector, "annotationSelectors")
	if err != nil {
		return nil, nil, fmt.Errorf("read selector.annotationSelectors: %w", err)
	}
	nodeNames, nodeFilter, err := c.selectedNodes(ctx, selector)
	if err != nil {
		return nil, nil, err
	}
	phases, _, err := unstructured.NestedStringSlice(selector, "podPhaseSelectors")
	if err != nil {
		return nil, nil, fmt.Errorf("read selector.podPhaseSelectors: %w", err)
	}
	phaseSet := make(map[string]struct{}, len(phases))
	for _, phase := range phases {
		phaseSet[phase] = struct{}{}
	}
	options := metav1.ListOptions{LabelSelector: labelSelector.String(), FieldSelector: fields.SelectorFromSet(fieldSelectors).String()}
	var result []corev1.Pod
	for _, namespace := range namespaces {
		namespace, err = c.allowedNamespace(namespace)
		if err != nil {
			return nil, nil, err
		}
		list, err := c.kube.CoreV1().Pods(namespace).List(ctx, options)
		if err != nil {
			return nil, nil, fmt.Errorf("list pods in namespace %s: %w", namespace, err)
		}
		for i := range list.Items {
			pod := list.Items[i]
			if !annotationsMatch(pod.Annotations, annotationSelectors) {
				continue
			}
			if nodeFilter {
				if _, ok := nodeNames[pod.Spec.NodeName]; !ok {
					continue
				}
			}
			if len(phaseSet) > 0 {
				if _, ok := phaseSet[string(pod.Status.Phase)]; !ok {
					continue
				}
			}
			result = append(result, pod)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Namespace == result[j].Namespace {
			return result[i].Name < result[j].Name
		}
		return result[i].Namespace < result[j].Namespace
	})
	return result, nil, nil
}

func (c *Client) selectExplicitPods(ctx context.Context, configured map[string]any) ([]corev1.Pod, error) {
	var result []corev1.Pod
	for namespace, value := range configured {
		namespace, err := c.allowedNamespace(namespace)
		if err != nil {
			return nil, err
		}
		names, ok := value.([]any)
		if !ok {
			return nil, fmt.Errorf("selector.pods.%s must be an array", namespace)
		}
		for _, value := range names {
			name, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("selector.pods.%s contains a non-string name", namespace)
			}
			pod, err := c.kube.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
			if apierrors.IsNotFound(err) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("get pod %s/%s: %w", namespace, name, err)
			}
			result = append(result, *pod)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Namespace == result[j].Namespace {
			return result[i].Name < result[j].Name
		}
		return result[i].Namespace < result[j].Namespace
	})
	return result, nil
}

func podLabelSelector(selector map[string]any) (labels.Selector, error) {
	matchLabels, _, err := unstructured.NestedStringMap(selector, "labelSelectors")
	if err != nil {
		return nil, fmt.Errorf("read selector.labelSelectors: %w", err)
	}
	spec := metav1.LabelSelector{MatchLabels: matchLabels}
	expressions, found, err := unstructured.NestedSlice(selector, "expressionSelectors")
	if err != nil {
		return nil, fmt.Errorf("read selector.expressionSelectors: %w", err)
	}
	if found {
		for index, value := range expressions {
			expression, ok := value.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("selector.expressionSelectors[%d] must be an object", index)
			}
			key, _, _ := unstructured.NestedString(expression, "key")
			operator, _, _ := unstructured.NestedString(expression, "operator")
			values, _, err := unstructured.NestedStringSlice(expression, "values")
			if err != nil {
				return nil, fmt.Errorf("read selector.expressionSelectors[%d].values: %w", index, err)
			}
			spec.MatchExpressions = append(spec.MatchExpressions, metav1.LabelSelectorRequirement{Key: key, Operator: metav1.LabelSelectorOperator(operator), Values: values})
		}
	}
	result, err := metav1.LabelSelectorAsSelector(&spec)
	if err != nil {
		return nil, fmt.Errorf("build pod label selector: %w", err)
	}
	return result, nil
}

func (c *Client) selectedNodes(ctx context.Context, selector map[string]any) (map[string]struct{}, bool, error) {
	names, _, err := unstructured.NestedStringSlice(selector, "nodes")
	if err != nil {
		return nil, false, fmt.Errorf("read selector.nodes: %w", err)
	}
	nodeSelectors, _, err := unstructured.NestedStringMap(selector, "nodeSelectors")
	if err != nil {
		return nil, false, fmt.Errorf("read selector.nodeSelectors: %w", err)
	}
	if len(names) == 0 && len(nodeSelectors) == 0 {
		return nil, false, nil
	}
	result := make(map[string]struct{})
	for _, name := range names {
		node, err := c.kube.CoreV1().Nodes().Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return nil, false, fmt.Errorf("get node %s: %w", name, err)
		}
		result[node.Name] = struct{}{}
	}
	if len(nodeSelectors) > 0 {
		nodes, err := c.kube.CoreV1().Nodes().List(ctx, metav1.ListOptions{LabelSelector: labels.SelectorFromSet(nodeSelectors).String()})
		if err != nil {
			return nil, false, fmt.Errorf("list selected nodes: %w", err)
		}
		for i := range nodes.Items {
			result[nodes.Items[i].Name] = struct{}{}
		}
	}
	return result, true, nil
}

func annotationsMatch(actual, expected map[string]string) bool {
	for key, value := range expected {
		if actual[key] != value {
			return false
		}
	}
	return true
}

func selectionRange(mode, value string, count int) (SelectionRange, error) {
	switch mode {
	case "all":
		return SelectionRange{Minimum: count, Maximum: count, Exact: true}, nil
	case "one":
		selected := 0
		if count > 0 {
			selected = 1
		}
		return SelectionRange{Minimum: selected, Maximum: selected, Exact: true}, nil
	case "fixed":
		selected, err := strconv.Atoi(value)
		if err != nil || selected <= 0 {
			return SelectionRange{}, fmt.Errorf("spec.value must be a positive integer for fixed mode")
		}
		if selected > count {
			selected = count
		}
		return SelectionRange{Minimum: selected, Maximum: selected, Exact: true}, nil
	case "fixed-percent", "random-max-percent":
		percentage, err := strconv.Atoi(value)
		if err != nil || percentage <= 0 || percentage > 100 {
			return SelectionRange{}, fmt.Errorf("spec.value must be an integer in (0, 100] for %s mode", mode)
		}
		maximum := int(math.Ceil(float64(count) * float64(percentage) / 100))
		if mode == "fixed-percent" {
			return SelectionRange{Minimum: maximum, Maximum: maximum, Exact: true}, nil
		}
		return SelectionRange{Minimum: 0, Maximum: maximum, Exact: false}, nil
	default:
		return SelectionRange{}, fmt.Errorf("unsupported selector mode %q", mode)
	}
}
