package chaos

import (
	"context"
	"time"
)

const maxDocumentSize = 1 << 20

type Options struct {
	Kubeconfig    string
	Context       string
	Namespace     string
	AllNamespaces bool
	Timeout       time.Duration
}

type KindInfo struct {
	APIVersion  string `json:"apiVersion"`
	Kind        string `json:"kind"`
	Plural      string `json:"plural"`
	Scope       string `json:"scope"`
	Description string `json:"description,omitempty"`
}

type DiscoveryResult struct {
	Kinds []KindInfo `json:"kinds"`
}

type SchemaInput struct {
	Kind string `json:"kind" jsonschema:"Chaos Mesh kind, for example PodChaos"`
}

type SchemaResult struct {
	APIVersion string         `json:"apiVersion"`
	Kind       string         `json:"kind"`
	SpecSchema map[string]any `json:"specSchema"`
}

type GenerateInput struct {
	APIVersion string         `json:"apiVersion,omitempty" jsonschema:"API version; defaults to the installed version"`
	Kind       string         `json:"kind" jsonschema:"installed Chaos Mesh kind"`
	Name       string         `json:"name" jsonschema:"experiment name"`
	Namespace  string         `json:"namespace,omitempty" jsonschema:"experiment namespace; defaults to the configured namespace"`
	Spec       map[string]any `json:"spec" jsonschema:"Chaos Mesh experiment spec matching the installed CRD schema"`
}

type GenerateResult struct {
	YAML     string   `json:"yaml"`
	Warnings []string `json:"warnings,omitempty"`
}

type PreviewInput struct {
	YAML string `json:"yaml" jsonschema:"one Chaos Mesh experiment encoded as YAML or JSON"`
}

type PodTarget struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Node      string `json:"node,omitempty"`
	Phase     string `json:"phase,omitempty"`
}

type SelectionRange struct {
	Minimum int  `json:"minimum"`
	Maximum int  `json:"maximum"`
	Exact   bool `json:"exact"`
}

type PreviewResult struct {
	APIVersion    string         `json:"apiVersion"`
	Kind          string         `json:"kind"`
	Namespace     string         `json:"namespace"`
	Supported     bool           `json:"supported"`
	Reason        string         `json:"reason,omitempty"`
	Mode          string         `json:"mode,omitempty"`
	Value         string         `json:"value,omitempty"`
	EligibleCount int            `json:"eligibleCount"`
	Selection     SelectionRange `json:"selection"`
	EligiblePods  []PodTarget    `json:"eligiblePods,omitempty"`
	Warnings      []string       `json:"warnings,omitempty"`
}

type Backend interface {
	Discover(context.Context) (DiscoveryResult, error)
	Schema(context.Context, SchemaInput) (SchemaResult, error)
	Generate(context.Context, GenerateInput) (GenerateResult, error)
	Preview(context.Context, PreviewInput) (PreviewResult, error)
}
