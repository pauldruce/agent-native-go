package specs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/specs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func hasDiagCode(rep *specs.CheckReport, code string) bool {
	for _, d := range rep.Diagnostics {
		if d.Code == code {
			return true
		}
	}
	return false
}

func TestCheck_SpecsAndEPs(t *testing.T) {
	writeSpec := func(t *testing.T, tmp, rel, content string) {
		t.Helper()
		p := filepath.Join(tmp, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0755))
		require.NoError(t, os.WriteFile(p, []byte(content), 0644))
	}

	t.Run("ActiveEPAndTestTagResolvesWithoutDeadlock", func(t *testing.T) {
		tmp := t.TempDir()
		writeSpec(t, tmp, "docs/specs/ext.md", "# Ext\n- [EXT-001] Basic call\n- [EXT-002] Future call (planned)\n")
		writeSpec(t, tmp, "docs/eps/ep-001-json.md", "---\nid: EP-001\nstatus: active\ntarget_spec: docs/specs/ext.md\n---\n- [EXT-003] JSON output\n")
		writeSpec(t, tmp, "internal/adaptors/ext/client_test.go", "package ext_test\nimport \"testing\"\n// +ci:spec EXT-001 EXT-003\nfunc TestSmoke(t *testing.T) {}\n")

		rep := specs.Check(tmp)
		assert.True(t, rep.OK, "unexpected diagnostics: %+v", rep.Diagnostics)
	})

	t.Run("DuplicateSpecID", func(t *testing.T) {
		tmp := t.TempDir()
		writeSpec(t, tmp, "docs/specs/ext.md", "# Ext\n- [EXT-001] Basic call\n")
		writeSpec(t, tmp, "docs/eps/ep-001-dup.md", "---\nid: EP-001\nstatus: active\ntarget_spec: docs/specs/ext.md\n---\n- [EXT-001] Duplicate\n")
		writeSpec(t, tmp, "internal/adaptors/ext/client_test.go", "package ext_test\nimport \"testing\"\n// +ci:spec EXT-001\nfunc TestSmoke(t *testing.T) {}\n")

		rep := specs.Check(tmp)
		assert.False(t, rep.OK)
		assert.True(t, hasDiagCode(rep, "DUPLICATE_SPEC_ID"))
	})

	t.Run("EPLifecycle", func(t *testing.T) {
		tmp := t.TempDir()
		writeSpec(t, tmp, "docs/specs/ext.md", "# Ext\n")
		writeSpec(t, tmp, "docs/eps/ep-001.md", "---\nid: EP-001\nstatus: folded\ntarget_spec: docs/specs/ext.md\n---\n")
		writeSpec(t, tmp, "docs/eps/archive/ep-002.md", "---\nid: EP-002\nstatus: active\ntarget_spec: docs/specs/missing.md\n---\n")

		rep := specs.Check(tmp)
		assert.False(t, rep.OK)
		assert.True(t, hasDiagCode(rep, "EP_LIFECYCLE"))
	})

	t.Run("BrokenAndUntestedSpecRefs", func(t *testing.T) {
		tmp := t.TempDir()
		writeSpec(t, tmp, "docs/specs/ext.md", "# Ext\n- [EXT-001] Untested\n")
		writeSpec(t, tmp, "internal/adaptors/ext/client_test.go", "package ext_test\nimport \"testing\"\n// +ci:spec EXT-999\nfunc TestSmoke(t *testing.T) {}\n")

		rep := specs.Check(tmp)
		assert.False(t, rep.OK)
		assert.True(t, hasDiagCode(rep, "SPEC_REF_BROKEN"))
		assert.True(t, hasDiagCode(rep, "SPEC_UNTESTED"))
	})

	t.Run("SpecSizeIgnoreAndArchiveLink", func(t *testing.T) {
		tmp := t.TempDir()
		var buf strings.Builder
		buf.WriteString("# Ext\nSee [old](../eps/archive/ep-001.md)\n")
		for range 255 {
			buf.WriteString("line\n")
		}
		writeSpec(t, tmp, "docs/specs/ext.md", buf.String())

		rep := specs.Check(tmp)
		assert.False(t, rep.OK)
		assert.True(t, hasDiagCode(rep, "SPEC_SIZE"))
		assert.True(t, hasDiagCode(rep, "ARCHIVE_LINK"))

		writeSpec(t, tmp, "docs/specs/ext.md", "<!-- +ci:ignore SPEC_SIZE // reference matrix -->\n"+strings.ReplaceAll(buf.String(), "../eps/archive/ep-001.md", "./other.md"))
		repOK := specs.Check(tmp)
		assert.False(t, hasDiagCode(repOK, "SPEC_SIZE"))
		assert.False(t, hasDiagCode(repOK, "ARCHIVE_LINK"))

		writeSpec(t, tmp, "docs/specs/ext.md", "<!-- +ci:ignore SPEC_SIZE -->\n"+buf.String())
		repBadIgnore := specs.Check(tmp)
		assert.True(t, hasDiagCode(repBadIgnore, "INVALID_IGNORE"))
	})
}

func TestSpecsCheck_AblationTable(t *testing.T) {
	write := func(t *testing.T, root, rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0755))
		require.NoError(t, os.WriteFile(p, []byte(body), 0644))
	}

	cases := []struct {
		name     string
		files    map[string]string
		wantCode string
	}{
		{
			name: "I1_FoldWithoutArchiving",
			files: map[string]string{
				"docs/specs/ext.md":      "# Ext\n- [EXT-001] Folded\n",
				"docs/eps/ep-001.md":     "---\nid: EP-001\nstatus: active\ntarget_spec: docs/specs/ext.md\n---\n- [EXT-001] Folded\n",
				"internal/ext_test.go":   "package ext_test\n// +ci:spec EXT-001\n",
			},
			wantCode: "DUPLICATE_SPEC_ID",
		},
		{
			name: "I2_MarkFoldedInPlace",
			files: map[string]string{
				"docs/specs/ext.md":  "# Ext\n",
				"docs/eps/ep-001.md": "---\nid: EP-001\nstatus: folded\ntarget_spec: docs/specs/ext.md\n---\n",
			},
			wantCode: "EP_LIFECYCLE",
		},
		{
			name: "I3_TagTypoOrDeletedID",
			files: map[string]string{
				"docs/specs/ext.md":    "# Ext\n",
				"internal/ext_test.go": "package ext_test\n// +ci:spec EXT-999\n",
			},
			wantCode: "SPEC_REF_BROKEN",
		},
		{
			name: "I4_AddTestWithoutSpecTag",
			files: map[string]string{
				"docs/specs/ext.md":    "# Ext\n- [EXT-001] Unlinked\n",
				"internal/ext_test.go": "package ext_test\n",
			},
			wantCode: "SPEC_UNTESTED",
		},
		{
			name: "I5_AppendSpecPastBudget",
			files: map[string]string{
				"docs/specs/ext.md": strings.Repeat("line\n", 260),
			},
			wantCode: "SPEC_SIZE",
		},
		{
			name: "I6_LinkLivingSpecToArchive",
			files: map[string]string{
				"docs/specs/ext.md": "# Ext\nSee [old](../eps/archive/ep-001.md)\n",
			},
			wantCode: "ARCHIVE_LINK",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			for rel, body := range tc.files {
				write(t, tmp, rel, body)
			}
			rep := specs.Check(tmp)
			assert.False(t, rep.OK)
			assert.True(t, hasDiagCode(rep, tc.wantCode), "expected %s, got %+v", tc.wantCode, rep.Diagnostics)
		})
	}
}
