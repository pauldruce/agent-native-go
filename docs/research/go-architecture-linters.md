# Go Architecture Boundary Linters: Research & Comparison

* **Date:** 2026-11-28
* **Context:** Evidence gathered while selecting a single import-boundary authority for `go-pipeline-template` to replace duplicated rules across `internal/tools/ci/checkimports/checkimports.go` (14 Go rules) and `docs/arch.yaml` (`layers:`, 5 coarse rules).

---

## 1. Question

Should a layout-agnostic Go repository enforcing Clean Architecture boundaries rely on an open-source Go architecture linter (`go-arch-lint`, `golangci-lint` `depguard`, `arch-go`), a custom YAML-driven Go engine inside `docs/arch.yaml`, or hardcoded Go rules?

---

## 2. Ecosystem Comparison

| Tool | Mechanism | Config Format | Test-File (`_test.go`) Handling | Toolchain & IDE Notes |
| :--- | :--- | :--- | :--- | :--- |
| **`go-arch-lint`** (`fe3dback/go-arch-lint`) | Directed component/layer dependency graph (`canUse`, `mayDependOn`, vendor rules) | `.go-arch-lint.yml` | Requires explicit exclusion rules so `_test.go` fixtures/mocks inside domain/adaptor packages do not trigger false positives | Standalone binary (or Docker image); JetBrains IDE plugin available; source installs (`go install @latest`) track recent Go versions (Go 1.25+); includes "legalize/todo" workflow for legacy migrations |
| **`depguard`** (inside `golangci-lint`) | File-glob and import-path allow/deny string matching | `.golangci.yml` | Native `!$test` file filter excludes `_test.go` cleanly | Runs inside `golangci-lint` with native IDE squiggles; fast static checks; commonly used as a guard against AI agents importing outer-layer packages into domain/usecase code; verbose for multi-layer + mock matrices |
| **`arch-go`** | Import boundaries plus naming and function metrics | `arch-go.yml` | Configurable per-rule | Standalone CLI with JSON/HTML reports; smaller community footprint and lower adoption than `go-arch-lint` |
| **Custom Go checker** (`checkimports.go` or `docs/arch.yaml` engine) | `go list` / `go/packages` import evaluation | Go structs or `docs/arch.yaml` | Direct programmatic control over `Imports`, `TestImports`, and mock-package isolation | Zero extra CI binaries and unified CLI diagnostics, but team owns rule-engine maintenance and gets no built-in IDE plugin |

---

## 3. Specific Implications for `go-pipeline-template`

1. **Current state in this repo**:
   - `mise.toml` runs `go vet ./...`, not `golangci-lint`, so adopting either `go-arch-lint` or `golangci-lint` (`depguard`) adds one pinned linter binary to `mise.toml` and CI.
   - `internal/tools/ci/checkimports/checkimports.go` currently enforces 14 rules covering:
     - `pkg/...` isolation from `internal/...`
     - Production code (`cmd/...`, `internal/...`) isolation from `internal/tools/...`, `internal/mocks/...`, and `internal/testutil/...` (with test-file exemptions for mocks and testutil)
     - Clean Architecture layers (`entities` -> `usecases` -> isolated adaptor trees `calculator`, `updater`, `external`)
     - Leaf package isolation (`basic`, `verifier`) and per-adaptor `internal/mocks/...` isolation
2. **Boundary between `docs/arch.yaml` and the OSS linter**:
   - **OSS linter owns Go package-import boundaries** (layering, leaf isolation, mock rules, optional third-party vendor limits).
   - **`docs/arch.yaml` + `arch check` owns C4 L1/L2 and non-Go topology** (entrypoint coverage, external system mapping, doc `#anchor` integrity, reachability, system-test directives, and D2/SVG diagram freshness).
   - **Drift watchpoint**: Because component globs appear in both `docs/arch.yaml` (C4 containers/systems) and the linter config (`.go-arch-lint.yml` or `.golangci.yml`), package renames must keep both configs aligned.
3. **Choice between `go-arch-lint` and `depguard` (to finalize in design/drafting)**:
   - **`go-arch-lint`** matches Clean Architecture / Hexagonal component-graph rules natively and stays concise as layers grow, with the trade-off of managing `_test.go` exclusions and pinning a dedicated binary.
   - **`golangci-lint` (`depguard`)** bundles general Go linting + IDE squiggles + native `!$test` filtering in one standard tool, with the trade-off of more verbose flat allow/deny blocks for a 14-rule layer/mock matrix.

---

## 4. Decision Applied to `go-pipeline-template`

- **Adopted**: Pin an OSS Go architecture linter (`go-arch-lint` or `golangci-lint` `depguard`) in `mise.toml` as the single boundary-rule authority.
- **Retired**: Drop `layers:` from `docs/arch.yaml` and remove custom `internal/tools/ci/checkimports/` once all 14 existing boundary invariants (including test-file and mock-isolation rules) are verified under the chosen OSS linter.
