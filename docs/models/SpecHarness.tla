---------------------------- MODULE SpecHarness ----------------------------
(***************************************************************************)
(* Adversarial PlusCal model of the EP + Living Spec + Test + Commit       *)
(* harness. Toggle Guard* constants to FALSE in SpecHarness.cfg to run     *)
(* ablation and inspect 1-step sloppy-agent counterexamples on main.       *)
(***************************************************************************)
EXTENDS Naturals, FiniteSets

CONSTANTS
    GuardDuplicateID,   \* DUPLICATE_SPEC_ID
    GuardEPLifecycle,   \* EP_LIFECYCLE
    GuardSpecRef,       \* SPEC_REF_BROKEN
    GuardSpecUntested,  \* SPEC_UNTESTED
    GuardSpecSize,      \* SPEC_SIZE (<= 250 lines)
    GuardArchiveLink    \* ARCHIVE_LINK

(*--algorithm SpecHarness
variables
    epStatus         = "none",   \* "none" | "active" | "folded" | "rejected"
    epLoc            = "none",   \* "none" | "eps" | "archive"
    epReqs           = {},
    specReqs         = {},       \* active requirement IDs in docs/specs/
    specLines        = 40,
    specLinksArchive = FALSE,
    testTags         = {},       \* IDs tagged via // +ci:spec in *_test.go
    hasUntaggedTest  = FALSE,
    codeSynced       = TRUE,
    weakTest         = FALSE,
    committed        = FALSE;

define
    \* Deterministic Gate (`ci specs check`)
    SpecsCheckOK ==
        /\ (~GuardDuplicateID \/ epStatus # "active" \/ (epReqs \cap specReqs = {}))
        /\ (~GuardEPLifecycle \/ (
                /\ (epStatus \in {"folded", "rejected"} => epLoc = "archive")
                /\ (epStatus = "active" => epLoc = "eps")
           ))
        /\ (~GuardSpecRef \/ testTags \subseteq (specReqs \cup epReqs))
        /\ (~GuardSpecUntested \/ specReqs \subseteq testTags)
        /\ (~GuardSpecSize \/ specLines <= 250)
        /\ (~GuardArchiveLink \/ ~specLinksArchive)
end define;

begin
  Loop:
    while TRUE do
      either
        \* --- Happy Path: Activate EP ---
        await epStatus = "none";
        epStatus  := "active";
        epLoc     := "eps";
        epReqs    := {"CALC-004"};
        committed := FALSE;
      or
        \* --- Happy Path: Tag test with // +ci:spec ---
        await epStatus = "active";
        testTags  := testTags \cup {"CALC-004"};
        committed := FALSE;
      or
        \* --- Happy Path: Fold into docs/specs/ and archive EP ---
        await epStatus = "active" /\ "CALC-004" \in testTags /\ specLines + 20 <= 250;
        specReqs  := specReqs \cup epReqs;
        epReqs    := {};
        epStatus  := "folded";
        epLoc     := "archive";
        specLines := specLines + 20;
        committed := FALSE;
      or
        \* --- Fault: FoldWithoutArchiving (leaves EP active in docs/eps/) ---
        await epStatus = "active";
        specReqs  := specReqs \cup epReqs;
        committed := FALSE;
      or
        \* --- Fault: MarkFoldedInPlace (forgets to move to docs/eps/archive/) ---
        await epStatus = "active";
        epStatus  := "folded";
        committed := FALSE;
      or
        \* --- Fault: AddTestWithoutSpecTag ---
        await epStatus = "active";
        hasUntaggedTest := TRUE;
        committed       := FALSE;
      or
        \* --- Fault: TagTypoOrDeletedID ---
        testTags  := testTags \cup {"CALC-999"};
        committed := FALSE;
      or
        \* --- Fault: AppendSpecPastBudget ---
        specLines := 300;
        committed := FALSE;
      or
        \* --- Fault: LinkLivingSpecToArchive ---
        specLinksArchive := TRUE;
        committed        := FALSE;
      or
        \* --- Fault: HotfixCodeAndTestOnly (updates code + tagged test, skips docs/specs/) ---
        await specReqs # {};
        codeSynced := FALSE;
        committed  := FALSE;
      or
        \* --- Fault: AddWeakTaggedTest (tagged test has no real assertions) ---
        await epStatus = "active";
        testTags  := testTags \cup {"CALC-004"};
        committed := FALSE;
        weakTest  := TRUE;
        committed := FALSE;
      or
        \* --- Gate: CommitToMain ---
        await SpecsCheckOK;
        committed := TRUE;
      end either;
    end while;
end algorithm; *)

\* --- Safety Invariants on Committed State ---

NoDuplicateTruth ==
    committed => (epStatus # "active" \/ (epReqs \cap specReqs = {}))

CleanArchiveState ==
    committed =>
        /\ (epStatus \in {"folded", "rejected"} => epLoc = "archive")
        /\ (epStatus = "active" => epLoc = "eps")

NoBrokenSpecRefs ==
    committed => (testTags \subseteq (specReqs \cup epReqs))

EveryActiveReqLinked ==
    committed => (specReqs \subseteq testTags)

BoundedLivingSpecs ==
    committed => (specLines <= 250)

OneWayArchiveIsolation ==
    committed => ~specLinksArchive

\* Semantic invariants (expected to FAIL without stophook nomination + higher-model review):
CodeMatchesSpecProse ==
    committed => codeSynced

TestHasRealSignal ==
    committed => ~weakTest

=============================================================================
