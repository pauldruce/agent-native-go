import jetbrains.buildServer.configs.kotlin.*
import jetbrains.buildServer.configs.kotlin.buildFeatures.commitStatusPublisher
import jetbrains.buildServer.configs.kotlin.buildFeatures.xmlReport
import jetbrains.buildServer.configs.kotlin.buildSteps.script
import jetbrains.buildServer.configs.kotlin.triggers.schedule
import jetbrains.buildServer.configs.kotlin.triggers.vcs

version = "2024.07"

project {
    description = "Production-grade Go CI Pipeline with Vendor-Neutral AST Test Selection and Multi-OS Fidelity Verification"

    params {
        param("env.CI", "true")
        param("env.CI_BASE_REF", "main")
    }

    buildType(SmartTrigger)
    buildType(PreBuildTestsLinux)
    buildType(PreBuildTestsMac)
    buildType(PreBuildTestsWindows)
    buildType(CompileBinaries)
    buildType(PostBuildTestsLinux)
    buildType(PostBuildTestsMac)
    buildType(PostBuildTestsWindows)
    buildType(SmartGatekeeper)
    buildType(NightlyFullRegression)

    buildTypesOrder = listOf(
        SmartTrigger,
        PreBuildTestsLinux,
        PreBuildTestsMac,
        PreBuildTestsWindows,
        CompileBinaries,
        PostBuildTestsLinux,
        PostBuildTestsMac,
        PostBuildTestsWindows,
        SmartGatekeeper,
        NightlyFullRegression
    )
}

// -----------------------------------------------------------------------------
// Tier 1: Smart Trigger & Planner (Linux Agent)
// -----------------------------------------------------------------------------

object SmartTrigger : BuildType({
    name = "Tier 1: Smart Trigger & Planner (Linux)"
    description = "Inspects git diff against base branch, runs architecture verification, and queues required builds"

    vcs {
        root(DslContext.settingsRoot)
    }

    triggers {
        vcs {
            triggerRules = """
                +:root=*
                -:.gitignore
            """.trimIndent()
        }
    }

    requirements {
        contains("teamcity.agent.jvm.os.name", "Linux")
    }

    artifactRules = "plan.json => ."

    steps {
        script {
            name = "Compute Execution Plan, Check Architecture & Queue Builds"
            scriptContent = """
                #!/usr/bin/env bash
                set -euo pipefail

                echo "==> Building CI Orchestrator..."
                go build -o /tmp/ci ./internal/tools/ci

                echo "==> Computing CI Execution Plan..."
                /tmp/ci plan --json > plan.json.tmp

                ARCH_OK=false
                if /tmp/ci arch check; then
                    ARCH_OK=true
                fi

                jq --argjson ok "${'$'}ARCH_OK" '. + {arch_ok: ${'$'}ok}' plan.json.tmp > plan.json
                rm -f plan.json.tmp
                cat plan.json

                HAS_CHANGES=${'$'}(jq -r .has_changes plan.json)
                if [ "${'$'}HAS_CHANGES" = "false" ]; then
                    echo "==> No code changes detected; queueing SmartGatekeeper with arch_ok=${'$'}ARCH_OK."
                    if [ "${'$'}ARCH_OK" = "true" ]; then
                        echo "##teamcity[buildStatus status='SUCCESS' text='No code changes detected and arch check passed.']"
                    fi
                fi

                SERVER_URL="%teamcity.serverUrl%"
                AUTH_USER="%teamcity.auth.userId%"
                AUTH_PASS="%teamcity.auth.password%"
                TRIGGER_BUILD_ID="%teamcity.build.id%"
                BRANCH="%teamcity.build.branch%"
                COMMIT_SHA="%build.vcs.number%"

                queue_build() {
                    local build_type_id="${'$'}1"
                    echo "--> Queueing required build configuration: ${'$'}build_type_id"
                    curl -fsS -u "${'$'}AUTH_USER:${'$'}AUTH_PASS" \
                        -X POST "${'$'}SERVER_URL/app/rest/buildQueue" \
                        -H "Content-Type: application/json" \
                        -H "Accept: application/json" \
                        -d "{
                            \"buildType\": {\"id\": \"${'$'}build_type_id\"},
                            \"branchName\": \"${'$'}BRANCH\",
                            \"properties\": {
                                \"property\": [
                                    {\"name\": \"env.TRIGGER_BUILD_ID\", \"value\": \"${'$'}TRIGGER_BUILD_ID\"},
                                    {\"name\": \"env.COMMIT_SHA\", \"value\": \"${'$'}COMMIT_SHA\"}
                                ]
                            }
                        }" > /dev/null
                }

                if [ "${'$'}HAS_CHANGES" = "true" ]; then
                    RUN_PRE_LINUX=${'$'}(jq -r .builds.pre_build_linux plan.json)
                    RUN_PRE_DARWIN=${'$'}(jq -r .builds.pre_build_darwin plan.json)
                    RUN_PRE_WINDOWS=${'$'}(jq -r .builds.pre_build_windows plan.json)
                    RUN_BUILD=${'$'}(jq -r .builds.compile_binaries plan.json)
                    RUN_POST_LINUX=${'$'}(jq -r .builds.post_build_linux plan.json)
                    RUN_POST_DARWIN=${'$'}(jq -r .builds.post_build_darwin plan.json)
                    RUN_POST_WINDOWS=${'$'}(jq -r .builds.post_build_windows plan.json)

                    if [ "${'$'}RUN_PRE_LINUX" = "true" ]; then queue_build "PreBuildTestsLinux"; fi
                    if [ "${'$'}RUN_PRE_DARWIN" = "true" ]; then queue_build "PreBuildTestsMac"; fi
                    if [ "${'$'}RUN_PRE_WINDOWS" = "true" ]; then queue_build "PreBuildTestsWindows"; fi
                    if [ "${'$'}ARCH_OK" = "true" ]; then
                        if [ "${'$'}RUN_POST_LINUX" = "true" ] || [ "${'$'}RUN_POST_DARWIN" = "true" ] || [ "${'$'}RUN_POST_WINDOWS" = "true" ]; then
                            if [ "${'$'}RUN_POST_LINUX" = "true" ]; then queue_build "PostBuildTestsLinux"; fi
                            if [ "${'$'}RUN_POST_DARWIN" = "true" ]; then queue_build "PostBuildTestsMac"; fi
                            if [ "${'$'}RUN_POST_WINDOWS" = "true" ]; then queue_build "PostBuildTestsWindows"; fi
                        elif [ "${'$'}RUN_BUILD" = "true" ]; then
                            queue_build "CompileBinaries"
                        fi
                    fi
                fi

                queue_build "SmartGatekeeper"
            """.trimIndent()
        }
    }
})

// -----------------------------------------------------------------------------
// Stage 1: Pre-Build Tests (Multi-OS Parallel)
// -----------------------------------------------------------------------------

open class PreBuildTestBase(osName: String, agentReq: String, extraStep: String = "") : BuildType({
    name = "Stage 1: Pre-Build Tests ($osName)"
    description = "Lints, verifies Clean Architecture boundaries, and runs unit tests on affected packages on $osName"

    vcs {
        root(DslContext.settingsRoot)
    }

    params {
        param("env.TEST_FORMAT", "teamcity")
    }

    requirements {
        contains("teamcity.agent.jvm.os.name", agentReq)
    }

    steps {
        script {
            name = "Run Stage 1 Pre-Build Pipeline"
            scriptContent = if (extraStep.isNotEmpty()) {
                "$extraStep && mise run ci:pre-build-test"
            } else {
                "mise run ci:pre-build-test"
            }
        }
    }

    features {
        xmlReport {
            reportType = xmlReport.XmlReportType.JUNIT
            rules = "report.xml"
        }
    }
})

object PreBuildTestsLinux : PreBuildTestBase("Linux", "Linux", "mise run wire:check")
object PreBuildTestsMac : PreBuildTestBase("macOS", "Mac OS X")
object PreBuildTestsWindows : PreBuildTestBase("Windows", "Windows")

// -----------------------------------------------------------------------------
// Stage 2: Cross-Compilation Build (Linux Only)
// -----------------------------------------------------------------------------

object CompileBinaries : BuildType({
    name = "Stage 2: Cross-Compilation Build (Linux)"
    description = "Compiles discovered runtime binaries for all platforms and generates SHA-256 checksums"

    vcs {
        root(DslContext.settingsRoot)
    }

    requirements {
        contains("teamcity.agent.jvm.os.name", "Linux")
    }

    artifactRules = "dist/* => dist/"

    steps {
        script {
            name = "Cross-Compile Binaries"
            scriptContent = "mise run ci:build"
        }
    }
})

// -----------------------------------------------------------------------------
// Stage 3: Post-Build System Fidelity Tests (Multi-OS Parallel)
// -----------------------------------------------------------------------------

open class PostBuildTestBase(osName: String, agentReq: String, needsChmod: Boolean) : BuildType({
    name = "Stage 3: Post-Build Fidelity Tests ($osName)"
    description = "Executes compiled target binaries on native host OS to verify runtime fidelity"

    vcs {
        root(DslContext.settingsRoot)
    }

    params {
        param("env.TEST_FORMAT", "teamcity")
    }

    requirements {
        contains("teamcity.agent.jvm.os.name", agentReq)
    }

    steps {
        script {
            name = "Run System Fidelity Tests"
            scriptContent = if (needsChmod) {
                "find dist -maxdepth 1 -type f ! -name 'checksums.sha256' -exec chmod +x {} + && mise run ci:post-build-test"
            } else {
                "mise run ci:post-build-test"
            }
        }
    }

    features {
        xmlReport {
            reportType = xmlReport.XmlReportType.JUNIT
            rules = "system-report.xml"
        }
    }

    dependencies {
        snapshot(CompileBinaries) {}
        artifacts(CompileBinaries) {
            buildRule = sameChainOrLastFinished()
            artifactRules = "dist/* => dist/"
        }
    }
})

object PostBuildTestsLinux : PostBuildTestBase("Linux", "Linux", true)
object PostBuildTestsMac : PostBuildTestBase("macOS", "Mac OS X", true)
object PostBuildTestsWindows : PostBuildTestBase("Windows", "Windows", false)

// -----------------------------------------------------------------------------
// Tier 3: Smart Gatekeeper (Reporting Back to GitHub)
// -----------------------------------------------------------------------------

object SmartGatekeeper : BuildType({
    name = "Tier 3: Smart Gatekeeper"
    description = "Verifies architecture check and completion of all required checks from plan.json and reports status back to GitHub"

    params {
        param("env.TRIGGER_BUILD_ID", "")
    }

    vcs {
        root(DslContext.settingsRoot)
    }

    requirements {
        contains("teamcity.agent.jvm.os.name", "Linux")
    }

    dependencies {
        snapshot(SmartTrigger) {}
        artifacts(SmartTrigger) {
            buildRule = sameChainOrLastFinished()
            artifactRules = "plan.json => ."
        }
    }

    steps {
        script {
            name = "Evaluate Required Checks & Gatekeeper Status"
            scriptContent = """
                #!/usr/bin/env bash
                set -euo pipefail

                if [ ! -f "plan.json" ]; then
                    echo "ERROR: plan.json artifact missing; failing closed."
                    exit 1
                fi

                ARCH_OK=${'$'}(jq -r .arch_ok plan.json)
                if [ "${'$'}ARCH_OK" != "true" ]; then
                    echo "ERROR: Architecture verification failed (arch_ok=${'$'}ARCH_OK)."
                    exit 1
                fi

                HAS_CHANGES=${'$'}(jq -r .has_changes plan.json)
                if [ "${'$'}HAS_CHANGES" = "false" ]; then
                    echo "No code changes detected and arch check passed. Gatekeeper PASSED."
                    exit 0
                fi

                CHECKS=${'$'}(jq -r '.required_checks | join(", ")' plan.json)
                echo "Required checks from Smart Trigger: ${'$'}CHECKS"

                SERVER_URL="%teamcity.serverUrl%"
                AUTH_USER="%teamcity.auth.userId%"
                AUTH_PASS="%teamcity.auth.password%"
                COMMIT_SHA="%build.vcs.number%"
                BRANCH="%teamcity.build.branch%"

                map_check_to_build_type() {
                    case "${'$'}1" in
                        pre-build-linux) echo "PreBuildTestsLinux" ;;
                        pre-build-darwin) echo "PreBuildTestsMac" ;;
                        pre-build-windows) echo "PreBuildTestsWindows" ;;
                        build-binaries) echo "CompileBinaries" ;;
                        post-build-linux) echo "PostBuildTestsLinux" ;;
                        post-build-darwin) echo "PostBuildTestsMac" ;;
                        post-build-windows) echo "PostBuildTestsWindows" ;;
                        *) return 1 ;;
                    esac
                }

                if [[ "${'$'}SERVER_URL" == http* ]]; then
                    FAILED=0
                    POLL_INTERVAL=${'$'}{GATE_POLL_INTERVAL:-5}
                    POLL_ATTEMPTS=${'$'}{GATE_POLL_ATTEMPTS:-120}
                    for chk in ${'$'}(jq -r '.required_checks[]' plan.json); do
                        bt=${'$'}(map_check_to_build_type "${'$'}chk") || { echo "ERROR: unknown check ${'$'}chk"; FAILED=1; continue; }
                        attempt=0
                        state=""
                        status="MISSING"
                        while [ ${'$'}attempt -lt ${'$'}POLL_ATTEMPTS ]; do
                            resp=${'$'}(curl -fsS -u "${'$'}AUTH_USER:${'$'}AUTH_PASS" \
                                -H "Accept: application/json" \
                                "${'$'}SERVER_URL/app/rest/builds?locator=buildType:(id:${'$'}bt),branch:${'$'}BRANCH,revision:${'$'}COMMIT_SHA,state:any,count:1" || true)
                            if [ -n "${'$'}resp" ]; then
                                state=${'$'}(printf '%s' "${'$'}resp" | jq -r '.build[0].state // "MISSING"')
                                status=${'$'}(printf '%s' "${'$'}resp" | jq -r '.build[0].status // "MISSING"')
                                if [ "${'$'}state" = "finished" ]; then
                                    break
                                fi
                            fi
                            attempt=${'$'}((attempt + 1))
                            if [ ${'$'}attempt -lt ${'$'}POLL_ATTEMPTS ] && [ "${'$'}POLL_INTERVAL" != "0" ]; then
                                sleep "${'$'}POLL_INTERVAL"
                            fi
                        done
                        echo "Checking ${'$'}chk (${'$'}bt): state=${'$'}state status=${'$'}status"
                        if [ "${'$'}state" != "finished" ] || [ "${'$'}status" != "SUCCESS" ]; then
                            echo "ERROR: Required check ${'$'}chk (${'$'}bt) did not succeed (state=${'$'}state, status=${'$'}status)"
                            FAILED=1
                        fi
                    done
                    if [ ${'$'}FAILED -ne 0 ]; then
                        exit 1
                    fi
                fi

                echo "All required checks passed. Gatekeeper PASSED."
            """.trimIndent()
        }
    }

    features {
        commitStatusPublisher {
            vcsRootExtId = DslContext.settingsRoot.id.value
            publisher = github {
                githubUrl = "https://api.github.com"
                authType = personalToken {
                    token = "%github.token%"
                }
            }
        }
    }
})

// -----------------------------------------------------------------------------
// Nightly / Release Full Regression Pipeline
// -----------------------------------------------------------------------------

object NightlyFullRegression : BuildType({
    name = "Nightly: Full Repository Regression"
    description = "Scheduled full build chain running 100% of packages across all operating systems"

    params {
        param("env.CI_RUN_ALL", "true")
        param("env.CI_PIPELINE_TYPE", "nightly")
        param("env.TEST_FORMAT", "teamcity")
    }

    vcs {
        root(DslContext.settingsRoot)
    }

    triggers {
        schedule {
            schedulingPolicy = daily {
                hour = 2
                minute = 0
            }
            triggerBuild = always()
            withPendingChangesOnly = false
        }
    }

    steps {
        script {
            name = "Run Full Regression Chain"
            scriptContent = "mise run ci:nightly"
        }
    }
})
