package chaos

import (
	"context"
	"encoding/json"
	"fmt"

	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/yaml"
)

func (c *Client) Generate(ctx context.Context, input GenerateInput) (GenerateResult, error) {
	ctx, cancel := c.requestContext(ctx)
	defer cancel()
	_, info, err := c.findKind(ctx, input.Kind)
	if err != nil {
		return GenerateResult{}, err
	}
	if input.APIVersion == "" {
		input.APIVersion = info.APIVersion
	}
	if input.APIVersion != info.APIVersion {
		return GenerateResult{}, fmt.Errorf("kind %s is served as %s, not %s", info.Kind, info.APIVersion, input.APIVersion)
	}
	if problems := validation.IsDNS1123Subdomain(input.Name); len(problems) > 0 {
		return GenerateResult{}, fmt.Errorf("invalid experiment name %q: %s", input.Name, problems[0])
	}
	metadata := map[string]any{"name": input.Name}
	if info.Scope == "Namespaced" {
		namespace, err := c.allowedNamespace(input.Namespace)
		if err != nil {
			return GenerateResult{}, err
		}
		if problems := validation.IsDNS1123Label(namespace); len(problems) > 0 {
			return GenerateResult{}, fmt.Errorf("invalid namespace %q: %s", namespace, problems[0])
		}
		metadata["namespace"] = namespace
	}
	if input.Spec == nil {
		return GenerateResult{}, fmt.Errorf("spec is required")
	}
	object := map[string]any{
		"apiVersion": input.APIVersion,
		"kind":       info.Kind,
		"metadata":   metadata,
		"spec":       input.Spec,
	}
	jsonData, err := json.Marshal(object)
	if err != nil {
		return GenerateResult{}, fmt.Errorf("encode experiment: %w", err)
	}
	if len(jsonData) > maxDocumentSize {
		return GenerateResult{}, fmt.Errorf("generated experiment exceeds the 1 MiB limit")
	}
	yamlData, err := yaml.JSONToYAML(jsonData)
	if err != nil {
		return GenerateResult{}, fmt.Errorf("render experiment YAML: %w", err)
	}
	return GenerateResult{
		YAML:     string(yamlData),
		Warnings: []string{"Generated only. The resource was not applied and admission webhooks were not invoked."},
	}, nil
}
