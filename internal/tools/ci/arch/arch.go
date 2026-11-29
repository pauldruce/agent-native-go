package arch

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/spf13/cobra"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"gopkg.in/yaml.v3"
)

const defaultManifestPath = "docs/arch.yaml"

var (
	defaultRootAllowlist = []string{"README.md", "CONTRIBUTING.md", "AGENTS.md", "CHANGELOG.md"}
	watchedExternalIO    = map[string]bool{
		"os/exec":      true,
		"net/http":     true,
		"net":          true,
		"database/sql": true,
	}
	kebabDocRe     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*\.md$`)
	exactSemverRe  = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	styleFileName  = "_style.d2"
	svgMarkerRe    = regexp.MustCompile(`<!--\s*arch-d2-sha256:\s*([0-9a-f]+)\s+d2:([^\s>]+)\s*-->`)
	slugNonAlnumRe = regexp.MustCompile(`[^a-z0-9_ -]`)
)

// Manifest is the C4 L1/L2 architecture and documentation manifest.
type Manifest struct {
	System              SystemInfo             `yaml:"system" json:"system"`
	Diagrams            DiagramConfig          `yaml:"diagrams" json:"diagrams"`
	Docs                DocsConfig             `yaml:"docs,omitempty" json:"docs,omitempty"`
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

// NewCmd constructs the `arch` command group (map, inspect, render, check).
func NewCmd() *cobra.Command {
	var manifestPath string

	cmd := &cobra.Command{
		Use:   "arch",
		Short: "Query live architecture, linked C4 docs, D2 diagrams, and boundary drift",
		Long: `Layout-agnostic architecture navigation and verification tool.
Ties high-level C4 documentation (docs/arch.yaml + docs/architecture.md + D2 SVGs)
to derived Go entrypoint reachability, external I/O boundaries, and toolchain hygiene.`,
	}
	cmd.PersistentFlags().StringVar(&manifestPath, "manifest", defaultManifestPath, "Path to architecture manifest relative to repo root")

	cmd.AddCommand(
		newMapCmd(&manifestPath),
		newInspectCmd(&manifestPath),
		newRenderCmd(&manifestPath),
		newCheckCmd(&manifestPath),
	)
	return cmd
}

func newMapCmd(manifestPath *string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "map",
		Short: "Show C4 L1/L2 map with live package counts and doc links",
		RunE: func(cmd *cobra.Command, args []string) error {
			root := shared.FindModuleRoot()
			report, err := BuildMap(root, *manifestPath)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(report)
			}
			printMapHuman(report)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Emit machine-readable JSON")
	return cmd
}

func newInspectCmd(manifestPath *string) *cobra.Command {
	var asJSON bool
	var limit int
	cmd := &cobra.Command{
		Use:   "inspect <container-id|system-id|package-path>",
		Short: "Return linked C4 doc excerpt plus derived Go packages, imports, and tests",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := shared.FindModuleRoot()
			report, err := Inspect(root, *manifestPath, args[0], limit)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(report)
			}
			printInspectHuman(report)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Emit machine-readable JSON")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum number of packages to return")
	return cmd
}

func newRenderCmd(manifestPath *string) *cobra.Command {
	var d2Only bool
	cmd := &cobra.Command{
		Use:   "render",
		Short: "Generate committed D2 C4 diagram sources from arch.yaml and render SVGs via d2",
		RunE: func(cmd *cobra.Command, args []string) error {
			root := shared.FindModuleRoot()
			files, err := RenderDiagrams(root, *manifestPath, !d2Only)
			if err != nil {
				return err
			}
			for _, f := range files {
				fmt.Printf("  [rendered] %s\n", f)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&d2Only, "d2-only", false, "Write .d2 source files only without invoking d2 CLI")
	return cmd
}

func newCheckCmd(manifestPath *string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Verify manifest, doc policy/anchors, SVG+D2 hashes, entrypoints, reachability, and toolchain config",
		RunE: func(cmd *cobra.Command, args []string) error {
			root := shared.FindModuleRoot()
			rep, err := Check(root, *manifestPath)
			if err != nil {
				return err
			}
			if asJSON {
				if err := printJSON(rep); err != nil {
					return err
				}
				if !rep.OK {
					cmd.SilenceErrors = true
					return fmt.Errorf("%d architecture diagnostic(s) failed", len(rep.Diagnostics))
				}
				return nil
			}
			if !rep.OK {
				fmt.Printf("Architecture verification failed (%d diagnostics):\n", len(rep.Diagnostics))
				for i, d := range rep.Diagnostics {
					fmt.Printf("  [%d] %s (%s) [%s]: %s\n      fix: %s\n", i+1, d.Code, d.Severity, d.Subject, d.Message, d.FixHint)
				}
				return fmt.Errorf("%d architecture diagnostic(s) failed", len(rep.Diagnostics))
			}
			fmt.Println("  [OK] Architecture manifest, doc links, SVG diagrams, entrypoints, reachability, and toolchain verified.")
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Emit machine-readable JSON")
	return cmd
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

// BuildMap combines the C4 manifest with derived 4-target entrypoint reachability package counts.
func BuildMap(root, manifestRel string) (*MapReport, error) {
	m, err := LoadManifest(root, manifestRel)
	if err != nil {
		return nil, err
	}
	modInfo, pkgs, err := loadTargetPackages(root)
	if err != nil {
		return nil, err
	}
	byRel := indexPackagesByRel(modInfo.ModulePath, pkgs)

	summaries := make([]ContainerSummary, 0, len(m.Containers))
	for _, c := range m.Containers {
		reachable := reachablePackages(modInfo.ModulePath, byRel, c.Entrypoint)
		summaries = append(summaries, ContainerSummary{
			ID:           c.ID,
			Name:         c.Name,
			Role:         c.Role,
			Description:  c.Description,
			Entrypoint:   c.Entrypoint,
			Doc:          c.Doc,
			PackageCount: len(reachable),
			SystemTests:  c.SystemTests,
		})
	}

	return &MapReport{
		Module:     modInfo.ModulePath,
		System:     m.System,
		Actors:     m.Actors,
		Systems:    m.Systems,
		Containers: summaries,
	}, nil
}

// Inspect resolves a container ID, external system ID, or Go package path into
// its linked Markdown doc excerpt and derived package metadata.
func Inspect(root, manifestRel, target string, limit int) (*InspectReport, error) {
	if limit <= 0 {
		limit = 50
	}
	m, err := LoadManifest(root, manifestRel)
	if err != nil {
		return nil, err
	}
	modInfo, pkgs, err := loadTargetPackages(root)
	if err != nil {
		return nil, err
	}
	byRel := indexPackagesByRel(modInfo.ModulePath, pkgs)
	revDeps := buildReverseDeps(modInfo.ModulePath, pkgs)
	containerReach := make(map[string]map[string]bool, len(m.Containers))
	for _, c := range m.Containers {
		containerReach[c.ID] = reachablePackages(modInfo.ModulePath, byRel, c.Entrypoint)
	}

	for _, c := range m.Containers {
		if c.ID == target {
			matched := sortedPackagesFromSet(byRel, containerReach[c.ID])
			excerpt, err := extractDocSection(root, c.Doc)
			if err != nil {
				return nil, err
			}
			sliced, total, truncated := limitPackages(matched, limit)
			return &InspectReport{
				Kind:          "container",
				Target:        c.ID,
				Name:          c.Name,
				Description:   c.Description,
				DocRef:        c.Doc,
				DocExcerpt:    excerpt,
				Containers:    []string{c.ID},
				SystemTests:   c.SystemTests,
				TotalPackages: total,
				Truncated:     truncated,
				Packages:      buildSnapshots(modInfo.ModulePath, sliced, revDeps),
			}, nil
		}
	}

	for _, s := range m.Systems {
		if s.ID == target {
			matched := matchPackages(modInfo.ModulePath, pkgs, s.Adaptors)
			excerpt, err := extractDocSection(root, s.Doc)
			if err != nil {
				return nil, err
			}
			owners := containersReachingAny(m.Containers, containerReach, modInfo.ModulePath, matched)
			sliced, total, truncated := limitPackages(matched, limit)
			return &InspectReport{
				Kind:          "system",
				Target:        s.ID,
				Name:          s.Name,
				Description:   s.Description,
				DocRef:        s.Doc,
				DocExcerpt:    excerpt,
				Containers:    owners,
				TotalPackages: total,
				Truncated:     truncated,
				Packages:      buildSnapshots(modInfo.ModulePath, sliced, revDeps),
			}, nil
		}
	}

	cleanTarget := shared.RelImportPath(modInfo.ModulePath, strings.TrimPrefix(target, "./"))
	matched := matchPackages(modInfo.ModulePath, pkgs, []string{cleanTarget})
	if len(matched) == 0 {
		return nil, fmt.Errorf("target %q not found as container ID, system ID, or Go package", target)
	}

	owners := containersReachingAny(m.Containers, containerReach, modInfo.ModulePath, matched)
	docRef := m.System.Doc
	var sysTests []string
	sysSeen := make(map[string]bool)
	ownerSet := make(map[string]bool, len(owners))
	for _, id := range owners {
		ownerSet[id] = true
	}
	for _, c := range m.Containers {
		if !ownerSet[c.ID] {
			continue
		}
		if docRef == m.System.Doc && c.Doc != "" {
			docRef = c.Doc
		}
		for _, st := range c.SystemTests {
			if !sysSeen[st] {
				sysSeen[st] = true
				sysTests = append(sysTests, st)
			}
		}
	}
	sort.Strings(sysTests)

	excerpt, err := extractDocSection(root, docRef)
	if err != nil {
		return nil, err
	}
	sliced, total, truncated := limitPackages(matched, limit)
	return &InspectReport{
		Kind:          "package",
		Target:        cleanTarget,
		Name:          cleanTarget,
		DocRef:        docRef,
		DocExcerpt:    excerpt,
		Containers:    owners,
		SystemTests:   sysTests,
		TotalPackages: total,
		Truncated:     truncated,
		Packages:      buildSnapshots(modInfo.ModulePath, sliced, revDeps),
	}, nil
}

// RenderDiagrams writes deterministic D2 sources and renders SVGs embedding .d2 SHA-256 + d2 version markers.
func RenderDiagrams(root, manifestRel string, renderSVG bool) ([]string, error) {
	m, err := LoadManifest(root, manifestRel)
	if err != nil {
		return nil, err
	}
	if m.Diagrams.Dir == "" {
		return nil, fmt.Errorf("diagrams.dir is not configured in %s", manifestRel)
	}

	outDir := filepath.Join(root, filepath.FromSlash(m.Diagrams.Dir))
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return nil, err
	}

	written := make([]string, 0, 4)
	stylePath := filepath.Join(outDir, styleFileName)
	styleBytes, err := os.ReadFile(stylePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read shared diagram style %s: %w", filepath.ToSlash(filepath.Join(m.Diagrams.Dir, styleFileName)), err)
	}

	d2Specs := []struct {
		file    string
		content string
	}{
		{m.Diagrams.Context, generateContextD2(m)},
		{m.Diagrams.Containers, generateContainersD2(m)},
	}

	for _, spec := range d2Specs {
		dst := filepath.Join(outDir, spec.file)
		if err := os.WriteFile(dst, []byte(spec.content), 0644); err != nil {
			return nil, err
		}
		written = append(written, filepath.ToSlash(filepath.Join(m.Diagrams.Dir, spec.file)))
	}

	if renderSVG {
		miseCfg, err := readMiseConfig(root)
		if err != nil {
			return nil, fmt.Errorf("failed to read mise.toml for pinned d2 version: %w", err)
		}
		d2Pin, ok := miseCfg.toolPin("d2")
		if !ok || !exactSemverRe.MatchString(d2Pin) {
			return nil, fmt.Errorf("d2 must be pinned to an exact X.Y.Z version in mise.toml before rendering SVGs")
		}
		d2Bin, err := exec.LookPath("d2")
		if err != nil {
			return nil, fmt.Errorf("d2 CLI not found on PATH (pass --d2-only to generate .d2 sources only): %w", err)
		}
		verOut, err := exec.Command(d2Bin, "--version").Output()
		if err != nil {
			return nil, fmt.Errorf("failed to inspect d2 --version: %w", err)
		}
		actualVer := normalizeD2Version(string(verOut))
		if actualVer != d2Pin {
			return nil, fmt.Errorf("d2 CLI version %q does not match mise.toml pin %q", actualVer, d2Pin)
		}

		for _, spec := range d2Specs {
			src := filepath.Join(outDir, spec.file)
			svgPath := strings.TrimSuffix(src, ".d2") + ".svg"
			cmd := exec.Command(d2Bin, "--layout=elk", "--theme=201", "--pad=48", "--scale=1", src, svgPath)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			if err := cmd.Run(); err != nil {
				return nil, fmt.Errorf("d2 render failed for %s: %w (%s)", src, err, strings.TrimSpace(stderr.String()))
			}
			svgBytes, err := os.ReadFile(svgPath)
			if err != nil {
				return nil, err
			}
			stamped := stampSVGMarker(string(svgBytes), diagramHashPayload(styleBytes, []byte(spec.content)), d2Pin)
			if err := os.WriteFile(svgPath, []byte(stamped), 0644); err != nil {
				return nil, err
			}
			_ = os.Chmod(svgPath, 0644)
			rel, _ := filepath.Rel(root, svgPath)
			written = append(written, filepath.ToSlash(rel))
		}
	}

	return written, nil
}

// Check runs all 11 architecture, doc, diagram, reachability, and toolchain checks.
func Check(root, manifestRel string) (*CheckReport, error) {
	rep := &CheckReport{
		OK:          true,
		Diagnostics: []Diagnostic{},
	}
	add := func(code, subject, msg, hint string) {
		rep.OK = false
		rep.Diagnostics = append(rep.Diagnostics, Diagnostic{
			Code:     code,
			Severity: "error",
			Subject:  subject,
			Message:  msg,
			FixHint:  hint,
		})
	}

	m, manifestErr := LoadManifest(root, manifestRel)
	if manifestErr != nil {
		add("MANIFEST_SCHEMA", manifestRel, manifestErr.Error(), fmt.Sprintf("Fix YAML syntax or remove unsupported keys in %s.", manifestRel))
	}

	miseCfg, miseErr := checkToolchainConfig(root, add)
	checkDocPolicy(root, m, add)

	if m == nil {
		return rep, nil
	}

	modInfo, targetPkgs, err := loadTargetPackages(root)
	if err != nil {
		return nil, err
	}
	unfilteredPkgs, err := shared.LoadModulePackagesAST(root)
	if err != nil {
		return nil, err
	}
	byRel := indexPackagesByRel(modInfo.ModulePath, targetPkgs)

	// 1. Unique IDs across actors, systems, containers + unique binary basenames
	idSeen := make(map[string]string)
	for _, a := range m.Actors {
		if prev, dup := idSeen[a.ID]; dup {
			add("MANIFEST_SCHEMA", a.ID, fmt.Sprintf("duplicate ID %q across %s and actor", a.ID, prev), fmt.Sprintf("Give actor %q a unique id in %s.", a.ID, manifestRel))
		}
		idSeen[a.ID] = "actor"
	}
	systemIDs := make(map[string]bool, len(m.Systems))
	for _, s := range m.Systems {
		if prev, dup := idSeen[s.ID]; dup {
			add("MANIFEST_SCHEMA", s.ID, fmt.Sprintf("duplicate ID %q across %s and system", s.ID, prev), fmt.Sprintf("Give system %q a unique id in %s.", s.ID, manifestRel))
		}
		idSeen[s.ID] = "system"
		systemIDs[s.ID] = true
	}
	containerIDs := make(map[string]bool, len(m.Containers))
	binNames := make(map[string]string)
	for _, c := range m.Containers {
		if prev, dup := idSeen[c.ID]; dup {
			add("MANIFEST_SCHEMA", c.ID, fmt.Sprintf("duplicate ID %q across %s and container", c.ID, prev), fmt.Sprintf("Give container %q a unique id in %s.", c.ID, manifestRel))
		}
		idSeen[c.ID] = "container"
		containerIDs[c.ID] = true
		if c.Role != "" && c.Role != "runtime" && c.Role != "tooling" {
			add("MANIFEST_SCHEMA", c.ID, fmt.Sprintf("container %q has invalid role %q (expected runtime or tooling)", c.ID, c.Role), fmt.Sprintf("Set role to runtime or tooling on container %q in %s.", c.ID, manifestRel))
		}
		if !isValidEntrypointPath(c.Entrypoint) {
			add("MANIFEST_SCHEMA", c.ID, fmt.Sprintf("container %q has invalid entrypoint %q (must be a single module-relative package path without wildcards)", c.ID, c.Entrypoint), fmt.Sprintf("Set entrypoint on container %q in %s to a concrete package path such as \".\" or \"cmd/app\".", c.ID, manifestRel))
		} else {
			if pkg, ok := byRel[c.Entrypoint]; ok && pkg.PackageName != "main" {
				add("MANIFEST_SCHEMA", c.ID, fmt.Sprintf("container %q entrypoint %q is package %s (expected package main)", c.ID, c.Entrypoint, pkg.PackageName), fmt.Sprintf("Point container %q in %s to a `package main` package.", c.ID, manifestRel))
			}
			if c.Role == "tooling" && !shared.IsNonRuntimeRelPath(c.Entrypoint) {
				add("MANIFEST_SCHEMA", c.ID, fmt.Sprintf("tooling container %q entrypoint %q must reside under a non-runtime directory (such as internal/tools/...)", c.ID, c.Entrypoint), fmt.Sprintf("Move tooling binary %q under internal/tools/... or change its role to runtime in %s.", c.Entrypoint, manifestRel))
			} else if c.Role == "" || c.Role == "runtime" {
				bname := filepath.Base(c.Entrypoint)
				if c.Entrypoint == "." {
					bname = filepath.Base(modInfo.ModulePath)
				}
				if prev, dup := binNames[bname]; dup {
					add("MANIFEST_SCHEMA", c.ID, fmt.Sprintf("duplicate runtime binary basename %q (%s and %s)", bname, prev, c.ID), fmt.Sprintf("Ensure runtime container entrypoints in %s produce unique binary basenames.", manifestRel))
				}
				binNames[bname] = c.ID
			}
		}
	}
	for _, allow := range m.ExternalIOAllowlist {
		if !isValidPackagePattern(allow.Package) || strings.TrimSpace(allow.Reason) == "" {
			add("MANIFEST_SCHEMA", "external_io_allowlist", fmt.Sprintf("external_io_allowlist entry for %q must specify a valid module-relative pattern and non-empty reason", allow.Package), fmt.Sprintf("Provide both a valid package pattern and non-empty reason for every external_io_allowlist entry in %s.", manifestRel))
		}
	}

	// 2. EDGE_TARGET
	for _, a := range m.Actors {
		for _, u := range a.Uses {
			if !systemIDs[u.Target] && !containerIDs[u.Target] {
				add("EDGE_TARGET", a.ID+"->"+u.Target, fmt.Sprintf("actor %q references unknown target %q", a.ID, u.Target), fmt.Sprintf("Point uses[].target to a declared system or container ID in %s.", manifestRel))
			}
		}
	}
	for _, c := range m.Containers {
		for _, u := range c.Uses {
			if !systemIDs[u.Target] && !containerIDs[u.Target] {
				add("EDGE_TARGET", c.ID+"->"+u.Target, fmt.Sprintf("container %q references unknown target %q", c.ID, u.Target), fmt.Sprintf("Point uses[].target to a declared system or container ID in %s.", manifestRel))
			}
		}
	}

	// 3. UNMAPPED_ENTRYPOINT (runtime mains & internal/tools/... mains)
	runtimeEntrypoints := make(map[string]bool)
	toolingEntrypoints := make(map[string]bool)
	for _, c := range m.Containers {
		if !isValidEntrypointPath(c.Entrypoint) {
			continue
		}
		switch c.Role {
		case "tooling":
			toolingEntrypoints[c.Entrypoint] = true
		case "", "runtime":
			runtimeEntrypoints[c.Entrypoint] = true
		}
	}
	runtimeMains, err := shared.RuntimeMainsFromPackages(modInfo.ModulePath, targetPkgs)
	if err != nil {
		add("MANIFEST_SCHEMA", "runtime-mains", err.Error(), "Resolve duplicate runtime binary basenames before re-running check.")
	} else {
		for _, rm := range runtimeMains {
			if !runtimeEntrypoints[rm.RelPath] {
				add("UNMAPPED_ENTRYPOINT", rm.RelPath, fmt.Sprintf("runtime binary %q is not mapped to a role: runtime container", rm.RelPath), fmt.Sprintf("Add a container entry with entrypoint: %s and role: runtime to %s.", rm.RelPath, manifestRel))
			}
		}
	}
	toolingMains := shared.ToolingMainsFromPackages(modInfo.ModulePath, targetPkgs)
	for _, tm := range toolingMains {
		if !toolingEntrypoints[tm] {
			add("UNMAPPED_ENTRYPOINT", tm, fmt.Sprintf("tooling binary %q is not mapped to a role: tooling container", tm), fmt.Sprintf("Add a container entry with entrypoint: %s and role: tooling to %s.", tm, manifestRel))
		}
	}

	// Reachability per container across 4 compiled targets
	containerReach := make(map[string]map[string]bool, len(m.Containers))
	runtimeReachUnion := make(map[string]bool)
	toolingReachUnion := make(map[string]bool)
	for _, c := range m.Containers {
		reach := reachablePackages(modInfo.ModulePath, byRel, c.Entrypoint)
		containerReach[c.ID] = reach
		for rel := range reach {
			if c.Role == "tooling" {
				toolingReachUnion[rel] = true
			} else {
				runtimeReachUnion[rel] = true
			}
		}
	}

	// 5. PATTERN_EMPTY & 6. DOC_ANCHOR
	if err := verifyDocRef(root, m.System.Doc); err != nil {
		add("DOC_ANCHOR", m.System.Doc, fmt.Sprintf("system doc %q: %v", m.System.Doc, err), fmt.Sprintf("Fix system.doc in %s or add the missing Markdown heading.", manifestRel))
	}
	for _, c := range m.Containers {
		if isValidEntrypointPath(c.Entrypoint) && len(matchPackages(modInfo.ModulePath, targetPkgs, []string{c.Entrypoint})) == 0 {
			add("PATTERN_EMPTY", c.Entrypoint, fmt.Sprintf("container %q entrypoint %q matches no Go package", c.ID, c.Entrypoint), fmt.Sprintf("Update entrypoint for container %q in %s.", c.ID, manifestRel))
		}
		for _, stPat := range c.SystemTests {
			if !isValidPackagePattern(stPat) {
				add("MANIFEST_SCHEMA", c.ID, fmt.Sprintf("container %q has invalid system_tests pattern %q", c.ID, stPat), fmt.Sprintf("Use a valid module-relative path or subtree pattern (e.g., tests/system or tests/system/...) in %s.", manifestRel))
				continue
			}
			if len(matchPackages(modInfo.ModulePath, unfilteredPkgs, []string{stPat})) == 0 {
				add("PATTERN_EMPTY", stPat, fmt.Sprintf("container %q system_tests pattern %q matches no Go package", c.ID, stPat), fmt.Sprintf("Update or create test package for pattern %q in %s.", stPat, manifestRel))
			}
		}
		if err := verifyDocRef(root, c.Doc); err != nil {
			add("DOC_ANCHOR", c.Doc, fmt.Sprintf("container %q doc %q: %v", c.ID, c.Doc, err), fmt.Sprintf("Fix doc reference for container %q in %s.", c.ID, manifestRel))
		}
	}
	for _, s := range m.Systems {
		for _, pat := range s.Adaptors {
			if !isValidPackagePattern(pat) {
				add("MANIFEST_SCHEMA", s.ID, fmt.Sprintf("system %q has invalid adaptor pattern %q", s.ID, pat), fmt.Sprintf("Use a valid module-relative path or subtree pattern in %s.", manifestRel))
				continue
			}
			if len(matchPackages(modInfo.ModulePath, targetPkgs, []string{pat})) == 0 {
				add("PATTERN_EMPTY", pat, fmt.Sprintf("system %q adaptor pattern %q matches no Go package", s.ID, pat), fmt.Sprintf("Update or remove stale pattern %q in %s.", pat, manifestRel))
			}
		}
		if err := verifyDocRef(root, s.Doc); err != nil {
			add("DOC_ANCHOR", s.Doc, fmt.Sprintf("system %q doc %q: %v", s.ID, s.Doc, err), fmt.Sprintf("Fix doc reference for system %q in %s.", s.ID, manifestRel))
		}
	}

	// 4. UNMAPPED_EXTERNAL_IO
	for _, p := range targetPkgs {
		rel := shared.RelImportPath(modInfo.ModulePath, p.ImportPath)
		if matchesAny(rel, []string{"internal/testutil/..."}) {
			continue
		}
		var ioImports []string
		for _, imp := range p.Imports {
			if watchedExternalIO[imp] {
				ioImports = append(ioImports, imp)
			}
		}
		if len(ioImports) == 0 {
			continue
		}
		isNonRuntimeHelper := shared.IsNonRuntimeRelPath(rel) && rel != "internal" && !strings.HasPrefix(rel, "internal/")
		isExclusiveTooling := (toolingReachUnion[rel] || rel == "internal/tools" || strings.HasPrefix(rel, "internal/tools/")) && !runtimeReachUnion[rel]
		if isExclusiveTooling || isNonRuntimeHelper {
			continue
		}
		registered := false
		for _, s := range m.Systems {
			if matchesAny(rel, s.Adaptors) {
				registered = true
				break
			}
		}
		if !registered {
			for _, allow := range m.ExternalIOAllowlist {
				if strings.TrimSpace(allow.Package) != "" && strings.TrimSpace(allow.Reason) != "" && matchPattern(rel, allow.Package) {
					registered = true
					break
				}
			}
		}
		if !registered {
			sort.Strings(ioImports)
			add("UNMAPPED_EXTERNAL_IO", rel, fmt.Sprintf("production package %q imports watched external I/O (%s) without C4 system registration", rel, strings.Join(ioImports, ", ")), fmt.Sprintf("Register %q under systems[].adaptors or add a documented entry to external_io_allowlist in %s.", rel, manifestRel))
		}
	}

	// 8. DIAGRAM_STALE
	checkDiagramsStale(root, manifestRel, m, miseCfg, miseErr, add)

	// 9. SYSTEM_TEST_DIRECTIVE
	checkSystemTestDirectives(root, modInfo.ModulePath, m, unfilteredPkgs, add)

	// 10. UNREACHABLE_ADAPTOR
	for _, s := range m.Systems {
		var refContainers []Container
		for _, c := range m.Containers {
			for _, u := range c.Uses {
				if u.Target == s.ID {
					refContainers = append(refContainers, c)
					break
				}
			}
		}
		matchedAdaptors := matchPackages(modInfo.ModulePath, targetPkgs, s.Adaptors)
		for _, ap := range matchedAdaptors {
			rel := shared.RelImportPath(modInfo.ModulePath, ap.ImportPath)
			reachable := false
			hasWire := false
			for _, c := range refContainers {
				if pkgInfo, ok := byRel[c.Entrypoint]; ok && pkgInfo.HasWireInject {
					hasWire = true
				}
				if containerReach[c.ID][rel] {
					reachable = true
					break
				}
			}
			if !reachable {
				hint := fmt.Sprintf("Wire %q into a referencing container entrypoint or remove it from system %q in %s.", rel, s.ID, manifestRel)
				if hasWire {
					hint = fmt.Sprintf("Bind %q in the Wire injector and run `mise run wire` (or remove it from system %q in %s).", rel, s.ID, manifestRel)
				}
				add("UNREACHABLE_ADAPTOR", rel, fmt.Sprintf("adaptor %q declared on system %q is not reachable from any referencing container entrypoint", rel, s.ID), hint)
			}
		}
	}

	return rep, nil
}

// --- Check Helpers ---

type miseFile struct {
	Settings struct {
		IdiomaticVersionFileEnableTools []string `toml:"idiomatic_version_file_enable_tools"`
	} `toml:"settings"`
	Tools map[string]any `toml:"tools"`
}

func readMiseConfig(root string) (*miseFile, error) {
	data, err := os.ReadFile(filepath.Join(root, "mise.toml"))
	if err != nil {
		return nil, err
	}
	var cfg miseFile
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (m *miseFile) toolPin(keys ...string) (string, bool) {
	if m == nil || m.Tools == nil {
		return "", false
	}
	for _, k := range keys {
		raw, ok := m.Tools[k]
		if !ok {
			continue
		}
		switch v := raw.(type) {
		case string:
			return strings.TrimSpace(v), true
		case map[string]any:
			if ver, ok := v["version"].(string); ok {
				return strings.TrimSpace(ver), true
			}
		}
	}
	return "", false
}

func checkToolchainConfig(root string, add func(code, subject, msg, hint string)) (*miseFile, error) {
	cfg, err := readMiseConfig(root)
	if err != nil {
		add("TOOLCHAIN_CONFIG", "mise.toml", fmt.Sprintf("cannot read/parse mise.toml: %v", err), "Ensure repository root mise.toml exists and contains valid TOML.")
		return nil, err
	}

	hasIdiomaticGo := false
	for _, t := range cfg.Settings.IdiomaticVersionFileEnableTools {
		if t == "go" {
			hasIdiomaticGo = true
			break
		}
	}
	if !hasIdiomaticGo {
		add("TOOLCHAIN_CONFIG", "mise.toml:settings", `settings.idiomatic_version_file_enable_tools must include "go" so Go version is read from go.mod`, `Add [settings] idiomatic_version_file_enable_tools = ["go"] to mise.toml.`)
	}
	if _, hasGoOverride := cfg.Tools["go"]; hasGoOverride {
		add("TOOLCHAIN_CONFIG", "mise.toml:tools.go", "[tools] must not define `go` (duplicates go.mod)", "Remove `go = ...` from [tools] in mise.toml so go.mod stays the sole Go version authority.")
	}

	requiredTools := []struct {
		label string
		keys  []string
	}{
		{"d2", []string{"d2"}},
		{"golangci-lint", []string{"golangci-lint"}},
		{"gopls", []string{"gopls", "go:golang.org/x/tools/gopls"}},
	}
	for _, rt := range requiredTools {
		ver, ok := cfg.toolPin(rt.keys...)
		if !ok {
			add("TOOLCHAIN_CONFIG", "mise.toml:tools."+rt.label, fmt.Sprintf("required tool %q is missing from [tools] in mise.toml", rt.label), fmt.Sprintf("Pin %s to an exact X.Y.Z version under [tools] in mise.toml.", rt.label))
			continue
		}
		if !exactSemverRe.MatchString(ver) {
			add("TOOLCHAIN_CONFIG", "mise.toml:tools."+rt.label, fmt.Sprintf("tool %q has non-exact version %q (expected X.Y.Z)", rt.label, ver), fmt.Sprintf("Pin %s to an exact X.Y.Z version in mise.toml.", rt.label))
		}
	}
	return cfg, nil
}

func checkDocPolicy(root string, m *Manifest, add func(code, subject, msg, hint string)) {
	allow := make(map[string]bool)
	list := defaultRootAllowlist
	if m != nil && len(m.Docs.RootAllowlist) > 0 {
		list = m.Docs.RootAllowlist
	}
	for _, name := range list {
		allow[name] = true
	}

	if entries, err := os.ReadDir(root); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
				continue
			}
			if !allow[e.Name()] {
				add("DOC_POLICY", e.Name(), fmt.Sprintf("root Markdown file %q is not in docs.root_allowlist", e.Name()), fmt.Sprintf("Move %s into docs/ using lowercase kebab-case or add it intentionally to docs.root_allowlist in docs/arch.yaml.", e.Name()))
			}
		}
	}

	docsRoot := filepath.Join(root, "docs")
	_ = filepath.WalkDir(docsRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".md") && !kebabDocRe.MatchString(d.Name()) {
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			add("DOC_POLICY", rel, fmt.Sprintf("documentation file %q must use lowercase kebab-case.md naming", rel), fmt.Sprintf("Rename %s to lowercase kebab-case.md and update links.", rel))
		}
		return nil
	})
}

func checkDiagramsStale(root, manifestRel string, m *Manifest, cfg *miseFile, miseErr error, add func(code, subject, msg, hint string)) {
	if m.Diagrams.Dir == "" {
		return
	}
	d2Pin := ""
	if miseErr == nil && cfg != nil {
		d2Pin, _ = cfg.toolPin("d2")
	}

	relStyle := filepath.ToSlash(filepath.Join(m.Diagrams.Dir, styleFileName))
	actualStyle, styleErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(relStyle)))
	if styleErr != nil {
		add("DIAGRAM_STALE", relStyle, fmt.Sprintf("missing shared diagram style %s", relStyle), "Run `mise run arch:render` to generate _style.d2 and SVG diagrams.")
	}

	checkOne := func(d2Name, expectedD2 string) {
		relD2 := filepath.ToSlash(filepath.Join(m.Diagrams.Dir, d2Name))
		d2Path := filepath.Join(root, filepath.FromSlash(relD2))
		actualD2, err := os.ReadFile(d2Path)
		if err != nil {
			add("DIAGRAM_STALE", relD2, fmt.Sprintf("missing diagram source %s", relD2), "Run `mise run arch:render` to generate .d2 and .svg diagrams.")
			return
		}
		if string(actualD2) != expectedD2 {
			add("DIAGRAM_STALE", relD2, fmt.Sprintf("diagram source %s is out of date with %s", relD2, manifestRel), "Run `mise run arch:render` to update .d2 and .svg diagrams.")
		}

		relSVG := strings.TrimSuffix(relD2, ".d2") + ".svg"
		svgPath := strings.TrimSuffix(d2Path, ".d2") + ".svg"
		svgBytes, svgErr := os.ReadFile(svgPath)
		if svgErr != nil {
			add("DIAGRAM_STALE", relSVG, fmt.Sprintf("missing rendered diagram %s", relSVG), "Run `mise run arch:render` to render committed SVG diagrams.")
			return
		}

		match := svgMarkerRe.FindStringSubmatch(string(svgBytes))
		if len(match) != 3 {
			add("DIAGRAM_STALE", relSVG, fmt.Sprintf("%s lacks arch-d2-sha256 / d2 version freshness marker", relSVG), "Run `mise run arch:render` to stamp the SVG freshness marker.")
			return
		}
		if styleErr == nil {
			expectedSum := sha256.Sum256(diagramHashPayload(actualStyle, actualD2))
			expectedHex := hex.EncodeToString(expectedSum[:])
			if match[1] != expectedHex {
				add("DIAGRAM_STALE", relSVG, fmt.Sprintf("%s SHA-256 marker (%s) does not match %s + %s (%s)", relSVG, match[1], relStyle, relD2, expectedHex), "Run `mise run arch:render` to regenerate stale SVGs.")
			}
		}
		if !exactSemverRe.MatchString(match[2]) {
			add("DIAGRAM_STALE", relSVG, fmt.Sprintf("%s has non-exact d2 version marker %q (expected X.Y.Z)", relSVG, match[2]), "Install pinned d2 (`mise install`) and run `mise run arch:render`.")
		} else if d2Pin != "" && match[2] != d2Pin {
			add("DIAGRAM_STALE", relSVG, fmt.Sprintf("%s rendered with d2 %q, expected mise.toml pin %q", relSVG, match[2], d2Pin), "Install pinned d2 (`mise install`) and run `mise run arch:render`.")
		}
	}

	checkOne(m.Diagrams.Context, generateContextD2(m))
	checkOne(m.Diagrams.Containers, generateContainersD2(m))
}

func checkSystemTestDirectives(root, modPath string, m *Manifest, unfilteredPkgs []shared.PackageInfo, add func(code, subject, msg, hint string)) {
	fset := token.NewFileSet()
	for _, c := range m.Containers {
		if c.Role == "tooling" {
			continue
		}
		if len(c.SystemTests) == 0 {
			add("SYSTEM_TEST_DIRECTIVE", c.ID, fmt.Sprintf("runtime container %q has no system_tests entries", c.ID), fmt.Sprintf("Add at least one directory with +ci:depends_on / +ci:artifact tests under containers[id=%s].system_tests in docs/arch.yaml.", c.ID))
			continue
		}

		expectedDep := modPath
		binName := filepath.Base(modPath)
		if c.Entrypoint != "." {
			expectedDep = modPath + "/" + c.Entrypoint
			binName = filepath.Base(c.Entrypoint)
		}

		for _, stPat := range c.SystemTests {
			matched := matchPackages(modPath, unfilteredPkgs, []string{stPat})
			if len(matched) == 0 {
				continue // already reported by PATTERN_EMPTY
			}
			hasValidFile := false
			for _, pkg := range matched {
				entries, err := os.ReadDir(pkg.Dir)
				if err != nil {
					continue
				}
				for _, entry := range entries {
					if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
						continue
					}
					file, parseErr := parser.ParseFile(fset, filepath.Join(pkg.Dir, entry.Name()), nil, parser.PackageClauseOnly|parser.ParseComments)
					if parseErr != nil {
						continue
					}
					var fileHasDep, fileHasArt bool
					for _, cg := range file.Comments {
						for _, cm := range cg.List {
							text := strings.TrimSpace(strings.TrimPrefix(cm.Text, "//"))
							text = strings.TrimSpace(strings.TrimPrefix(text, "/*"))
							text = strings.TrimSpace(strings.TrimSuffix(text, "*/"))
							for _, line := range strings.Split(text, "\n") {
								line = strings.TrimSpace(line)
								if strings.HasPrefix(line, "+ci:depends_on ") || strings.HasPrefix(line, "ci:depends_on ") {
									val := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "+ci:depends_on "), "ci:depends_on "))
									if val == expectedDep {
										fileHasDep = true
									}
								} else if strings.HasPrefix(line, "+ci:artifact ") || strings.HasPrefix(line, "ci:artifact ") {
									val := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "+ci:artifact "), "ci:artifact "))
									if val == binName || val == "dist/"+binName {
										fileHasArt = true
									}
								}
							}
						}
					}
					if fileHasDep && fileHasArt {
						hasValidFile = true
						break
					}
				}
				if hasValidFile {
					break
				}
			}
			if !hasValidFile {
				add("SYSTEM_TEST_DIRECTIVE", stPat, fmt.Sprintf("system_tests %q for container %q lacks a Go file declaring both `+ci:depends_on %s` and `+ci:artifact %s` (or `dist/%s`)", stPat, c.ID, expectedDep, binName, binName), fmt.Sprintf("Add `// +ci:depends_on %s` and `// +ci:artifact dist/%s` to a Go test file in %s.", expectedDep, binName, stPat))
			}
		}
	}
}

func normalizeD2Version(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}
	return strings.TrimPrefix(fields[0], "v")
}

func diagramHashPayload(styleBytes, d2Bytes []byte) []byte {
	payload := make([]byte, 0, len(styleBytes)+1+len(d2Bytes))
	payload = append(payload, styleBytes...)
	payload = append(payload, '\n')
	payload = append(payload, d2Bytes...)
	return payload
}

func stampSVGMarker(svgStr string, hashPayload []byte, d2Version string) string {
	sum := sha256.Sum256(hashPayload)
	marker := fmt.Sprintf("<!-- arch-d2-sha256: %s d2:%s -->", hex.EncodeToString(sum[:]), d2Version)
	if idx := strings.LastIndex(svgStr, "</svg>"); idx >= 0 {
		return svgStr[:idx] + marker + svgStr[idx:]
	}
	return svgStr + "\n" + marker + "\n"
}

// --- D2 Generation ---

func wrapWords(s string, maxLine int) string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return ""
	}
	var lines []string
	cur := words[0]
	for _, w := range words[1:] {
		if len(cur)+1+len(w) > maxLine {
			lines = append(lines, cur)
			cur = w
		} else {
			cur += " " + w
		}
	}
	lines = append(lines, cur)
	return strings.Join(lines, "\n")
}

func formatExtLabel(s ExtSystem) string {
	if s.Technology != "" {
		return fmt.Sprintf("%s\n[%s]", s.Name, s.Technology)
	}
	return s.Name
}

func formatContainerLabel(c Container) string {
	tech := c.Entrypoint
	if c.Technology != "" {
		tech = fmt.Sprintf("%s · %s", c.Technology, c.Entrypoint)
	}
	if c.Description != "" {
		return fmt.Sprintf("%s\n[%s]\n%s", c.Name, tech, wrapWords(c.Description, 34))
	}
	return fmt.Sprintf("%s\n[%s]", c.Name, tech)
}

func formatActorLabel(a Actor) string {
	if a.Description != "" {
		return fmt.Sprintf("%s\n%s", a.Name, wrapWords(a.Description, 28))
	}
	return a.Name
}

func generateContextD2(m *Manifest) string {
	var b strings.Builder
	b.WriteString("# Auto-generated from docs/arch.yaml via `mise run arch:render`. Do not edit by hand.\n")
	b.WriteString("direction: right\n\n")
	b.WriteString("...@_style\n")
	b.WriteString("\n")

	for _, a := range m.Actors {
		fmt.Fprintf(&b, "%s: %q {\n  class: person\n}\n", d2ID(a.ID), formatActorLabel(a))
	}
	b.WriteString("\n")

	sysLabel := fmt.Sprintf("%s\n[Software System]\n%s", m.System.Name, wrapWords(m.System.Description, 36))
	fmt.Fprintf(&b, "%s: %q {\n  class: system\n}\n\n", d2ID(m.System.ID), sysLabel)

	for _, s := range m.Systems {
		fmt.Fprintf(&b, "%s: %q {\n  class: external\n}\n", d2ID(s.ID), formatExtLabel(s))
	}
	b.WriteString("\n")

	for _, a := range m.Actors {
		label := a.ContextLabel
		if label == "" {
			labels := make([]string, 0, len(a.Uses))
			for _, u := range a.Uses {
				labels = append(labels, u.Label)
			}
			label = strings.Join(labels, " / ")
		}
		fmt.Fprintf(&b, "%s -> %s: %q {\n  class: edge\n}\n", d2ID(a.ID), d2ID(m.System.ID), label)
	}

	seen := make(map[string]bool)
	for _, c := range m.Containers {
		for _, u := range c.Uses {
			if isSystem(m, u.Target) && !seen[u.Target] {
				seen[u.Target] = true
				fmt.Fprintf(&b, "%s -> %s: %q {\n  class: edge\n}\n", d2ID(m.System.ID), d2ID(u.Target), u.Label)
			}
		}
	}
	return b.String()
}

func generateContainersD2(m *Manifest) string {
	var b strings.Builder
	b.WriteString("# Auto-generated from docs/arch.yaml via `mise run arch:render`. Do not edit by hand.\n")
	b.WriteString("direction: down\n\n")
	b.WriteString("...@_style\n")
	b.WriteString("\n")

	for _, a := range m.Actors {
		fmt.Fprintf(&b, "%s: %q {\n  class: person\n}\n", d2ID(a.ID), formatActorLabel(a))
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "boundary: %q {\n  class: boundary\n", m.System.Name+" [System Boundary]")
	for _, c := range m.Containers {
		cls := "runtime"
		if c.Role == "tooling" {
			cls = "tooling"
		}
		fmt.Fprintf(&b, "  %s: %q {\n    class: %s\n  }\n", d2ID(c.ID), formatContainerLabel(c), cls)
	}
	b.WriteString("}\n\n")

	for _, s := range m.Systems {
		fmt.Fprintf(&b, "%s: %q {\n  class: external\n}\n", d2ID(s.ID), formatExtLabel(s))
	}
	b.WriteString("\n")

	for _, a := range m.Actors {
		for _, u := range a.Uses {
			fmt.Fprintf(&b, "%s -> boundary.%s: %q {\n  class: edge\n}\n", d2ID(a.ID), d2ID(u.Target), u.Label)
		}
	}

	for _, c := range m.Containers {
		for _, u := range c.Uses {
			if isContainer(m, u.Target) {
				fmt.Fprintf(&b, "boundary.%s -> boundary.%s: %q {\n  class: edge_build\n}\n", d2ID(c.ID), d2ID(u.Target), u.Label)
			} else {
				fmt.Fprintf(&b, "boundary.%s -> %s: %q {\n  class: edge\n}\n", d2ID(c.ID), d2ID(u.Target), u.Label)
			}
		}
	}
	return b.String()
}

func d2ID(id string) string {
	return strings.ReplaceAll(id, "-", "_")
}

func isSystem(m *Manifest, id string) bool {
	for _, s := range m.Systems {
		if s.ID == id {
			return true
		}
	}
	return false
}

func isContainer(m *Manifest, id string) bool {
	for _, c := range m.Containers {
		if c.ID == id {
			return true
		}
	}
	return false
}

// --- Live Graph & Doc Helpers ---

func loadTargetPackages(root string) (shared.GoModInfo, []shared.PackageInfo, error) {
	modInfo, err := shared.ReadGoMod(root)
	if err != nil {
		return shared.GoModInfo{}, nil, err
	}
	pkgs, err := shared.LoadModulePackagesForTargets(root, shared.DefaultBuildTargets)
	if err != nil {
		return shared.GoModInfo{}, nil, err
	}
	return modInfo, pkgs, nil
}

func indexPackagesByRel(modPath string, pkgs []shared.PackageInfo) map[string]shared.PackageInfo {
	m := make(map[string]shared.PackageInfo, len(pkgs))
	for _, p := range pkgs {
		m[shared.RelImportPath(modPath, p.ImportPath)] = p
	}
	return m
}

func reachablePackages(modPath string, byRel map[string]shared.PackageInfo, entrypoint string) map[string]bool {
	visited := make(map[string]bool)
	if _, ok := byRel[entrypoint]; !ok {
		return visited
	}
	queue := []string{entrypoint}
	visited[entrypoint] = true
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		p, ok := byRel[curr]
		if !ok {
			continue
		}
		for _, imp := range p.Imports {
			if imp != modPath && !strings.HasPrefix(imp, modPath+"/") {
				continue
			}
			impRel := shared.RelImportPath(modPath, imp)
			if visited[impRel] {
				continue
			}
			if _, exists := byRel[impRel]; exists {
				visited[impRel] = true
				queue = append(queue, impRel)
			}
		}
	}
	return visited
}

func sortedPackagesFromSet(byRel map[string]shared.PackageInfo, set map[string]bool) []shared.PackageInfo {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]shared.PackageInfo, 0, len(keys))
	for _, k := range keys {
		if p, ok := byRel[k]; ok {
			out = append(out, p)
		}
	}
	return out
}

func containersReachingAny(containers []Container, reach map[string]map[string]bool, modPath string, pkgs []shared.PackageInfo) []string {
	var owners []string
	for _, c := range containers {
		r := reach[c.ID]
		for _, p := range pkgs {
			if r[shared.RelImportPath(modPath, p.ImportPath)] {
				owners = append(owners, c.ID)
				break
			}
		}
	}
	sort.Strings(owners)
	return owners
}

func buildReverseDeps(modPath string, pkgs []shared.PackageInfo) map[string][]string {
	rev := make(map[string][]string)
	for _, p := range pkgs {
		srcRel := shared.RelImportPath(modPath, p.ImportPath)
		for _, imp := range p.Imports {
			if imp == modPath || strings.HasPrefix(imp, modPath+"/") {
				impRel := shared.RelImportPath(modPath, imp)
				rev[impRel] = append(rev[impRel], srcRel)
			}
		}
	}
	for k := range rev {
		sort.Strings(rev[k])
	}
	return rev
}

func buildSnapshots(modPath string, pkgs []shared.PackageInfo, revDeps map[string][]string) []PackageSnapshot {
	snaps := make([]PackageSnapshot, 0, len(pkgs))
	for _, p := range pkgs {
		rel := shared.RelImportPath(modPath, p.ImportPath)
		var internalImps []string
		for _, imp := range p.Imports {
			if imp == modPath || strings.HasPrefix(imp, modPath+"/") {
				internalImps = append(internalImps, shared.RelImportPath(modPath, imp))
			}
		}
		sort.Strings(internalImps)
		snaps = append(snaps, PackageSnapshot{
			ImportPath:      p.ImportPath,
			RelPath:         rel,
			PackageName:     p.PackageName,
			GoFiles:         p.GoFiles,
			InternalImports: internalImps,
			ImportedBy:      revDeps[rel],
			TestFiles:       p.TestFiles,
		})
	}
	return snaps
}

func limitPackages(pkgs []shared.PackageInfo, limit int) ([]shared.PackageInfo, int, bool) {
	total := len(pkgs)
	if limit > 0 && total > limit {
		return pkgs[:limit], total, true
	}
	return pkgs, total, false
}

func matchPackages(modPath string, pkgs []shared.PackageInfo, patterns []string) []shared.PackageInfo {
	var out []shared.PackageInfo
	for _, p := range pkgs {
		rel := shared.RelImportPath(modPath, p.ImportPath)
		if matchesAny(rel, patterns) {
			out = append(out, p)
		}
	}
	return out
}

func matchesAny(rel string, patterns []string) bool {
	for _, pat := range patterns {
		if matchPattern(rel, pat) {
			return true
		}
	}
	return false
}

func isValidEntrypointPath(ep string) bool {
	if strings.TrimSpace(ep) == "" || strings.Contains(ep, "...") || strings.HasPrefix(ep, "./") {
		return false
	}
	return ep == "." || !strings.HasSuffix(ep, "/")
}

func isValidPackagePattern(pat string) bool {
	if strings.TrimSpace(pat) == "" || strings.HasPrefix(pat, "./") {
		return false
	}
	if pat == "..." {
		return true
	}
	if strings.Contains(pat, "...") && !strings.HasSuffix(pat, "/...") {
		return false
	}
	return pat == "." || !strings.HasSuffix(pat, "/")
}

func matchPattern(rel, pattern string) bool {
	if pattern == "..." {
		return true
	}
	if strings.HasSuffix(pattern, "/...") {
		prefix := strings.TrimSuffix(pattern, "/...")
		return rel == prefix || strings.HasPrefix(rel, prefix+"/")
	}
	return rel == pattern
}

// --- Fenced-Code-Aware Markdown Doc Anchors ---

func headingSlug(heading string) string {
	h := strings.TrimSpace(heading)
	if idx := strings.LastIndexAny(h, " \t"); idx >= 0 && strings.Trim(h[idx+1:], "#") == "" {
		h = strings.TrimSpace(h[:idx])
	} else if strings.Trim(h, "#") == "" {
		h = ""
	}
	s := strings.ToLower(h)
	s = slugNonAlnumRe.ReplaceAllString(s, "")
	return strings.ReplaceAll(s, " ", "-")
}

func splitDocRef(ref string) (file, anchor string) {
	parts := strings.SplitN(ref, "#", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return parts[0], ""
}

func updateFenceState(line string, inFence bool, fenceChar byte, fenceLen int) (bool, byte, int, bool) {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 3 {
		return inFence, fenceChar, fenceLen, false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return inFence, fenceChar, fenceLen, false
	}
	count := 0
	for count < len(trimmed) && trimmed[count] == ch {
		count++
	}
	if count < 3 {
		return inFence, fenceChar, fenceLen, false
	}
	if !inFence {
		return true, ch, count, true
	}
	if ch == fenceChar && count >= fenceLen && strings.TrimSpace(trimmed[count:]) == "" {
		return false, 0, 0, true
	}
	return inFence, fenceChar, fenceLen, false
}

func verifyDocRef(root, ref string) error {
	if ref == "" {
		return fmt.Errorf("empty doc reference")
	}
	file, anchor := splitDocRef(ref)
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return fmt.Errorf("file not found: %w", err)
	}
	if anchor == "" {
		return nil
	}
	var inFence bool
	var fenceChar byte
	var fenceLen int
	for _, line := range strings.Split(string(data), "\n") {
		var toggled bool
		inFence, fenceChar, fenceLen, toggled = updateFenceState(line, inFence, fenceChar, fenceLen)
		if toggled || inFence {
			continue
		}
		if strings.HasPrefix(line, "#") {
			title := strings.TrimSpace(strings.TrimLeft(line, "#"))
			if headingSlug(title) == anchor {
				return nil
			}
		}
	}
	return fmt.Errorf("heading anchor #%s not found in %s", anchor, file)
}

func extractDocSection(root, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	file, anchor := splitDocRef(ref)
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return "", err
	}
	if anchor == "" {
		return strings.TrimSpace(string(data)), nil
	}

	lines := strings.Split(string(data), "\n")
	start := -1
	startLevel := 0
	var inFence bool
	var fenceChar byte
	var fenceLen int
	for i, line := range lines {
		var toggled bool
		inFence, fenceChar, fenceLen, toggled = updateFenceState(line, inFence, fenceChar, fenceLen)
		if toggled || inFence {
			continue
		}
		if strings.HasPrefix(line, "#") {
			level := len(line) - len(strings.TrimLeft(line, "#"))
			title := strings.TrimSpace(line[level:])
			if start == -1 {
				if headingSlug(title) == anchor {
					start = i
					startLevel = level
				}
			} else if level <= startLevel {
				return strings.TrimSpace(strings.Join(lines[start:i], "\n")), nil
			}
		}
	}
	if start != -1 {
		return strings.TrimSpace(strings.Join(lines[start:], "\n")), nil
	}
	return "", fmt.Errorf("anchor #%s not found in %s", anchor, file)
}

func printJSON(v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

func printMapHuman(r *MapReport) {
	fmt.Printf("System: %s (%s)\n  Doc: %s\n\n", r.System.Name, r.Module, r.System.Doc)
	fmt.Println("Containers (C4 L2):")
	for _, c := range r.Containers {
		fmt.Printf("  - %-10s role=%-8s entrypoint=%-18s pkgs=%-2d doc=%s\n", c.ID, c.Role, c.Entrypoint, c.PackageCount, c.Doc)
	}
	fmt.Println("\nExternal Systems (C4 L1):")
	for _, s := range r.Systems {
		fmt.Printf("  - %-10s adaptors=%v\n", s.ID, s.Adaptors)
	}
}

func printInspectHuman(r *InspectReport) {
	fmt.Printf("[%s] %s\n", strings.ToUpper(r.Kind), r.Name)
	if r.Description != "" {
		fmt.Printf("  %s\n", r.Description)
	}
	if r.DocRef != "" {
		fmt.Printf("  Doc: %s\n", r.DocRef)
	}
	if len(r.Containers) > 0 {
		fmt.Printf("  Containers: %v\n", r.Containers)
	}
	if len(r.SystemTests) > 0 {
		fmt.Printf("  System Tests: %v\n", r.SystemTests)
	}
	fmt.Printf("  Packages (%d of %d):\n", len(r.Packages), r.TotalPackages)
	for _, p := range r.Packages {
		fmt.Printf("    * %s (pkg %s)\n", p.RelPath, p.PackageName)
		if len(p.GoFiles) > 0 {
			fmt.Printf("        files:   %v\n", p.GoFiles)
		}
		if len(p.InternalImports) > 0 {
			fmt.Printf("        imports: %v\n", p.InternalImports)
		}
		if len(p.ImportedBy) > 0 {
			fmt.Printf("        used_by: %v\n", p.ImportedBy)
		}
		if len(p.TestFiles) > 0 {
			fmt.Printf("        tests:   %v\n", p.TestFiles)
		}
	}
	if r.Truncated {
		fmt.Println("  (output truncated; pass --limit to show more)")
	}
	if r.DocExcerpt != "" {
		fmt.Println("\n--- Linked Doc Excerpt ---")
		fmt.Println(r.DocExcerpt)
	}
}
