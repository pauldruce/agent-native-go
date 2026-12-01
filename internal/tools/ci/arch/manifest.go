package arch

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const defaultManifestPath = "docs/arch.yaml"

// Manifest is the C4 L1/L2 architecture and documentation manifest.
type Manifest struct {
	System              SystemInfo             `yaml:"system" json:"system"`
	Diagrams            DiagramConfig          `yaml:"diagrams" json:"diagrams"`
	Docs                DocsConfig             `yaml:"docs,omitempty" json:"docs,omitzero"`
	ExternalIOAllowlist []ExternalIOAllowEntry `yaml:"external_io_allowlist,omitempty" json:"external_io_allowlist,omitempty"`
	Actors              []Actor                `yaml:"actors" json:"actors"`
	Systems             []ExtSystem            `yaml:"systems" json:"systems"`
	Containers          []Container            `yaml:"containers" json:"containers"`
}

type SystemInfo struct {
	ID          string `yaml:"id" json:"id"`
	Name        string `yaml:"name" json:"name"`
	Description string `yaml:"description" json:"description"`
	Doc         string `yaml:"doc" json:"doc"`
}

type DiagramConfig struct {
	Dir        string `yaml:"dir" json:"dir"`
	Context    string `yaml:"context" json:"context"`
	Containers string `yaml:"containers" json:"containers"`
}

type DocsConfig struct {
	RootAllowlist []string `yaml:"root_allowlist,omitempty" json:"root_allowlist,omitempty"`
}

type ExternalIOAllowEntry struct {
	Package string `yaml:"package" json:"package"`
	Reason  string `yaml:"reason" json:"reason"`
}

type Edge struct {
	Target string `yaml:"target" json:"target"`
	Label  string `yaml:"label" json:"label"`
}

type Actor struct {
	ID           string `yaml:"id" json:"id"`
	Name         string `yaml:"name" json:"name"`
	Description  string `yaml:"description" json:"description"`
	ContextLabel string `yaml:"context_label,omitempty" json:"context_label,omitempty"`
	Uses         []Edge `yaml:"uses,omitempty" json:"uses,omitempty"`
}

type ExtSystem struct {
	ID          string   `yaml:"id" json:"id"`
	Name        string   `yaml:"name" json:"name"`
	Technology  string   `yaml:"technology,omitempty" json:"technology,omitempty"`
	Description string   `yaml:"description" json:"description"`
	Doc         string   `yaml:"doc" json:"doc"`
	Adaptors    []string `yaml:"adaptors" json:"adaptors"`
}

type Container struct {
	ID          string   `yaml:"id" json:"id"`
	Name        string   `yaml:"name" json:"name"`
	Technology  string   `yaml:"technology,omitempty" json:"technology,omitempty"`
	Role        string   `yaml:"role,omitempty" json:"role,omitempty"`
	Description string   `yaml:"description" json:"description"`
	Entrypoint  string   `yaml:"entrypoint" json:"entrypoint"`
	Doc         string   `yaml:"doc" json:"doc"`
	SystemTests []string `yaml:"system_tests,omitempty" json:"system_tests,omitempty"`
	Uses        []Edge   `yaml:"uses,omitempty" json:"uses,omitempty"`
}

// Diagnostic represents a structured `arch check` verification finding.
type Diagnostic struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Subject  string `json:"subject"`
	Message  string `json:"message"`
	FixHint  string `json:"fix_hint"`
}

// CheckReport is the structured output of `arch check --json`.
type CheckReport struct {
	OK          bool         `json:"ok"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

// PackageSnapshot holds live AST-derived details for a Go package.
type PackageSnapshot struct {
	ImportPath      string   `json:"import_path"`
	RelPath         string   `json:"rel_path"`
	PackageName     string   `json:"package_name"`
	GoFiles         []string `json:"go_files,omitempty"`
	InternalImports []string `json:"internal_imports,omitempty"`
	ImportedBy      []string `json:"imported_by,omitempty"`
	TestFiles       []string `json:"test_files,omitempty"`
}

// MapReport is the structured output of `arch map`.
type MapReport struct {
	Module     string             `json:"module"`
	System     SystemInfo         `json:"system"`
	Actors     []Actor            `json:"actors"`
	Systems    []ExtSystem        `json:"systems"`
	Containers []ContainerSummary `json:"containers"`
}

type ContainerSummary struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Role         string   `json:"role,omitempty"`
	Description  string   `json:"description"`
	Entrypoint   string   `json:"entrypoint"`
	Doc          string   `json:"doc"`
	PackageCount int      `json:"package_count"`
	SystemTests  []string `json:"system_tests,omitempty"`
}

// InspectReport is the structured output of `arch inspect <target>`.
type InspectReport struct {
	Kind          string            `json:"kind"` // "container", "system", or "package"
	Target        string            `json:"target"`
	Name          string            `json:"name"`
	Description   string            `json:"description,omitempty"`
	DocRef        string            `json:"doc_ref,omitempty"`
	DocExcerpt    string            `json:"doc_excerpt,omitempty"`
	Containers    []string          `json:"containers,omitempty"`
	SystemTests   []string          `json:"system_tests,omitempty"`
	TotalPackages int               `json:"total_packages"`
	Truncated     bool              `json:"truncated"`
	Packages      []PackageSnapshot `json:"packages"`
}

// LoadManifest reads and strictly decodes the YAML manifest at root/manifestRel.
func LoadManifest(root, manifestRel string) (*Manifest, error) {
	data, err := os.ReadFile(filepath.Join(root, manifestRel))
	if err != nil {
		return nil, fmt.Errorf("failed to read manifest %s: %w", manifestRel, err)
	}
	var m Manifest
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("failed to parse manifest %s: %w", manifestRel, err)
	}
	return &m, nil
}
