package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/saiyam1814/chaos-mesh-mcp-server/internal/chaos"
	mcpserver "github.com/saiyam1814/chaos-mesh-mcp-server/internal/server"
)

func main() {
	var opts chaos.Options
	flag.StringVar(&opts.Kubeconfig, "kubeconfig", "", "path to kubeconfig; defaults to KUBECONFIG, the standard user config, or in-cluster config")
	flag.StringVar(&opts.Context, "context", "", "kubeconfig context override")
	flag.StringVar(&opts.Namespace, "namespace", "", "namespace scope; defaults to the current context namespace")
	flag.BoolVar(&opts.AllNamespaces, "all-namespaces", false, "allow read-only target previews across namespaces")
	flag.DurationVar(&opts.Timeout, "timeout", 30*time.Second, "maximum duration for each Kubernetes-backed tool call")
	flag.Parse()

	backend, err := chaos.New(opts)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := mcpserver.New(backend).Run(ctx, &mcp.StdioTransport{}); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}
