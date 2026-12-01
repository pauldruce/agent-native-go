package arch

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
)

const maxGoFileLines = 600

var (
	defaultRootAllowlist = []string{"README.md", "CONTRIBUTING.md", "AGENTS.md", "CHANGELOG.md"}
	watchedExternalIO    = map[string]bool{
		"os/exec":      true,
		"net/http":     true,
		"net":          true,
		"database/sql": true,
	}
	kebabDocRe    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*\.md$`)
	exactSemverRe = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
)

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
	checkFileSizes(root, add)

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

	systemIDs, containerIDs := checkManifestSchema(manifestRel, m, modInfo.ModulePath, byRel, add)
	checkEdgeTargets(manifestRel, m, systemIDs, containerIDs, add)
	checkUnmappedEntrypoints(manifestRel, m, modInfo.ModulePath, targetPkgs, add)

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

	checkPatternsAndDocs(root, manifestRel, m, modInfo.ModulePath, targetPkgs, unfilteredPkgs, add)
	checkUnmappedExternalIO(manifestRel, m, modInfo.ModulePath, targetPkgs, runtimeReachUnion, toolingReachUnion, add)
	checkDiagramsStale(root, manifestRel, m, miseCfg, miseErr, add)
	checkSystemTestDirectives(modInfo.ModulePath, m, unfilteredPkgs, add)
	checkUnreachableAdaptors(manifestRel, m, modInfo.ModulePath, targetPkgs, byRel, containerReach, add)

	return rep, nil
}

func checkManifestSchema(manifestRel string, m *Manifest, modPath string, byRel map[string]shared.PackageInfo, add func(code, subject, msg, hint string)) (map[string]bool, map[string]bool) {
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
					bname = filepath.Base(modPath)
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
	return systemIDs, containerIDs
}

func checkEdgeTargets(manifestRel string, m *Manifest, systemIDs, containerIDs map[string]bool, add func(code, subject, msg, hint string)) {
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
}

func checkUnmappedEntrypoints(manifestRel string, m *Manifest, modPath string, targetPkgs []shared.PackageInfo, add func(code, subject, msg, hint string)) {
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
	runtimeMains, err := shared.RuntimeMainsFromPackages(modPath, targetPkgs)
	if err != nil {
		add("MANIFEST_SCHEMA", "runtime-mains", err.Error(), "Resolve duplicate runtime binary basenames before re-running check.")
	} else {
		for _, rm := range runtimeMains {
			if !runtimeEntrypoints[rm.RelPath] {
				add("UNMAPPED_ENTRYPOINT", rm.RelPath, fmt.Sprintf("runtime binary %q is not mapped to a role: runtime container", rm.RelPath), fmt.Sprintf("Add a container entry with entrypoint: %s and role: runtime to %s.", rm.RelPath, manifestRel))
			}
		}
	}
	for _, tm := range shared.ToolingMainsFromPackages(modPath, targetPkgs) {
		if !toolingEntrypoints[tm] {
			add("UNMAPPED_ENTRYPOINT", tm, fmt.Sprintf("tooling binary %q is not mapped to a role: tooling container", tm), fmt.Sprintf("Add a container entry with entrypoint: %s and role: tooling to %s.", tm, manifestRel))
		}
	}
}

func checkPatternsAndDocs(root, manifestRel string, m *Manifest, modPath string, targetPkgs, unfilteredPkgs []shared.PackageInfo, add func(code, subject, msg, hint string)) {
	if err := verifyDocRef(root, m.System.Doc); err != nil {
		add("DOC_ANCHOR", m.System.Doc, fmt.Sprintf("system doc %q: %v", m.System.Doc, err), fmt.Sprintf("Fix system.doc in %s or add the missing Markdown heading.", manifestRel))
	}
	for _, c := range m.Containers {
		if isValidEntrypointPath(c.Entrypoint) && len(matchPackages(modPath, targetPkgs, []string{c.Entrypoint})) == 0 {
			add("PATTERN_EMPTY", c.Entrypoint, fmt.Sprintf("container %q entrypoint %q matches no Go package", c.ID, c.Entrypoint), fmt.Sprintf("Update entrypoint for container %q in %s.", c.ID, manifestRel))
		}
		for _, stPat := range c.SystemTests {
			if !isValidPackagePattern(stPat) {
				add("MANIFEST_SCHEMA", c.ID, fmt.Sprintf("container %q has invalid system_tests pattern %q", c.ID, stPat), fmt.Sprintf("Use a valid module-relative path or subtree pattern (e.g., tests/system or tests/system/...) in %s.", manifestRel))
				continue
			}
			if len(matchPackages(modPath, unfilteredPkgs, []string{stPat})) == 0 {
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
			if len(matchPackages(modPath, targetPkgs, []string{pat})) == 0 {
				add("PATTERN_EMPTY", pat, fmt.Sprintf("system %q adaptor pattern %q matches no Go package", s.ID, pat), fmt.Sprintf("Update or remove stale pattern %q in %s.", pat, manifestRel))
			}
		}
		if err := verifyDocRef(root, s.Doc); err != nil {
			add("DOC_ANCHOR", s.Doc, fmt.Sprintf("system %q doc %q: %v", s.ID, s.Doc, err), fmt.Sprintf("Fix doc reference for system %q in %s.", s.ID, manifestRel))
		}
	}
}

func checkUnmappedExternalIO(manifestRel string, m *Manifest, modPath string, targetPkgs []shared.PackageInfo, runtimeReachUnion, toolingReachUnion map[string]bool, add func(code, subject, msg, hint string)) {
	for _, p := range targetPkgs {
		rel := shared.RelImportPath(modPath, p.ImportPath)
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
}

func checkUnreachableAdaptors(manifestRel string, m *Manifest, modPath string, targetPkgs []shared.PackageInfo, byRel map[string]shared.PackageInfo, containerReach map[string]map[string]bool, add func(code, subject, msg, hint string)) {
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
		matchedAdaptors := matchPackages(modPath, targetPkgs, s.Adaptors)
		for _, ap := range matchedAdaptors {
			rel := shared.RelImportPath(modPath, ap.ImportPath)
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
}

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

	if !slices.Contains(cfg.Settings.IdiomaticVersionFileEnableTools, "go") {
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

	entries, err := os.ReadDir(root)
	if err != nil {
		add("DOC_POLICY", ".", fmt.Sprintf("cannot read repository root %s: %v", root, err), "Ensure the repository root directory is readable.")
	} else {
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
	if err := filepath.WalkDir(docsRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".md") && !kebabDocRe.MatchString(d.Name()) {
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			rel = filepath.ToSlash(rel)
			add("DOC_POLICY", rel, fmt.Sprintf("documentation file %q must use lowercase kebab-case.md naming", rel), fmt.Sprintf("Rename %s to lowercase kebab-case.md and update links.", rel))
		}
		return nil
	}); err != nil && !os.IsNotExist(err) {
		add("DOC_POLICY", "docs", fmt.Sprintf("cannot walk docs directory %s: %v", docsRoot, err), "Ensure the docs directory is readable.")
	}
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

func checkSystemTestDirectives(modPath string, m *Manifest, unfilteredPkgs []shared.PackageInfo, add func(code, subject, msg, hint string)) {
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
					dependsOn, artifacts := shared.ParseCIDirectives(file)
					fileHasDep := slices.Contains(dependsOn, expectedDep)
					fileHasArt := slices.Contains(artifacts, binName) || slices.Contains(artifacts, "dist/"+binName)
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

func checkFileSizes(root string, add func(code, subject, msg, hint string)) {
	if err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "vendor" || name == "dist") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		content := string(data)
		for i, line := range strings.SplitN(content, "\n", 6) {
			if i < 5 && strings.Contains(line, "// Code generated ") {
				return nil
			}
		}
		lines := strings.Count(content, "\n")
		if len(content) > 0 && content[len(content)-1] != '\n' {
			lines++
		}
		if lines > maxGoFileLines {
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			rel = filepath.ToSlash(rel)
			add("FILE_SIZE", rel, fmt.Sprintf("Go file %s has %d lines (max %d)", rel, lines, maxGoFileLines), "Split cohesive responsibilities into sibling files in the same package (keep non-generated .go files <= 600 lines).")
		}
		return nil
	}); err != nil {
		add("FILE_SIZE", ".", fmt.Sprintf("cannot walk repository %s: %v", root, err), "Ensure repository directories and Go files are readable.")
	}
}
