# Chaos Mesh MCP Server

A read-only Model Context Protocol server for discovering Chaos Mesh experiment types, inspecting their schemas, previewing Pod targets, and generating experiment YAML without applying it to a Kubernetes cluster.

> Status: experimental prototype. Review generated YAML before applying it with another tool.

## Capabilities

The server exposes four MCP tools over stdio:

| Tool | Purpose |
| --- | --- |
| `discover_chaos_kinds` | Lists Chaos Mesh experiment CRDs installed in the connected cluster. |
| `get_chaos_schema` | Returns the installed OpenAPI schema for one experiment kind. |
| `generate_chaos_yaml` | Generates one Chaos Mesh YAML document from a kind, name, namespace, and spec. |
| `preview_chaos_targets` | Resolves eligible Pods and reports the affected count or range for a proposed experiment. |

A typical workflow is:

1. Discover the experiment kinds installed in the cluster.
2. Read the schema for the selected kind.
3. Generate an experiment YAML document.
4. Preview its eligible Pods and blast-radius count.
5. Review the YAML and apply it manually outside this server.

## Read-only safety model

The server intentionally has no Kubernetes create, update, patch, delete, or apply operation.

- Kubernetes access is limited to `get` and `list` operations for CRDs, Pods, and Nodes.
- Target previews are limited to the configured namespace by default.
- Cross-namespace previews require the explicit `--all-namespaces` flag.
- Generated YAML is returned to the MCP client and is never submitted to Kubernetes.
- Admission webhooks are not invoked during YAML generation.
- Random selector modes return candidates and a count range. They do not claim to predict the exact Pods Chaos Mesh will choose.
- YAML input is limited to one document and 1 MiB.

The provided RBAC manifest reflects the required read-only permissions.

## Requirements

- Go 1.25 or newer
- Access to a Kubernetes cluster
- Chaos Mesh CRDs installed in that cluster
- A kubeconfig identity with permission to read:
  - `customresourcedefinitions.apiextensions.k8s.io`
  - Pods
  - Nodes when using node selectors

## Build

```bash
git clone https://github.com/saiyam1814/chaos-mesh-mcp-server.git
cd chaos-mesh-mcp-server
make build
```

The binary is created at `bin/chaos-mesh-mcp`.

You can also install it with Go:

```bash
go install github.com/saiyam1814/chaos-mesh-mcp-server/cmd/chaos-mesh-mcp@latest
```

## Run

Use the current kubeconfig context and namespace:

```bash
./bin/chaos-mesh-mcp
```

Use an explicit kubeconfig and namespace:

```bash
./bin/chaos-mesh-mcp \
  --kubeconfig /absolute/path/to/kubeconfig \
  --context kind-chaos-mesh \
  --namespace chaos-mesh
```

Allow previews across namespaces:

```bash
./bin/chaos-mesh-mcp \
  --kubeconfig /absolute/path/to/kubeconfig \
  --namespace chaos-mesh \
  --all-namespaces
```

The process communicates using MCP over stdin and stdout. It is normally started by an MCP client rather than run interactively.

### Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--kubeconfig` | Standard kubeconfig or in-cluster config | Path to a kubeconfig file. |
| `--context` | Current context | Kubeconfig context override. |
| `--namespace` | Current context namespace | Namespace available to generated experiments and target previews. |
| `--all-namespaces` | `false` | Permits read-only target previews across namespaces. |
| `--timeout` | `30s` | Maximum duration for each Kubernetes-backed MCP tool call. |

## Connect from Devin CLI

Build the server first, then register its absolute binary path:

```bash
devin mcp add chaos-mesh -- \
  /absolute/path/to/chaos-mesh-mcp-server/bin/chaos-mesh-mcp \
  --kubeconfig /absolute/path/to/kubeconfig \
  --namespace chaos-mesh
```

By default, Devin CLI stores this as a local configuration in `.devin/mcp_config.local.json`.

Verify the registration:

```bash
devin mcp get chaos-mesh
devin mcp list
```

The equivalent local configuration in `.devin/mcp_config.local.json` is:

```json
{
  "mcpServers": {
    "chaos-mesh": {
      "command": "/absolute/path/to/chaos-mesh-mcp-server/bin/chaos-mesh-mcp",
      "args": [
        "--kubeconfig",
        "/absolute/path/to/kubeconfig",
        "--namespace",
        "chaos-mesh"
      ]
    }
  }
}
```

Use `.devin/mcp_config.json` only when the command and arguments are portable across the team. Do not commit kubeconfig credentials or tokens.

## Connect from another stdio MCP client

Use the same command and argument structure supported by your client:

```json
{
  "mcpServers": {
    "chaos-mesh": {
      "command": "/absolute/path/to/chaos-mesh-mcp-server/bin/chaos-mesh-mcp",
      "args": [
        "--kubeconfig",
        "/absolute/path/to/kubeconfig",
        "--namespace",
        "chaos-mesh"
      ]
    }
  }
}
```

Use absolute paths because MCP clients usually launch stdio servers without shell path expansion.

## Example prompts

After connecting the server, try prompts such as:

```text
Discover the Chaos Mesh experiment kinds installed in this cluster.
```

```text
Get the schema for PodChaos, then generate YAML that kills one Pod with label app=api in namespace staging. Do not apply it.
```

```text
Preview the eligible Pods and blast radius for this Chaos Mesh YAML. Explain any randomized selection behavior.
```

The generated PodChaos can then be passed back to `preview_chaos_targets`:

```yaml
apiVersion: chaos-mesh.org/v1alpha1
kind: PodChaos
metadata:
  name: kill-one-api-pod
  namespace: staging
spec:
  action: pod-kill
  mode: one
  selector:
    namespaces:
      - staging
    labelSelectors:
      app: api
```

## Preview semantics

Pod previews support the selector fields used by Chaos Mesh:

- `namespaces`
- `labelSelectors`
- `expressionSelectors`
- `fieldSelectors`
- `annotationSelectors`
- `nodes`
- `nodeSelectors`
- `podPhaseSelectors`
- explicit `pods`

The affected count follows Chaos Mesh selector modes:

| Mode | Preview result |
| --- | --- |
| `all` | All eligible Pods. |
| `one` | Exactly one Pod when at least one is eligible. |
| `fixed` | The requested count, capped at the eligible count. |
| `fixed-percent` | `ceil(eligible * percentage / 100)`. |
| `random-max-percent` | A range from zero to `ceil(eligible * percentage / 100)`. |

For every mode except `all`, Pod identities are selected during Chaos Mesh reconciliation. The preview therefore reports eligible candidates rather than promising exact Pod identities.

## In-cluster RBAC

The included manifest creates a ServiceAccount, ClusterRole, and ClusterRoleBinding with read-only permissions:

```bash
kubectl apply -f deploy/rbac.yaml
```

The manifest expects the `chaos-mesh` namespace to exist. It grants only `get` and `list` for CRDs, Pods, and Nodes. It does not deploy the MCP server itself.

For local execution, the server uses the permissions of the selected kubeconfig identity instead.

## Development

Run unit tests and static checks:

```bash
make check
```

Build the binary:

```bash
make build
```

Run race detection:

```bash
go test -race ./internal/...
```

Run the opt-in stdio integration test against a real cluster:

```bash
KUBECONFIG=/absolute/path/to/kubeconfig \
CHAOS_MESH_MCP_E2E=1 \
go test ./cmd/chaos-mesh-mcp -run TestStdioAgainstCluster -v
```

The integration fixture expects Chaos Mesh CRDs and at least one Pod in the `default` namespace with label `app=backend`. The test performs discovery, schema lookup, YAML generation, and target preview. It does not create or mutate Kubernetes resources.

## Current limitations

- Pod target preview currently expects the primary selector at `spec.selector`.
- Chaos kinds without a Pod selector return an unsupported-preview result instead of guessing targets.
- Workflow and Schedule resources are not returned as experiment kinds.
- YAML generation checks the installed kind and basic object structure, but does not invoke Kubernetes admission validation.
- The server supports stdio transport only.
