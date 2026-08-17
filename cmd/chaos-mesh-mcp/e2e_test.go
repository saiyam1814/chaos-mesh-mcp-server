package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/saiyam1814/chaos-mesh-mcp-server/internal/chaos"
)

func TestStdioAgainstCluster(t *testing.T) {
	if os.Getenv("CHAOS_MESH_MCP_E2E") != "1" {
		t.Skip("set CHAOS_MESH_MCP_E2E=1 to run")
	}
	kubeconfig := os.Getenv("KUBECONFIG")
	if kubeconfig == "" {
		t.Fatal("KUBECONFIG is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "e2e", Version: "v0.1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: exec.Command("go", "run", ".", "--kubeconfig", kubeconfig, "--namespace", "chaos-mesh", "--all-namespaces")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	discovery, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "discover_chaos_kinds", Arguments: map[string]any{}})
	if err != nil || discovery.IsError {
		t.Fatalf("discovery failed: %v %#v", err, discovery)
	}
	discovered := decodeStructured[chaos.DiscoveryResult](t, discovery)
	foundPodChaos := false
	for _, kind := range discovered.Kinds {
		if kind.Kind == "Workflow" {
			t.Fatal("discovery returned a non-experiment CRD")
		}
		foundPodChaos = foundPodChaos || kind.Kind == "PodChaos"
	}
	if !foundPodChaos {
		t.Fatal("PodChaos was not discovered")
	}
	schemaResult, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_chaos_schema", Arguments: chaos.SchemaInput{Kind: "PodChaos"}})
	if err != nil || schemaResult.IsError {
		t.Fatalf("schema lookup failed: %v %#v", err, schemaResult)
	}
	generatedResult, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "generate_chaos_yaml", Arguments: chaos.GenerateInput{
		Kind:      "PodChaos",
		Name:      "preview-only",
		Namespace: "chaos-mesh",
		Spec: map[string]any{
			"action": "pod-kill",
			"mode":   "all",
			"selector": map[string]any{
				"namespaces":     []any{"default"},
				"labelSelectors": map[string]any{"app": "backend"},
			},
		},
	}})
	if err != nil || generatedResult.IsError {
		t.Fatalf("YAML generation failed: %v %#v", err, generatedResult)
	}
	generated := decodeStructured[chaos.GenerateResult](t, generatedResult)
	preview, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "preview_chaos_targets", Arguments: chaos.PreviewInput{YAML: generated.YAML}})
	if err != nil || preview.IsError {
		t.Fatalf("preview failed: %v %#v", err, preview)
	}
	result := decodeStructured[chaos.PreviewResult](t, preview)
	if !result.Supported || result.EligibleCount == 0 {
		t.Fatalf("unexpected live preview: %#v", result)
	}
}

func decodeStructured[T any](t *testing.T, result *mcp.CallToolResult) T {
	t.Helper()
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var output T
	if err := json.Unmarshal(data, &output); err != nil {
		t.Fatal(err)
	}
	return output
}
