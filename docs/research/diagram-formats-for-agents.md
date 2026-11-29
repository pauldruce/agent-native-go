# Diagram Formats for Coding Agents vs. Human Readers

* **Date:** 2026-11-28
* **Context:** Evidence gathered while choosing a single C4 diagram format for `go-pipeline-template` (`docs/arch.yaml` + D2 -> `.svg` vs. `.png` vs. inline Mermaid vs. LikeC4).

---

## 1. Question

When a repository stores C4 Level 1 and Level 2 architecture diagrams, which format gives coding agents the highest relationship-comprehension accuracy without hurting human readability or CI reliability?

---

## 2. Published Benchmark Evidence (Text Graph Syntax vs. Raster Images)

Recent evaluations of Vision-Language Models (VLMs) and LLMs on software diagrams show a consistent gap: **text graph syntax outperforms raster images for relational reasoning**, while raster images remain useful only for visual layout inspection.

| Benchmark / Study | Scope | Key Finding |
| :--- | :--- | :--- |
| **SADU** (*Software Architecture Diagram Understanding*, arXiv) | 154 curated software architecture diagrams; 2,431 QA tasks (counting, structural retrieval, visual relation reasoning) across Gemini, Claude, GPT, and Qwen | Top VLM reached **70.18%** accuracy (~72.85% with extra prompting); smaller models (`gpt-4o-mini`) dropped to **17.77%**. Dominant failure mode: tracking long arrows, arrow directions, and overlapping connectors in pixels. |
| **TextFlow** (*Beyond End-to-End VLMs: Leveraging Intermediate Text Representations for Superior Flowchart Understanding*, NAACL / arXiv) | **FlowVQA** benchmark; converts flowchart images into intermediate text syntax (Graphviz DOT, Mermaid, PlantUML) before LLM reasoning | Reasoning over intermediate structured text reached **82.74%** accuracy (and **88.23%** with programmatic graph queries), beating end-to-end VLMs reading raw PNGs. Explicit edge syntax (`A -> B`) performed best for multi-step traversal. |
| **GraphVLM / Visual Graph Benchmarks** | Directed/undirected graph comprehension rendered via Graphviz DOT | VLMs recognize text inside boxes (OCR) reliably but struggle with global topological connectivity, often guessing relationships from semantic priors rather than tracing actual lines. |
| **SVGenius / Reason-SVG** | Vector graphics (SVG) generation and comprehension | Raw SVG requires explicit spatial/structural reasoning because XML layout primitives (`<path>`, coordinates, styling) obscure logical edges compared to graph DSLs. |

---

## 3. Direct Local Observations in `go-pipeline-template`

Measurements and operational issues observed directly on this repository:

| Format | Observed Artifact Size / Runtime | Agent Behavior | Human / CI Trade-off |
| :--- | :--- | :--- | :--- |
| **Structured source** (`docs/arch.yaml`, `docs/diagrams/*.d2`) | `c4-containers.d2`: ~1.5 KB (~400 text tokens); `docs/arch.yaml`: ~5.4 KB | Direct, exact node-and-edge parsing by every LLM (multimodal or text-only). | Not a visual diagram for humans on its own. |
| **D2 -> `.svg`** | Text XML (often 50–300 KB because D2 embeds CSS and base64-encoded web fonts) | **Hazard if unignored**: `rg` and text-reading tools open `.svg` as raw text and ingest tens of thousands of tokens of XML/base64 noise. Mitigated by excluding `*.svg` in `.rgignore` and directing agents to `docs/arch.yaml` / `.d2`. | Native GitHub/GitLab/IDE rendering, text-diffable in Git, ELK auto-layout, no headless Chromium needed by `d2`. |
| **D2 -> `.png`** | `c4-context.png`: 302 KB; `c4-containers.png`: 427 KB | Automatically skipped by `rg`. Multimodal agents can inspect layout defects (e.g., caught invisible white actor text on white background in ~1k vision tokens), but text-only agents cannot read it and VLM edge-tracing accuracy lags text syntax. | Binary git diffs and merge conflicts; raster output varies byte-for-byte across macOS and Linux CI fonts, requiring `.d2` SHA-256 metadata checks instead of raw byte diffs. |
| **Inline Mermaid** | ~30–50 lines inside `docs/architecture.md` | Directly readable by all agents in ~300–500 tokens; zero external binary. | Weaker auto-layout than D2 ELK on denser graphs. |
| **LikeC4** (`docs/likec4/`) | 5 PNGs = ~3.3 MB total; required 104 MB Playwright Chromium download; hit stale Vite `.vite/deps` hang under `npx` | Rich interactive click-to-drill-down UI and sequence views for humans, but duplicates `docs/arch.yaml` and hardcodes L3/L4 links that conflict with live `gopls`. | Too heavy and brittle for a Go CI template pipeline. |

---

## 4. Decision Applied to `go-pipeline-template`

1. **Agents read source syntax, not rendered images**: Agents parse relationships from `docs/arch.yaml` and `docs/diagrams/*.d2` (and use `gopls` for L3/L4 Go code).
2. **Humans view D2 -> committed `.svg`**: Keeps D2's ELK layout quality, native GitHub/GitLab display, and text-diffable commits without binary `.png` bloat or cross-OS raster drift.
3. **Guard against SVG token noise**: Add `docs/diagrams/*.svg` to `.rgignore` and keep `AGENTS.md` explicit that agents should read `docs/arch.yaml` / `.d2` rather than `.svg` XML.
4. **Freshness check**: `arch check` verifies `.d2` matches `docs/arch.yaml` and `.svg` carries the matching `.d2` SHA-256 hash, so CI does not need to re-render or pixel-diff images.
5. **Retire competing toolchains**: Retire `docs/likec4/` and unused `mermaid-cli` from active maintenance.
6. **Future LikeC4 revisit criteria**: `go-pipeline-template` styles D2’s dark layout using `docs/diagrams/_style.d2` as the single styling file with zero styling hardcoded in Go. Revisit native LikeC4 CLI only if you later need interactive click-to-drill-down UI views, built-in framework/cloud icons, or already standardize on Node.js + Playwright in CI.
