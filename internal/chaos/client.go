package chaos

import (
	"context"
	"fmt"
	"os"
	"time"

	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

type Client struct {
	kube          kubernetes.Interface
	dynamic       dynamic.Interface
	namespace     string
	allNamespaces bool
	timeout       time.Duration
}

func New(opts Options) (*Client, error) {
	config, namespace, err := loadConfig(opts)
	if err != nil {
		return nil, err
	}
	config.UserAgent = "chaos-mesh-mcp-server/0.1.0"
	kube, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("create Kubernetes client: %w", err)
	}
	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("create dynamic Kubernetes client: %w", err)
	}
	client := NewWithClients(kube, dynamicClient, namespace, opts.AllNamespaces)
	if opts.Timeout > 0 {
		client.timeout = opts.Timeout
	}
	return client, nil
}

func NewWithClients(kube kubernetes.Interface, dynamicClient dynamic.Interface, namespace string, allNamespaces bool) *Client {
	if namespace == "" {
		namespace = "default"
	}
	return &Client{kube: kube, dynamic: dynamicClient, namespace: namespace, allNamespaces: allNamespaces, timeout: 30 * time.Second}
}

func (c *Client) requestContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, c.timeout)
}

func loadConfig(opts Options) (*rest.Config, string, error) {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	if opts.Kubeconfig != "" {
		rules.ExplicitPath = opts.Kubeconfig
	}
	overrides := &clientcmd.ConfigOverrides{CurrentContext: opts.Context}
	overrides.Context.Namespace = opts.Namespace
	deferred := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides)
	config, err := deferred.ClientConfig()
	if err == nil {
		namespace, _, namespaceErr := deferred.Namespace()
		if namespaceErr != nil {
			return nil, "", fmt.Errorf("resolve Kubernetes namespace: %w", namespaceErr)
		}
		if namespace == "" {
			namespace = "default"
		}
		return config, namespace, nil
	}
	if opts.Kubeconfig != "" || opts.Context != "" {
		return nil, "", fmt.Errorf("load kubeconfig: %w", err)
	}
	config, inClusterErr := rest.InClusterConfig()
	if inClusterErr != nil {
		return nil, "", fmt.Errorf("load kubeconfig: %v; load in-cluster config: %w", err, inClusterErr)
	}
	namespace := opts.Namespace
	if namespace == "" {
		namespace = os.Getenv("POD_NAMESPACE")
	}
	if namespace == "" {
		namespace = "default"
	}
	return config, namespace, nil
}

func (c *Client) allowedNamespace(namespace string) (string, error) {
	if namespace == "" {
		namespace = c.namespace
	}
	if c.allNamespaces || namespace == c.namespace {
		return namespace, nil
	}
	return "", fmt.Errorf("namespace %q is outside configured scope %q", namespace, c.namespace)
}
