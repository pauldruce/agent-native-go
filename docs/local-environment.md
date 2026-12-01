# Local Environment and Cache Layout

This page documents workspace cache paths and sandbox settings for contributors and tools.

## Project-Local `.private/` Directory

The repository uses a `.private/` directory at the root for temporary workspace files and tool caches. Tools write inside the repository root instead of host user cache directories so builds work without manual environment variables inside restricted sandboxes.

[mise.toml](../mise.toml) configures these environment variables automatically under `[env]`:

| Variable | Value | Purpose |
| :--- | :--- | :--- |
| `GOCACHE` | `{{config_root}}/.private/go-build` | Go compiler and test result cache |
| `GOLANGCI_LINT_CACHE` | `{{config_root}}/.private/golangci-lint` | Linter result cache |
| `GOTELEMETRY` | `off` | Disables Go toolchain telemetry prompts |

`GOMODCACHE` stays on the host default path so offline sandboxes can read pre-downloaded modules without network access.

## Branch Switching and Exclusions

Go build and test caches are content-addressed. Switching branches does not corrupt `.private/go-build` because cache keys include compiler flags and source digests.

The `.private/` directory is excluded from repository operations across all tools:

- [.gitignore](../.gitignore) excludes `.private/` from `git status`, `git diff`, and `ci` git-change analysis.
- [.rgignore](../.rgignore) excludes `.private/` from ripgrep searches.
- Go AST walkers in `internal/tools/ci` skip dot-prefixed directories automatically.

Run commands through `mise run` or `mise exec -- <tool>` so these settings apply automatically. Run `rm -rf .private` to clear local caches.

## Workspace `gopls` MCP Plugin

The [.agents/plugins/agent-native-go-gopls/](../.agents/plugins/agent-native-go-gopls/plugin.json) bundle provides a project-scoped `gopls` MCP server via `mise -q exec -- gopls mcp` (`mcp_config.json` for Antigravity, `mcp.json` for Agent Plugins 1.0 clients).

- Antigravity and Agent Plugins 1.0 clients load the plugin automatically when this repository is the active workspace.
- `go_vulncheck` requires network access and fails in offline sandboxes; `go_diagnostics`, `go_file_context`, `go_package_api`, `go_rename_symbol`, `go_search`, and `go_workspace` run offline.
- When cloning this template into another repository opened in parallel, rename the plugin folder, `name` in `plugin.json`, and server key in `mcp_config.json` and `mcp.json` to avoid global name collisions.
