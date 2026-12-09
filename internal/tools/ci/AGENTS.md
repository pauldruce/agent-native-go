# CI Tooling Conventions (`internal/tools/ci`)

- **Cohesive domain command groups**: each top-level `ci` command group lives in its own `internal/tools/ci/<pkg>` package exporting `NewCmd() *cobra.Command` (see [`README.md`](./README.md)). Group related verb actions (`wire` / `wire check`, `affected` / `affected test`, `codegen clean` / `codegen mocks-check`) as nested Cobra subcommands — do not create hollow wrapper packages.
- **Co-located tests required**: every command package under `internal/tools/ci/` (all subdirs except `shared`) must have at least one `*_test.go` file (enforced by `conventions_test.go`).
- **Reuse existing helpers**: call leaf package functions (e.g. `wire.RunWireCheck`, `codegen.CleanGenerated`, `shared.*`) rather than re-implementing subprocess/AST logic.
- **Vendor-neutral**: never hardcode `TEAMCITY_*`, `GITHUB_*`, `GITLAB_*`, or `##teamcity` strings.
