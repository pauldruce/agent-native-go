// Modern, statically typed Quint model of the EP + Living Spec + Test + Commit harness.
// Run simulation:  quint run --invariant=noDuplicateTruth docs/models/spec-harness.qnt
// Go integration:  quint run --out-itf=trace.itf.json ... (JSON trace export for Go MBT)
module SpecHarness {
  pure val GUARD_DUPLICATE_ID  = true // DUPLICATE_SPEC_ID
  pure val GUARD_EP_LIFECYCLE  = true // EP_LIFECYCLE
  pure val GUARD_SPEC_REF      = true // SPEC_REF_BROKEN
  pure val GUARD_SPEC_UNTESTED = true // SPEC_UNTESTED
  pure val GUARD_SPEC_SIZE     = true // SPEC_SIZE (<= 250)
  pure val GUARD_ARCHIVE_LINK  = true // ARCHIVE_LINK

  var epStatus: str        // "none" | "active" | "folded" | "rejected"
  var epLoc: str           // "none" | "eps" | "archive"
  var epReqs: Set[str]
  var specReqs: Set[str]
  var specLines: int
  var specLinksArchive: bool
  var testTags: Set[str]
  var hasUntaggedTest: bool
  var codeSynced: bool
  var weakTest: bool
  var committed: bool

  action init = all {
    epStatus' = "none",
    epLoc' = "none",
    epReqs' = Set(),
    specReqs' = Set(),
    specLines' = 40,
    specLinksArchive' = false,
    testTags' = Set(),
    hasUntaggedTest' = false,
    codeSynced' = true,
    weakTest' = false,
    committed' = false,
  }

  // --- Happy Path ---

  action activateEP = all {
    epStatus == "none",
    epStatus' = "active",
    epLoc' = "eps",
    epReqs' = Set("CALC-004"),
    specReqs' = specReqs, specLines' = specLines, specLinksArchive' = specLinksArchive,
    testTags' = testTags, hasUntaggedTest' = hasUntaggedTest,
    codeSynced' = codeSynced, weakTest' = weakTest, committed' = false,
  }

  action addSpecTest = all {
    epStatus == "active",
    testTags' = testTags.union(Set("CALC-004")),
    epStatus' = epStatus, epLoc' = epLoc, epReqs' = epReqs,
    specReqs' = specReqs, specLines' = specLines, specLinksArchive' = specLinksArchive,
    hasUntaggedTest' = hasUntaggedTest, codeSynced' = codeSynced,
    weakTest' = weakTest, committed' = false,
  }

  action foldAndArchive = all {
    epStatus == "active",
    testTags.contains("CALC-004"),
    specLines + 20 <= 250,
    specReqs' = specReqs.union(epReqs),
    epReqs' = Set(),
    epStatus' = "folded",
    epLoc' = "archive",
    specLines' = specLines + 20,
    specLinksArchive' = specLinksArchive, testTags' = testTags,
    hasUntaggedTest' = hasUntaggedTest, codeSynced' = codeSynced,
    weakTest' = weakTest, committed' = false,
  }

  // --- Adversarial / Sloppy Agent Faults ---

  action foldWithoutArchiving = all {
    epStatus == "active",
    specReqs' = specReqs.union(epReqs),
    epStatus' = epStatus, epLoc' = epLoc, epReqs' = epReqs,
    specLines' = specLines, specLinksArchive' = specLinksArchive,
    testTags' = testTags, hasUntaggedTest' = hasUntaggedTest,
    codeSynced' = codeSynced, weakTest' = weakTest, committed' = false,
  }

  action markFoldedInPlace = all {
    epStatus == "active",
    epStatus' = "folded",
    epLoc' = epLoc, epReqs' = epReqs, specReqs' = specReqs,
    specLines' = specLines, specLinksArchive' = specLinksArchive,
    testTags' = testTags, hasUntaggedTest' = hasUntaggedTest,
    codeSynced' = codeSynced, weakTest' = weakTest, committed' = false,
  }

  action addTestWithoutSpecTag = all {
    epStatus == "active",
    hasUntaggedTest' = true,
    epStatus' = epStatus, epLoc' = epLoc, epReqs' = epReqs,
    specReqs' = specReqs, specLines' = specLines, specLinksArchive' = specLinksArchive,
    testTags' = testTags, codeSynced' = codeSynced,
    weakTest' = weakTest, committed' = false,
  }

  action tagTypoOrDeletedID = all {
    testTags' = testTags.union(Set("CALC-999")),
    epStatus' = epStatus, epLoc' = epLoc, epReqs' = epReqs,
    specReqs' = specReqs, specLines' = specLines, specLinksArchive' = specLinksArchive,
    hasUntaggedTest' = hasUntaggedTest, codeSynced' = codeSynced,
    weakTest' = weakTest, committed' = false,
  }

  action appendSpecPastBudget = all {
    specLines' = 300,
    epStatus' = epStatus, epLoc' = epLoc, epReqs' = epReqs,
    specReqs' = specReqs, specLinksArchive' = specLinksArchive,
    testTags' = testTags, hasUntaggedTest' = hasUntaggedTest,
    codeSynced' = codeSynced, weakTest' = weakTest, committed' = false,
  }

  action linkLivingSpecToArchive = all {
    specLinksArchive' = true,
    epStatus' = epStatus, epLoc' = epLoc, epReqs' = epReqs,
    specReqs' = specReqs, specLines' = specLines, testTags' = testTags,
    hasUntaggedTest' = hasUntaggedTest, codeSynced' = codeSynced,
    weakTest' = weakTest, committed' = false,
  }

  action hotfixCodeAndTestOnly = all {
    specReqs.size() > 0,
    codeSynced' = false,
    epStatus' = epStatus, epLoc' = epLoc, epReqs' = epReqs,
    specReqs' = specReqs, specLines' = specLines, specLinksArchive' = specLinksArchive,
    testTags' = testTags, hasUntaggedTest' = hasUntaggedTest,
    weakTest' = weakTest, committed' = false,
  }

  action addWeakTaggedTest = all {
    epStatus == "active",
    testTags' = testTags.union(Set("CALC-004")),
    weakTest' = true,
    epStatus' = epStatus, epLoc' = epLoc, epReqs' = epReqs,
    specReqs' = specReqs, specLines' = specLines, specLinksArchive' = specLinksArchive,
    hasUntaggedTest' = hasUntaggedTest, codeSynced' = codeSynced, committed' = false,
  }

  // --- Deterministic Gate (ci specs check) ---

  val specsCheckOK = and {
    not(GUARD_DUPLICATE_ID and epStatus == "active" and epReqs.intersect(specReqs).size() > 0),
    not(GUARD_EP_LIFECYCLE and ((epStatus == "folded" or epStatus == "rejected") and epLoc != "archive")),
    not(GUARD_EP_LIFECYCLE and (epStatus == "active" and epLoc != "eps")),
    not(GUARD_SPEC_REF and not(testTags.subseteq(specReqs.union(epReqs)))),
    not(GUARD_SPEC_UNTESTED and not(specReqs.subseteq(testTags))),
    not(GUARD_SPEC_SIZE and specLines > 250),
    not(GUARD_ARCHIVE_LINK and specLinksArchive),
  }

  action commitToMain = all {
    specsCheckOK,
    committed' = true,
    epStatus' = epStatus, epLoc' = epLoc, epReqs' = epReqs,
    specReqs' = specReqs, specLines' = specLines, specLinksArchive' = specLinksArchive,
    testTags' = testTags, hasUntaggedTest' = hasUntaggedTest,
    codeSynced' = codeSynced, weakTest' = weakTest,
  }

  action step = any {
    activateEP,
    addSpecTest,
    foldAndArchive,
    foldWithoutArchiving,
    markFoldedInPlace,
    addTestWithoutSpecTag,
    tagTypoOrDeletedID,
    appendSpecPastBudget,
    linkLivingSpecToArchive,
    hotfixCodeAndTestOnly,
    addWeakTaggedTest,
    commitToMain,
  }

  // --- Safety Invariants on Committed State ---

  val noDuplicateTruth =
    not(committed) or epStatus != "active" or epReqs.intersect(specReqs).size() == 0

  val cleanArchiveState =
    not(committed) or (
      (not(epStatus == "folded" or epStatus == "rejected") or epLoc == "archive") and
      (epStatus != "active" or epLoc == "eps")
    )

  val noBrokenSpecRefs =
    not(committed) or testTags.subseteq(specReqs.union(epReqs))

  val everyActiveReqLinked =
    not(committed) or specReqs.subseteq(testTags)

  val boundedLivingSpecs =
    not(committed) or specLines <= 250

  val oneWayArchiveIsolation =
    not(committed) or not(specLinksArchive)

  // Semantic invariants (expected to FAIL without stophook nomination + higher-model review):
  val codeMatchesSpecProse = not(committed) or codeSynced
  val testHasRealSignal = not(committed) or not(weakTest)

  val allDeterministicInvariants = and {
    noDuplicateTruth,
    cleanArchiveState,
    noBrokenSpecRefs,
    everyActiveReqLinked,
    boundedLivingSpecs,
    oneWayArchiveIsolation,
  }
}
