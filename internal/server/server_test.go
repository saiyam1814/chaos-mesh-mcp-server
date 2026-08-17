package server

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/saiyam1814/chaos-mesh-mcp-server/internal/chaos"
)

type fakeBackend struct{}

func (fakeBackend) Discover(context.Context) (chaos.DiscoveryResult, error) {
	return chaos.DiscoveryResult{Kinds: []chaos.KindInfo{{APIVersion: "chaos-mesh.org/v1alpha1", Kind: "PodChaos"}}}, nil
}

func (fakeBackend) Schema(context.Context, chaos.SchemaInput) (chaos.SchemaResult, error) {
	return chaos.SchemaResult{}, nil
}

func (fakeBackend) Generate(context.Context, chaos.GenerateInput) (chaos.GenerateResult, error) {
	return chaos.GenerateResult{}, nil
}

func (fakeBackend) Preview(context.Context, chaos.PreviewInput) (chaos.PreviewResult, error) {
	return chaos.PreviewResult{}, nil
}

func TestToolsAreReadOnly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	errCh := make(chan error, 1)
	go func() { errCh <- New(fakeBackend{}).Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0.1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != 4 {
		t.Fatalf("expected four tools, got %d", len(result.Tools))
	}
	for _, tool := range result.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint || tool.Annotations.DestructiveHint == nil || *tool.Annotations.DestructiveHint {
			t.Fatalf("tool %s is not marked read-only: %#v", tool.Name, tool.Annotations)
		}
	}
	called, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "discover_chaos_kinds", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if called.IsError {
		t.Fatalf("discovery tool returned an error: %#v", called.Content)
	}
	cancel()
	<-errCh
}
