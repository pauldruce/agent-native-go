package arch_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/arch"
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
	writeFile("internal/adaptors/ext/client_test.go", "package ext_test\nimport \"testing\"\nfunc TestExt(t *testing.T) {}\n")
	writeFile("internal/adaptors/unused/unused.go", "package unused\nfunc Orphan() {}\n")
	writeFile("internal/adaptors/unused/unused_test.go", "package unused_test\nimport \"testing\"\nfunc TestUnused(t *testing.T) {}\n")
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

func mutateManifest(t *testing.T, root string, fn func(string) string) {
	t.Helper()
	archPath := filepath.Join(root, defaultManifestPath)
	data, err := os.ReadFile(archPath)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(archPath, []byte(fn(string(data))), 0644))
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
