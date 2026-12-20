# ADR: EP Lifecycle, Living Specs & Formal Ablation Proof

- **Status**: Accepted
- **Date**: 2026-12-02

## Context

In workflows where Enhancement Proposals (EPs) carry a mini-spec that is folded into `docs/specs/`, five failure modes reliably appear over time:
1. **Forgotten folds**: Code ships, `docs/specs/` is updated, and the EP stays `active` in `docs/eps/`, creating competing sources of truth.
2. **Silent spec–code drift**: Hotfixes modify code and tests without updating `docs/specs/`.
3. **Append-only bloat**: Folding appends new sections instead of condensing superseded prose.
4. **Search pollution**: Archived EPs remain searchable in `docs/`, causing agents to act on stale requirements.
5. **Mid-development deadlock**: Requiring `// +ci:spec` tags to match `docs/specs/` before an active EP is folded blocks incremental testing.

To avoid inventing unnecessary ceremony, we modeled the state machine in three equivalent forms — **FizzBee** ([`spec-harness.fizz`](./models/spec-harness.fizz)), **PlusCal / TLA+** ([`SpecHarness.tla`](./models/SpecHarness.tla), [`SpecHarness.cfg`](./models/SpecHarness.cfg)), and **Quint** ([`spec-harness.qnt`](./models/spec-harness.qnt)) — and verified the same ablation matrix directly in Go via `TestSpecsCheck_AblationTable` in [`specs_test.go`](../internal/tools/ci/specs/specs_test.go).

## Core State Machine (PlusCal)

```tla
(*--algorithm SpecHarness
variables epStatus = "none", epLoc = "none", epReqs = {}, specReqs = {}, testTags = {};
begin
  Loop:
    while TRUE do
      either
        await epStatus = "none";
        epStatus := "active"; epLoc := "eps"; epReqs := {"CALC-004"};
      or
        await epStatus = "active";
        testTags := testTags \cup {"CALC-004"};
      or
        await epStatus = "active" /\ "CALC-004" \in testTags;
        specReqs := specReqs \cup epReqs; epReqs := {};
        epStatus := "folded"; epLoc := "archive";
      end either;
    end while;
end algorithm; *)
```

## Ablation Proof Matrix

Toggling any `Guard*` / `GUARD_*` flag to false in the models admits a 1-step sloppy-agent counterexample on `main`:

| Invariant | Sloppy Action | Closing Guard | Closed Deterministically? |
| :--- | :--- | :--- | :--- |
| **I1. `NoDuplicateTruth`** | `FoldWithoutArchiving` | `DUPLICATE_SPEC_ID` | **Yes** |
| **I2. `CleanArchiveState`** | `MarkFoldedInPlace` | `EP_LIFECYCLE` | **Yes** |
| **I3. `NoBrokenSpecRefs`** | `TagTypoOrDeletedID` | `SPEC_REF_BROKEN` | **Yes** |
| **I4. `EveryActiveReqLinked`** | `AddTestWithoutSpecTag` | `SPEC_UNTESTED` | **Yes** *(proves link exists)* |
| **I5. `BoundedLivingSpecs`** | `AppendSpecPastBudget` | `SPEC_SIZE` (`<= 250` lines) | **Partial** *(forces condensing)* |
| **I6. `OneWayArchiveIsolation`** | `LinkLivingSpecToArchive` | `ARCHIVE_LINK` | **Yes** |
| **I7. `CodeMatchesSpecProse`** | `HotfixCodeAndTestOnly` | `stophook` nomination + reviewer | **No** *(semantic)* |
| **I8. `TestHasRealSignal`** | `AddWeakTaggedTest` | Higher-model reviewer | **No** *(Goodhart's Law)* |

### Design Consequences
- **No mid-dev deadlock**: `// +ci:spec <ID>` resolves against `docs/specs/*.md` **or** `active` EPs in `docs/eps/*.md`.
- **Atomic fold + archive**: `DUPLICATE_SPEC_ID` forbids an ID from appearing in both an `active` EP and `docs/specs/`.
- **Archive quarantine**: `docs/eps/archive/` is listed in [`.rgignore`](../.rgignore) and `ARCHIVE_LINK` rejects links from `docs/specs/` into `docs/eps/archive/`.
- **One-shot stop-hook**: [`stophook.go`](../internal/tools/ci/stophook/stophook.go) stamps the base commit SHA (`HEAD`) rather than the mutable diff hash so obeying a review never re-triggers a review loop, and nominates a spec-freshness review whenever a `// +ci:spec`-tagged test changes without touching `docs/specs/`.

## Conventions

- **Living specs**: `docs/specs/<domain>.md`, `<= 250` lines (override: `<!-- +ci:ignore SPEC_SIZE // <reason> -->`), requirements written as `[PREFIX-SEMANTIC-SLUG]` or `[domain.feature.slug]` (max 40 chars, globally unique across all living specs and active EPs; legacy `[PREFIX-NNN]` IDs remain valid; append `(planned)` if not yet implemented).
- **EPs**: Collision-free filenames under `docs/eps/` — either ticket-keyed `<prefix>-<number>-<slug>.md` (e.g. `gh-2-history-limit.md`, `eng-142-history-limit.md`) or date-keyed `YYYY-MM-DD-<slug>.md` (e.g. `2026-12-10-history-limit.md`) for ticketless spikes/drafts — with leading YAML frontmatter (`id`, `status: draft|active|folded|rejected`, `target_spec`). When `folded` or `rejected`, move to `docs/eps/archive/`.
- **Test links**: Add `// +ci:spec <REQ-ID>` above Go test functions verifying that requirement.
- **Navigation**: Run `mise run spec:map` (`go run ./internal/tools/ci specs map`).
