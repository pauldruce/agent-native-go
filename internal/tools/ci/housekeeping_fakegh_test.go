package main_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
	"github.com/stretchr/testify/require"
)

type ghRoute struct {
	Status   int    `json:"status,omitempty"`
	Body     string `json:"body"`
	Stderr   string `json:"stderr,omitempty"`
	ExitCode int    `json:"exit_code,omitempty"`
}

type ghCall struct {
	Method   string            `json:"method"`
	Endpoint string            `json:"endpoint"`
	Fields   map[string]string `json:"fields"`
}

type fakeGH struct {
	binDir  string
	logFile string
}

func requireHousekeepingTools(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not installed; skipping housekeeping shell evaluation")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed; skipping housekeeping shell evaluation")
	}
}

func readWorkflowFile(t *testing.T) ([]byte, string) {
	t.Helper()
	root := shared.FindModuleRoot()
	raw, err := os.ReadFile(filepath.Join(root, ".github/workflows/pr-housekeeping.yml"))
	require.NoError(t, err)
	return raw, string(raw)
}

func extractMarkedScript(t *testing.T, doc, beginMarker, endMarker string) string {
	t.Helper()
	_, afterBegin, foundBegin := strings.Cut(doc, beginMarker)
	require.True(t, foundBegin, "missing %s marker", beginMarker)
	body, _, foundEnd := strings.Cut(afterBegin, endMarker)
	require.True(t, foundEnd, "missing %s marker", endMarker)

	lines := strings.Split(strings.Trim(body, "\n"), "\n")
	minIndent := -1
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if minIndent < 0 || indent < minIndent {
			minIndent = indent
		}
	}
	prefix := ""
	if minIndent > 0 {
		prefix = strings.Repeat(" ", minIndent)
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, strings.TrimPrefix(line, prefix))
	}
	return strings.Join(out, "\n")
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func newFakeGH(t *testing.T, routes map[string]ghRoute) *fakeGH {
	t.Helper()
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	require.NoError(t, os.MkdirAll(binDir, 0755))

	routesFile := filepath.Join(tmp, "routes.json")
	routesJSON, err := json.Marshal(routes)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(routesFile, routesJSON, 0600))

	logFile := filepath.Join(tmp, "calls.jsonl")

	const shim = `#!/usr/bin/env bash
set -euo pipefail

method="GET"
include_headers=0
endpoint=""
fields="{}"

while [ $# -gt 0 ]; do
  case "$1" in
    api|--paginate) shift ;;
    -i) include_headers=1; shift ;;
    -X) method="$2"; shift 2 ;;
    -f)
      kv="$2"
      key="${kv%%=*}"
      val="${kv#*=}"
      fields=$(jq -cn --argjson f "$fields" --arg k "$key" --arg v "$val" '$f + {($k): $v}')
      shift 2
      ;;
    *) endpoint="$1"; shift ;;
  esac
done

jq -cn --arg m "$method" --arg e "$endpoint" --argjson f "$fields" '{method:$m, endpoint:$e, fields:$f}' >> "$FAKE_GH_LOG"

route_key="${method} ${endpoint}"
if ! jq -e --arg k "$route_key" 'has($k)' "$FAKE_GH_ROUTES" >/dev/null; then
  printf 'unexpected gh call: %s\n' "$route_key" >&2
  exit 2
fi

status=$(jq -r --arg k "$route_key" '.[$k].status // 0' "$FAKE_GH_ROUTES")
stderr_msg=$(jq -r --arg k "$route_key" '.[$k].stderr // ""' "$FAKE_GH_ROUTES")
body=$(jq -r --arg k "$route_key" '.[$k].body // ""' "$FAKE_GH_ROUTES")
exit_code=$(jq -r --arg k "$route_key" '.[$k].exit_code // 0' "$FAKE_GH_ROUTES")

if [ -n "$stderr_msg" ]; then
  printf '%s\n' "$stderr_msg" >&2
fi
if [ "$include_headers" -eq 1 ] && [ "$status" -gt 0 ]; then
  printf 'HTTP/2.0 %s Status\r\n\r\n' "$status"
fi
if [ -n "$body" ]; then
  printf '%s' "$body"
fi
exit "$exit_code"
`
	ghPath := filepath.Join(binDir, "gh")
	wrapper := fmt.Sprintf("#!/usr/bin/env bash\nFAKE_GH_ROUTES=%q FAKE_GH_LOG=%q exec bash %q \"$@\"\n",
		routesFile, logFile, filepath.Join(tmp, "shim.sh"))
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "shim.sh"), []byte(shim), 0755))
	require.NoError(t, os.WriteFile(ghPath, []byte(wrapper), 0755))

	return &fakeGH{binDir: binDir, logFile: logFile}
}

func (f *fakeGH) run(script string, extraEnv ...string) (string, error) {
	cmd := exec.Command("bash", "-c", script)
	env := append(
		os.Environ(),
		"PATH="+f.binDir+":"+os.Getenv("PATH"),
		"REPO=owner/repo",
		"GH_TOKEN=fake-token",
	)
	env = append(env, extraEnv...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (f *fakeGH) calls(t *testing.T) []ghCall {
	t.Helper()
	data, err := os.ReadFile(f.logFile)
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)

	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil
	}
	lines := strings.Split(trimmed, "\n")
	out := make([]ghCall, 0, len(lines))
	for _, line := range lines {
		var c ghCall
		require.NoError(t, json.Unmarshal([]byte(line), &c))
		out = append(out, c)
	}
	return out
}

func (f *fakeGH) mutatingCalls(t *testing.T) []ghCall {
	t.Helper()
	var out []ghCall
	for _, c := range f.calls(t) {
		if c.Method != "GET" {
			out = append(out, c)
		}
	}
	return out
}
