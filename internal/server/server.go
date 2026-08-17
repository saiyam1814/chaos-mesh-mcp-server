package server

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/saiyam1814/chaos-mesh-mcp-server/internal/chaos"
)

type EmptyInput struct{}

func New(backend chaos.Backend) *mcp.Server {
	result := mcp.NewServer(&mcp.Implementation{Name: "chaos-mesh-mcp", Version: "v0.1.0"}, nil)
	mcp.AddTool(result, &mcp.Tool{
		Name:        "discover_chaos_kinds",
		Description: "List Chaos Mesh kinds installed in the connected Kubernetes cluster. This performs discovery only and never changes cluster resources.",
		Annotations: readOnlyAnnotations("Discover Chaos Kinds"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ EmptyInput) (*mcp.CallToolResult, chaos.DiscoveryResult, error) {
		output, err := backend.Discover(ctx)
		return nil, output, err
	})
	mcp.AddTool(result, &mcp.Tool{
		Name:        "get_chaos_schema",
		Description: "Read the installed OpenAPI schema for one Chaos Mesh experiment spec. This never changes cluster resources.",
		Annotations: readOnlyAnnotations("Get Chaos Schema"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input chaos.SchemaInput) (*mcp.CallToolResult, chaos.SchemaResult, error) {
		output, err := backend.Schema(ctx, input)
		return nil, output, err
	})
	mcp.AddTool(result, &mcp.Tool{
		Name:        "preview_chaos_targets",
		Description: "Resolve the eligible pods and affected-count range for one proposed Chaos Mesh YAML document. Randomized modes report candidates, not predicted pod identities. This never creates the experiment.",
		Annotations: readOnlyAnnotations("Preview Chaos Targets"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input chaos.PreviewInput) (*mcp.CallToolResult, chaos.PreviewResult, error) {
		output, err := backend.Preview(ctx, input)
		return nil, output, err
	})
	mcp.AddTool(result, &mcp.Tool{
		Name:        "generate_chaos_yaml",
		Description: "Generate one Chaos Mesh YAML document from a kind, name, namespace, and spec. The document is returned for review and is never applied.",
		Annotations: readOnlyAnnotations("Generate Chaos YAML"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input chaos.GenerateInput) (*mcp.CallToolResult, chaos.GenerateResult, error) {
		output, err := backend.Generate(ctx, input)
		return nil, output, err
	})
	return result
}

func readOnlyAnnotations(title string) *mcp.ToolAnnotations {
	openWorld := true
	destructive := false
	return &mcp.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    true,
		DestructiveHint: &destructive,
		IdempotentHint:  true,
		OpenWorldHint:   &openWorld,
	}
}
