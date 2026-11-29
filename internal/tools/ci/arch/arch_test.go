package arch_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/arch"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const defaultManifestPath = "docs/arch.yaml"

func validMiseToml() string {
	return `[settings]
idiomatic_version_file_enable_tools = ["go"]

[tools]
d2 = "0.9.0"
golangci-lint = "2.9.0"
"go:golang.org/x/tools/gopls" = "0.23.0"
`
}

func validArchDoc() string {
	return `# Architecture

## C4 Level 1: System Context

Context text.

## C4 Level 2: Containers

Containers text.

` + "```markdown\n# Fake Fenced Heading\n```\n\n~~~\n## Tilde Fenced Heading\n~~~\n"
}

func writeValidTempRepo(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()

	writeFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(tmp, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0644))
	}

	writeFile("go.mod", "module example.com/demo\n\ngo 1.26.0\n")
	writeFile("mise.toml", validMiseToml())
	writeFile("AGENTS.md", "# AGENTS.md\n")
	writeFile("docs/architecture.md", validArchDoc())
	writeFile("internal/entities/types.go", "package entities\ntype Item struct{}\n")
	writeFile("internal/adaptors/ext/client.go", "package ext\nimport \"os/exec\"\nvar _ = exec.ErrNotFound\nfunc Call() {}\n")
	writeFile("internal/adaptors/unused/unused.go", "package unused\nfunc Orphan() {}\n")
	writeFile("cmd/api/main.go", "package main\nimport (\n\t\"example.com/demo/internal/entities\"\n\t\"example.com/demo/internal/adaptors/ext\"\n)\nfunc main() { _ = entities.Item{}; ext.Call() }\n")
	writeFile("cmd/worker/main.go", "package main\nimport \"example.com/demo/internal/entities\"\nfunc main() { _ = entities.Item{} }\n")
	writeFile("internal/tools/helper/main.go", "package main\nimport \"os/exec\"\nfunc main() { _ = exec.ErrNotFound }\n")
	writeFile("tests/system/suite_test.go", "// +ci:depends_on example.com/demo/cmd/api\n// +ci:artifact dist/api\npackage system_test\nimport \"testing\"\nfunc TestAPI(t *testing.T) {}\n")
	writeFile("tests/system/worker/suite_test.go", "// +ci:depends_on example.com/demo/cmd/worker\n// +ci:artifact worker\npackage workersys_test\nimport \"testing\"\nfunc TestWorker(t *testing.T) {}\n")

	manifest := `system:
  id: demo
  name: Demo System
  description: Demo description
  doc: docs/architecture.md#c4-level-1-system-context

diagrams:
  dir: docs/diagrams
  context: c4-context.d2
  containers: c4-containers.d2

docs:
  root_allowlist:
    - README.md
    - CONTRIBUTING.md
    - AGENTS.md
    - CHANGELOG.md

external_io_allowlist: []

actors:
  - id: user
    name: User
    description: Uses demo CLI.
    uses:
      - target: api
        label: run api

systems:
  - id: ext-cli
    name: External CLI
    technology: Subprocess
    description: External tool
    doc: docs/architecture.md#c4-level-1-system-context
    adaptors:
      - internal/adaptors/ext

containers:
  - id: api
    name: API CLI
    technology: Go
    role: runtime
    description: Primary API CLI
    entrypoint: cmd/api
    doc: docs/architecture.md#c4-level-2-containers
    system_tests:
      - tests/system
    uses:
      - target: ext-cli
        label: os/exec
  - id: worker
    name: Worker CLI
    technology: Go
    role: runtime
    description: Batch worker
    entrypoint: cmd/worker
    doc: docs/architecture.md#c4-level-2-containers
    system_tests:
      - tests/system/worker
  - id: helper
    name: Tooling Helper
    technology: Go
    role: tooling
    description: Repo helper
    entrypoint: internal/tools/helper
    doc: docs/architecture.md#c4-level-2-containers
`
	writeFile("docs/arch.yaml", manifest)
	writeFile("docs/diagrams/_style.d2", "# test style\n")

	_, err := arch.RenderDiagrams(tmp, defaultManifestPath, false)
	require.NoError(t, err)
	styleBytes, err := os.ReadFile(filepath.Join(tmp, "docs/diagrams/_style.d2"))
	require.NoError(t, err)
	ctxD2Bytes, err := os.ReadFile(filepath.Join(tmp, "docs/diagrams/c4-context.d2"))
	require.NoError(t, err)
	contD2Bytes, err := os.ReadFile(filepath.Join(tmp, "docs/diagrams/c4-containers.d2"))
	require.NoError(t, err)
	styleD2 := string(styleBytes)
	ctxD2 := string(ctxD2Bytes)
	contD2 := string(contD2Bytes)
	writeFile("docs/diagrams/c4-context.svg", makeValidSVG(styleD2, ctxD2, "0.9.0"))
	writeFile("docs/diagrams/c4-containers.svg", makeValidSVG(styleD2, contD2, "0.9.0"))

	return tmp
}

func makeValidSVG(styleContent, d2Content, d2Version string) string {
	sum := sha256.Sum256([]byte(styleContent + "\n" + d2Content))
	return "<svg xmlns=\"http://www.w3.org/2000/svg\"><rect/><!-- arch-d2-sha256: " + hex.EncodeToString(sum[:]) + " d2:" + d2Version + " --></svg>\n"
}

func hasDiagCode(rep *arch.CheckReport, code string) bool {
	for _, d := range rep.Diagnostics {
		if d.Code == code {
			return true
		}
	}
	return false
}

func TestBuildMap_DerivedPackageCounts(t *testing.T) {
	tmp := writeValidTempRepo(t)
	report, err := arch.BuildMap(tmp, defaultManifestPath)
	require.NoError(t, err)

	assert.Equal(t, "example.com/demo", report.Module)
	require.Len(t, report.Containers, 3)

	byID := make(map[string]arch.ContainerSummary)
	for _, c := range report.Containers {
		byID[c.ID] = c
	}
	// cmd/api reaches cmd/api + internal/entities + internal/adaptors/ext (3), NOT internal/adaptors/unused
	assert.Equal(t, 3, byID["api"].PackageCount)
	// cmd/worker reaches cmd/worker + internal/entities (2)
	assert.Equal(t, 2, byID["worker"].PackageCount)
	// internal/tools/helper reaches itself (1)
	assert.Equal(t, 1, byID["helper"].PackageCount)
}

func TestInspect_ContainerSystemAndPackage(t *testing.T) {
	tmp := writeValidTempRepo(t)

	t.Run("Container", func(t *testing.T) {
		rep, err := arch.Inspect(tmp, defaultManifestPath, "api", 50)
		require.NoError(t, err)
		assert.Equal(t, "container", rep.Kind)
		assert.Contains(t, rep.DocExcerpt, "C4 Level 2: Containers")
		assert.Equal(t, []string{"tests/system"}, rep.SystemTests)
		assert.Equal(t, 3, rep.TotalPackages)
		assert.False(t, rep.Truncated)
	})

	t.Run("ContainerLimitTruncation", func(t *testing.T) {
		rep, err := arch.Inspect(tmp, defaultManifestPath, "api", 1)
		require.NoError(t, err)
		assert.Len(t, rep.Packages, 1)
		assert.Equal(t, 3, rep.TotalPackages)
		assert.True(t, rep.Truncated)
	})

	t.Run("ExternalSystem", func(t *testing.T) {
		rep, err := arch.Inspect(tmp, defaultManifestPath, "ext-cli", 50)
		require.NoError(t, err)
		assert.Equal(t, "system", rep.Kind)
		require.Len(t, rep.Packages, 1)
		assert.Equal(t, "internal/adaptors/ext", rep.Packages[0].RelPath)
	})

	t.Run("SharedPackageListsAllOwningContainers", func(t *testing.T) {
		rep, err := arch.Inspect(tmp, defaultManifestPath, "internal/entities", 50)
		require.NoError(t, err)
		assert.Equal(t, "package", rep.Kind)
		assert.Equal(t, []string{"api", "worker"}, rep.Containers)
		require.Len(t, rep.Packages, 1)
		assert.ElementsMatch(t, []string{"cmd/api", "cmd/worker"}, rep.Packages[0].ImportedBy)
	})

	t.Run("InspectDocSectionIgnoresFencedHeadingsAndPropagatesErrors", func(t *testing.T) {
		rep, err := arch.Inspect(tmp, defaultManifestPath, "api", 50)
		require.NoError(t, err)
		assert.Contains(t, rep.DocExcerpt, "# Fake Fenced Heading")
		assert.Contains(t, rep.DocExcerpt, "## Tilde Fenced Heading")

		archPath := filepath.Join(tmp, defaultManifestPath)
		data, err := os.ReadFile(archPath)
		require.NoError(t, err)
		badAnchor := strings.Replace(string(data), "doc: docs/architecture.md#c4-level-2-containers", "doc: docs/architecture.md#fake-fenced-heading", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(badAnchor), 0644))

		_, err = arch.Inspect(tmp, defaultManifestPath, "api", 50)
		require.Error(t, err)
	})
}

func TestCheck_ValidFixturePassesWithEmptyDiagnosticsJSON(t *testing.T) {
	tmp := writeValidTempRepo(t)
	rep, err := arch.Check(tmp, defaultManifestPath)
	require.NoError(t, err)
	assert.True(t, rep.OK, "unexpected diagnostics: %+v", rep.Diagnostics)
	assert.NotNil(t, rep.Diagnostics)
	assert.Empty(t, rep.Diagnostics)

	raw, err := json.Marshal(rep)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"diagnostics":[]`)
}

func TestCheck_MetaWorkflowEvals(t *testing.T) {
	t.Run("MW-01_UnmappedEntrypoint", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		orphan := filepath.Join(tmp, "cmd/migrator/main.go")
		require.NoError(t, os.MkdirAll(filepath.Dir(orphan), 0755))
		require.NoError(t, os.WriteFile(orphan, []byte("package main\nfunc main() {}\n"), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.False(t, rep.OK)
		assert.True(t, hasDiagCode(rep, "UNMAPPED_ENTRYPOINT"))
	})

	t.Run("MW-02_UnmappedExternalIOAndAllowlist", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		shadowDir := filepath.Join(tmp, "internal/adaptors/shadow")
		require.NoError(t, os.MkdirAll(shadowDir, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(shadowDir, "http.go"), []byte("package shadow\nimport \"net/http\"\nfunc Get() { _ = http.MethodGet }\n"), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.False(t, rep.OK)
		assert.True(t, hasDiagCode(rep, "UNMAPPED_EXTERNAL_IO"))

		// Adding explicit allowlist waiver clears UNMAPPED_EXTERNAL_IO.
		archPath := filepath.Join(tmp, defaultManifestPath)
		data, err := os.ReadFile(archPath)
		require.NoError(t, err)
		updated := strings.Replace(string(data), "external_io_allowlist: []", "external_io_allowlist:\n  - package: internal/adaptors/shadow\n    reason: intentional helper", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(updated), 0644))

		rep2, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.False(t, hasDiagCode(rep2, "UNMAPPED_EXTERNAL_IO"))
	})

	t.Run("MW-03_PatternPerElementEdgeTargetDocAnchorAndSchema", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		archPath := filepath.Join(tmp, defaultManifestPath)
		data, err := os.ReadFile(archPath)
		require.NoError(t, err)
		mutated := strings.Replace(string(data), "adaptors:\n      - internal/adaptors/ext", "adaptors:\n      - internal/adaptors/ext\n      - internal/adaptors/stale", 1)
		mutated = strings.Replace(mutated, "target: ext-cli", "target: missing-sys", 1)
		mutated = strings.Replace(mutated, "doc: docs/architecture.md#c4-level-2-containers", "doc: docs/architecture.md#fake-fenced-heading", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(mutated), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep, "PATTERN_EMPTY"))
		assert.True(t, hasDiagCode(rep, "EDGE_TARGET"))
		assert.True(t, hasDiagCode(rep, "DOC_ANCHOR"))

		// Unknown keys record MANIFEST_SCHEMA without short-circuiting TOOLCHAIN_CONFIG or DOC_POLICY.
		mutatedWithUnknown := strings.Replace(mutated, "adaptors:", "unknown_extra_key: true\n    adaptors:", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(mutatedWithUnknown), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "mise.toml"), []byte("[tools]\ngo = \"1.24\"\n"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "EXTRA.md"), []byte("# Extra\n"), 0644))

		rep2, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep2, "MANIFEST_SCHEMA"))
		assert.True(t, hasDiagCode(rep2, "TOOLCHAIN_CONFIG"))
		assert.True(t, hasDiagCode(rep2, "DOC_POLICY"))
	})

	t.Run("MW-04_DiagramStaleHashAndD2Version", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		// Stale .svg hash
		svgPath := filepath.Join(tmp, "docs/diagrams/c4-context.svg")
		require.NoError(t, os.WriteFile(svgPath, []byte("<svg><!-- arch-d2-sha256: 0000 d2:0.9.0 --></svg>"), 0644))
		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep, "DIAGRAM_STALE"))

		// Restore SVG hash but mismatch d2 version
		styleD2, err := os.ReadFile(filepath.Join(tmp, "docs/diagrams/_style.d2"))
		require.NoError(t, err)
		ctxD2, err := os.ReadFile(filepath.Join(tmp, "docs/diagrams/c4-context.d2"))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(svgPath, []byte(makeValidSVG(string(styleD2), string(ctxD2), "0.8.2")), 0644))
		rep2, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep2, "DIAGRAM_STALE"))

		// Restore valid SVGs, then mutate _style.d2 so stale shared styles trigger DIAGRAM_STALE
		require.NoError(t, os.WriteFile(svgPath, []byte(makeValidSVG(string(styleD2), string(ctxD2), "0.9.0")), 0644))
		customStyle := append(slices.Clone(styleD2), []byte("\n# custom theme tweak\n")...)
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "docs/diagrams/_style.d2"), customStyle, 0644))
		repStyle, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(repStyle, "DIAGRAM_STALE"))

		// RenderDiagrams --d2-only preserves custom _style.d2 edits rather than overwriting them
		_, err = arch.RenderDiagrams(tmp, defaultManifestPath, false)
		require.NoError(t, err)
		afterStyle, err := os.ReadFile(filepath.Join(tmp, "docs/diagrams/_style.d2"))
		require.NoError(t, err)
		assert.Equal(t, customStyle, afterStyle)

		// Mutate d2 source
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "docs/diagrams/c4-context.d2"), []byte("# edited\n"), 0644))
		rep3, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep3, "DIAGRAM_STALE"))
	})

	t.Run("MW-06_SystemTestDirectiveAndCustomBuildTag", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		sysFile := filepath.Join(tmp, "tests/system/suite_test.go")
		require.NoError(t, os.WriteFile(sysFile, []byte("//go:build e2e\n\n// +ci:depends_on example.com/demo/cmd/api\n// +ci:artifact dist/api\npackage system_test\nfunc helper() {}\n"), 0644))
		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.False(t, hasDiagCode(rep, "SYSTEM_TEST_DIRECTIVE"), "custom build tag file must still satisfy SYSTEM_TEST_DIRECTIVE")

		// Removing +ci:artifact triggers SYSTEM_TEST_DIRECTIVE.
		require.NoError(t, os.WriteFile(sysFile, []byte("// +ci:depends_on example.com/demo/cmd/api\npackage system_test\n"), 0644))
		rep2, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep2, "SYSTEM_TEST_DIRECTIVE"))
	})

	t.Run("MW-07_UnreachableAdaptorAndWireHintAndWindowsTag", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		// Break wiring from cmd/api -> internal/adaptors/ext
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "cmd/api/main.go"), []byte("package main\nfunc main() {}\n"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "cmd/api/wire.go"), []byte("//go:build wireinject\n\npackage main\n"), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		var foundFixHint string
		for _, d := range rep.Diagnostics {
			if d.Code == "UNREACHABLE_ADAPTOR" {
				foundFixHint = d.FixHint
			}
		}
		assert.NotEmpty(t, foundFixHint)
		assert.Contains(t, foundFixHint, "mise run wire")

		// Reachable strictly via _windows.go file passes across 4-target union.
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "cmd/api/plat_windows.go"), []byte("package main\nimport \"example.com/demo/internal/adaptors/ext\"\nfunc win() { ext.Call() }\n"), 0644))
		rep2, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.False(t, hasDiagCode(rep2, "UNREACHABLE_ADAPTOR"))
	})

	t.Run("MW-08_StructuralDocPolicy", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "CI_CONSIDERATIONS.md"), []byte("# Notes\n"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "docs/BAD_NAME.md"), []byte("# Bad\n"), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		var subjects []string
		for _, d := range rep.Diagnostics {
			if d.Code == "DOC_POLICY" {
				subjects = append(subjects, d.Subject)
			}
		}
		assert.Contains(t, subjects, "CI_CONSIDERATIONS.md")
		assert.Contains(t, subjects, "docs/BAD_NAME.md")
	})

	t.Run("MW-13_RoutineInternalRefactorZeroDiagnostics", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "internal/entities/helper.go"), []byte("package entities\nfunc helper() int { return 1 }\n"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "internal/entities/helper_test.go"), []byte("package entities\nimport \"testing\"\nfunc TestHelper(t *testing.T) {}\n"), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, rep.OK)
		assert.Empty(t, rep.Diagnostics)
	})

	t.Run("MW-16_ToolchainConfigVariants", func(t *testing.T) {
		tmp := writeValidTempRepo(t)

		// Multiline array + inline table with "gopls" shorthand passes.
		tomlOK := "[settings]\nidiomatic_version_file_enable_tools = [\n  \"python\",\n  \"go\",\n]\n\n[tools]\nd2 = \"0.9.0\"\ngolangci-lint = { version = \"2.9.0\" }\ngopls = { version = \"0.23.0\" }\n"
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "mise.toml"), []byte(tomlOK), 0644))
		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.False(t, hasDiagCode(rep, "TOOLCHAIN_CONFIG"), "got diagnostics: %+v", rep.Diagnostics)

		// Partial semver fails.
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "mise.toml"), []byte("[settings]\nidiomatic_version_file_enable_tools = [\"go\"]\n[tools]\nd2 = \"0.9\"\ngolangci-lint = \"2.9.0\"\ngopls = \"latest\"\n"), 0644))
		rep2, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep2, "TOOLCHAIN_CONFIG"))

		// Malformed TOML does not panic and emits TOOLCHAIN_CONFIG.
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "mise.toml"), []byte("[tools\nbroken"), 0644))
		rep3, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep3, "TOOLCHAIN_CONFIG"))

		// No diagnostic contains internal eval IDs (MW-*).
		for _, d := range rep3.Diagnostics {
			assert.NotContains(t, d.Message, "MW-")
			assert.NotContains(t, d.FixHint, "MW-")
			assert.NotEmpty(t, d.FixHint)
		}
	})
}

func TestCheck_AdditionalMetaWorkflowCoverage(t *testing.T) {
	t.Run("MW-01_UnmappedToolingMain", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		gen := filepath.Join(tmp, "internal/tools/gen/main.go")
		require.NoError(t, os.MkdirAll(filepath.Dir(gen), 0755))
		require.NoError(t, os.WriteFile(gen, []byte("package main\nfunc main() {}\n"), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.False(t, rep.OK)
		assert.True(t, hasDiagCode(rep, "UNMAPPED_ENTRYPOINT"))
	})

	t.Run("MW-02_AllWatchedImportsTestExemptionAndSharedTooling", func(t *testing.T) {
		for _, pkg := range []string{"net", "database/sql"} {
			tmp := writeValidTempRepo(t)
			shadow := filepath.Join(tmp, "internal/adaptors/shadow/client.go")
			require.NoError(t, os.MkdirAll(filepath.Dir(shadow), 0755))
			require.NoError(t, os.WriteFile(shadow, []byte("package shadow\nimport _ \""+pkg+"\"\n"), 0644))

			rep, err := arch.Check(tmp, defaultManifestPath)
			require.NoError(t, err)
			assert.True(t, hasDiagCode(rep, "UNMAPPED_EXTERNAL_IO"), "expected UNMAPPED_EXTERNAL_IO for %s", pkg)
		}

		// _test.go files importing net/http must not trigger UNMAPPED_EXTERNAL_IO.
		tmpTestOnly := writeValidTempRepo(t)
		require.NoError(t, os.WriteFile(filepath.Join(tmpTestOnly, "internal/entities/http_test.go"), []byte("package entities\nimport _ \"net/http\"\n"), 0644))
		repTestOnly, err := arch.Check(tmpTestOnly, defaultManifestPath)
		require.NoError(t, err)
		assert.False(t, hasDiagCode(repTestOnly, "UNMAPPED_EXTERNAL_IO"))

		// Package imported by BOTH runtime cmd/api and tooling internal/tools/helper is not tooling-exclusive.
		tmpShared := writeValidTempRepo(t)
		sharedPkg := filepath.Join(tmpShared, "internal/sharedexec/exec.go")
		require.NoError(t, os.MkdirAll(filepath.Dir(sharedPkg), 0755))
		require.NoError(t, os.WriteFile(sharedPkg, []byte("package sharedexec\nimport \"os/exec\"\nfunc Run() { _ = exec.ErrNotFound }\n"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(tmpShared, "cmd/api/main.go"), []byte("package main\nimport (\n\t\"example.com/demo/internal/entities\"\n\t\"example.com/demo/internal/adaptors/ext\"\n\t\"example.com/demo/internal/sharedexec\"\n)\nfunc main() { _ = entities.Item{}; ext.Call(); sharedexec.Run() }\n"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(tmpShared, "internal/tools/helper/main.go"), []byte("package main\nimport \"example.com/demo/internal/sharedexec\"\nfunc main() { sharedexec.Run() }\n"), 0644))

		repShared, err := arch.Check(tmpShared, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(repShared, "UNMAPPED_EXTERNAL_IO"))
	})

	t.Run("MW-03_DuplicateIDsAndDuplicateRuntimeBinaryBasenames", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		archPath := filepath.Join(tmp, defaultManifestPath)
		data, err := os.ReadFile(archPath)
		require.NoError(t, err)

		// Actor shares ID with container ("api").
		dupID := strings.Replace(string(data), "  - id: user", "  - id: api", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(dupID), 0644))
		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep, "MANIFEST_SCHEMA"))

		// Two runtime containers mapping to same basename ("api").
		appsAPI := filepath.Join(tmp, "apps/api/main.go")
		require.NoError(t, os.MkdirAll(filepath.Dir(appsAPI), 0755))
		require.NoError(t, os.WriteFile(appsAPI, []byte("package main\nfunc main() {}\n"), 0644))
		extraCont := string(data) + `  - id: api-alt
    name: API Alt
    role: runtime
    description: Alt API
    entrypoint: apps/api
    doc: docs/architecture.md#c4-level-2-containers
    system_tests:
      - tests/system
`
		require.NoError(t, os.WriteFile(archPath, []byte(extraCont), 0644))
		rep2, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep2, "MANIFEST_SCHEMA"))
	})

	t.Run("MW-04_RenderDiagramsD2OnlyAndVersionMismatch", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		require.NoError(t, os.Remove(filepath.Join(tmp, "docs/diagrams/c4-context.svg")))
		require.NoError(t, os.Remove(filepath.Join(tmp, "docs/diagrams/c4-containers.svg")))

		// --d2-only writes only .d2 files without calling d2 CLI.
		written, err := arch.RenderDiagrams(tmp, defaultManifestPath, false)
		require.NoError(t, err)
		assert.Equal(t, []string{"docs/diagrams/c4-context.d2", "docs/diagrams/c4-containers.d2"}, written)

		// Mock mismatched d2 binary on PATH.
		binDir := t.TempDir()
		fakeD2 := filepath.Join(binDir, "d2")
		require.NoError(t, os.WriteFile(fakeD2, []byte("#!/usr/bin/env sh\necho \"v0.8.2\"\n"), 0755))
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

		_, err = arch.RenderDiagrams(tmp, defaultManifestPath, true)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not match")
	})

	t.Run("MW-06_EmptySystemTestsAndSplitFileDirectives", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		archPath := filepath.Join(tmp, defaultManifestPath)
		data, err := os.ReadFile(archPath)
		require.NoError(t, err)

		noSysTests := strings.Replace(string(data), "    system_tests:\n      - tests/system/worker\n", "", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(noSysTests), 0644))
		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep, "SYSTEM_TEST_DIRECTIVE"))

		// Split +ci:depends_on and +ci:artifact across two separate files must fail.
		tmpSplit := writeValidTempRepo(t)
		sysDir := filepath.Join(tmpSplit, "tests/system")
		require.NoError(t, os.Remove(filepath.Join(sysDir, "suite_test.go")))
		require.NoError(t, os.WriteFile(filepath.Join(sysDir, "dep_test.go"), []byte("// +ci:depends_on example.com/demo/cmd/api\npackage system_test\n"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(sysDir, "art_test.go"), []byte("// +ci:artifact dist/api\npackage system_test\n"), 0644))
		repSplit, err := arch.Check(tmpSplit, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(repSplit, "SYSTEM_TEST_DIRECTIVE"))
	})

	t.Run("MW-08_DefaultRootAllowlistAndNestedBadDocName", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		archPath := filepath.Join(tmp, defaultManifestPath)
		data, err := os.ReadFile(archPath)
		require.NoError(t, err)

		noDocsAllow := strings.Replace(string(data), "docs:\n  root_allowlist:\n    - README.md\n    - CONTRIBUTING.md\n    - AGENTS.md\n    - CHANGELOG.md\n\n", "", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(noDocsAllow), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "README.md"), []byte("# README\n"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "NOTES.md"), []byte("# Notes\n"), 0644))
		badNested := filepath.Join(tmp, "docs/guides/Bad_File.md")
		require.NoError(t, os.MkdirAll(filepath.Dir(badNested), 0755))
		require.NoError(t, os.WriteFile(badNested, []byte("# Bad\n"), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		var subjects []string
		for _, d := range rep.Diagnostics {
			if d.Code == "DOC_POLICY" {
				subjects = append(subjects, d.Subject)
			}
		}
		assert.NotContains(t, subjects, "README.md")
		assert.Contains(t, subjects, "NOTES.md")
		assert.Contains(t, subjects, "docs/guides/Bad_File.md")
	})
}

func TestCheck_UnimplementedValidationGaps(t *testing.T) {
	t.Run("InvalidContainerRoleRejected", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		archPath := filepath.Join(tmp, defaultManifestPath)
		data, err := os.ReadFile(archPath)
		require.NoError(t, err)
		mutated := strings.Replace(string(data), "    role: runtime\n    description: Batch worker", "    role: daemon\n    description: Batch worker", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(mutated), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep, "MANIFEST_SCHEMA"), "invalid container role should emit MANIFEST_SCHEMA")
	})

	t.Run("WildcardEntrypointRejected", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		archPath := filepath.Join(tmp, defaultManifestPath)
		data, err := os.ReadFile(archPath)
		require.NoError(t, err)
		mutated := strings.Replace(string(data), "    entrypoint: cmd/api", "    entrypoint: cmd/api/...", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(mutated), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep, "MANIFEST_SCHEMA"), "wildcard entrypoint should emit MANIFEST_SCHEMA")
	})

	t.Run("EmptyExternalIOAllowlistReasonRejected", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		shadow := filepath.Join(tmp, "internal/adaptors/shadow/http.go")
		require.NoError(t, os.MkdirAll(filepath.Dir(shadow), 0755))
		require.NoError(t, os.WriteFile(shadow, []byte("package shadow\nimport \"net/http\"\nfunc Get() { _ = http.MethodGet }\n"), 0644))

		archPath := filepath.Join(tmp, defaultManifestPath)
		data, err := os.ReadFile(archPath)
		require.NoError(t, err)
		mutated := strings.Replace(string(data), "external_io_allowlist: []", "external_io_allowlist:\n  - package: internal/adaptors/shadow\n    reason: \"   \"", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(mutated), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep, "MANIFEST_SCHEMA"), "blank external_io_allowlist reason should emit MANIFEST_SCHEMA")
	})

	t.Run("SVGNonSemverD2MarkerRejectedWhenMiseMissing", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		require.NoError(t, os.Remove(filepath.Join(tmp, "mise.toml")))
		styleD2, err := os.ReadFile(filepath.Join(tmp, "docs/diagrams/_style.d2"))
		require.NoError(t, err)
		ctxD2, err := os.ReadFile(filepath.Join(tmp, "docs/diagrams/c4-context.d2"))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "docs/diagrams/c4-context.svg"), []byte(makeValidSVG(string(styleD2), string(ctxD2), "latest")), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep, "TOOLCHAIN_CONFIG"))
		assert.True(t, hasDiagCode(rep, "DIAGRAM_STALE"), "d2:latest SVG marker must still be rejected as DIAGRAM_STALE when mise.toml is missing")
	})
}

func TestCheck_EntrypointParityNonRuntimeIOAndGFMAnchors(t *testing.T) {
	t.Run("NonMainContainerEntrypointRejected", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		archPath := filepath.Join(tmp, defaultManifestPath)
		data, err := os.ReadFile(archPath)
		require.NoError(t, err)
		mutated := strings.Replace(string(data), "    entrypoint: cmd/worker", "    entrypoint: internal/entities", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(mutated), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep, "MANIFEST_SCHEMA"), "non-main entrypoint package must emit MANIFEST_SCHEMA")
	})

	t.Run("ToolingContainerOutsideNonRuntimeDirRejected", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		archPath := filepath.Join(tmp, defaultManifestPath)
		data, err := os.ReadFile(archPath)
		require.NoError(t, err)
		mutated := strings.Replace(string(data), "    role: runtime\n    description: Batch worker", "    role: tooling\n    description: Batch worker", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(mutated), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.True(t, hasDiagCode(rep, "MANIFEST_SCHEMA"), "role: tooling outside non-runtime dirs must emit MANIFEST_SCHEMA")
	})

	t.Run("NonRuntimeHelperExternalIONotFlagged", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		helper := filepath.Join(tmp, "tests/e2e/helper.go")
		require.NoError(t, os.MkdirAll(filepath.Dir(helper), 0755))
		require.NoError(t, os.WriteFile(helper, []byte("package e2e\nimport \"net/http\"\nfunc Ping() { _ = http.MethodGet }\n"), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.False(t, hasDiagCode(rep, "UNMAPPED_EXTERNAL_IO"), "tests/ helpers must not be flagged as unmapped production I/O: %+v", rep.Diagnostics)
	})

	t.Run("GFMHeadingAnchorsPreserveUnderscoreAndDoubleHyphen", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		docPath := filepath.Join(tmp, "docs/architecture.md")
		docBytes, err := os.ReadFile(docPath)
		require.NoError(t, err)
		docStr := string(docBytes) + "\n## Build & Test_Suite ##\n\nDetails.\n"
		require.NoError(t, os.WriteFile(docPath, []byte(docStr), 0644))

		archPath := filepath.Join(tmp, defaultManifestPath)
		data, err := os.ReadFile(archPath)
		require.NoError(t, err)
		mutated := strings.Replace(string(data), "  doc: docs/architecture.md#c4-level-1-system-context", "  doc: docs/architecture.md#build--test_suite", 1)
		require.NoError(t, os.WriteFile(archPath, []byte(mutated), 0644))

		rep, err := arch.Check(tmp, defaultManifestPath)
		require.NoError(t, err)
		assert.False(t, hasDiagCode(rep, "DOC_ANCHOR"), "GFM anchor #build--test_suite should resolve cleanly: %+v", rep.Diagnostics)
	})

	t.Run("InspectIncludesProductionGoFiles", func(t *testing.T) {
		tmp := writeValidTempRepo(t)
		rep, err := arch.Inspect(tmp, defaultManifestPath, "api", 50)
		require.NoError(t, err)
		var apiSnap *arch.PackageSnapshot
		for i := range rep.Packages {
			if rep.Packages[i].RelPath == "cmd/api" {
				apiSnap = &rep.Packages[i]
				break
			}
		}
		require.NotNil(t, apiSnap)
		assert.Equal(t, []string{"main.go"}, apiSnap.GoFiles)
	})
}
