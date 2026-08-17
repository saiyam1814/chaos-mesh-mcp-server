package chaos

import (
	"context"
	"fmt"
	"sort"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var crdResource = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}

func (c *Client) Discover(ctx context.Context) (DiscoveryResult, error) {
	ctx, cancel := c.requestContext(ctx)
	defer cancel()
	crds, err := c.chaosCRDs(ctx)
	if err != nil {
		return DiscoveryResult{}, err
	}
	kinds := make([]KindInfo, 0, len(crds))
	for i := range crds {
		info, _, err := kindInfo(&crds[i])
		if err != nil {
			return DiscoveryResult{}, err
		}
		kinds = append(kinds, info)
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i].Kind < kinds[j].Kind })
	return DiscoveryResult{Kinds: kinds}, nil
}

func (c *Client) Schema(ctx context.Context, input SchemaInput) (SchemaResult, error) {
	ctx, cancel := c.requestContext(ctx)
	defer cancel()
	crd, info, err := c.findKind(ctx, input.Kind)
	if err != nil {
		return SchemaResult{}, err
	}
	_, version, err := kindInfo(crd)
	if err != nil {
		return SchemaResult{}, err
	}
	openAPI, found, err := unstructured.NestedMap(version, "schema", "openAPIV3Schema")
	if err != nil {
		return SchemaResult{}, fmt.Errorf("read %s schema: %w", info.Kind, err)
	}
	if !found {
		return SchemaResult{}, fmt.Errorf("installed CRD for %s has no OpenAPI schema", info.Kind)
	}
	spec, found, err := unstructured.NestedMap(openAPI, "properties", "spec")
	if err != nil {
		return SchemaResult{}, fmt.Errorf("read %s spec schema: %w", info.Kind, err)
	}
	if !found {
		return SchemaResult{}, fmt.Errorf("installed CRD for %s has no spec schema", info.Kind)
	}
	return SchemaResult{APIVersion: info.APIVersion, Kind: info.Kind, SpecSchema: spec}, nil
}

func (c *Client) chaosCRDs(ctx context.Context) ([]unstructured.Unstructured, error) {
	list, err := c.dynamic.Resource(crdResource).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list Chaos Mesh CRDs: %w", err)
	}
	result := make([]unstructured.Unstructured, 0, len(list.Items))
	for i := range list.Items {
		group, _, _ := unstructured.NestedString(list.Items[i].Object, "spec", "group")
		kind, _, _ := unstructured.NestedString(list.Items[i].Object, "spec", "names", "kind")
		if group == "chaos-mesh.org" && strings.HasSuffix(kind, "Chaos") {
			result = append(result, list.Items[i])
		}
	}
	return result, nil
}

func (c *Client) findKind(ctx context.Context, kind string) (*unstructured.Unstructured, KindInfo, error) {
	if kind == "" {
		return nil, KindInfo{}, fmt.Errorf("kind is required")
	}
	crds, err := c.chaosCRDs(ctx)
	if err != nil {
		return nil, KindInfo{}, err
	}
	for i := range crds {
		info, _, err := kindInfo(&crds[i])
		if err != nil {
			return nil, KindInfo{}, err
		}
		if strings.EqualFold(info.Kind, kind) {
			return &crds[i], info, nil
		}
	}
	return nil, KindInfo{}, fmt.Errorf("Chaos Mesh kind %q is not installed", kind)
}

func kindInfo(crd *unstructured.Unstructured) (KindInfo, map[string]any, error) {
	kind, found, err := unstructured.NestedString(crd.Object, "spec", "names", "kind")
	if err != nil || !found {
		return KindInfo{}, nil, fmt.Errorf("CRD %s has no kind", crd.GetName())
	}
	plural, _, _ := unstructured.NestedString(crd.Object, "spec", "names", "plural")
	scope, _, _ := unstructured.NestedString(crd.Object, "spec", "scope")
	group, _, _ := unstructured.NestedString(crd.Object, "spec", "group")
	versions, found, err := unstructured.NestedSlice(crd.Object, "spec", "versions")
	if err != nil || !found || len(versions) == 0 {
		return KindInfo{}, nil, fmt.Errorf("CRD %s has no versions", crd.GetName())
	}
	var selected map[string]any
	for _, value := range versions {
		version, ok := value.(map[string]any)
		if !ok {
			return KindInfo{}, nil, fmt.Errorf("CRD %s contains an invalid version", crd.GetName())
		}
		served, _, _ := unstructured.NestedBool(version, "served")
		storage, _, _ := unstructured.NestedBool(version, "storage")
		if served && (selected == nil || storage) {
			selected = version
		}
		if served && storage {
			break
		}
	}
	if selected == nil {
		return KindInfo{}, nil, fmt.Errorf("CRD %s has no served version", crd.GetName())
	}
	versionName, _, _ := unstructured.NestedString(selected, "name")
	description := ""
	if openAPI, ok, _ := unstructured.NestedMap(selected, "schema", "openAPIV3Schema"); ok {
		description, _, _ = unstructured.NestedString(openAPI, "description")
	}
	return KindInfo{APIVersion: group + "/" + versionName, Kind: kind, Plural: plural, Scope: scope, Description: description}, selected, nil
}
