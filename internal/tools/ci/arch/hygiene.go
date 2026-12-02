package arch

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
)

type ciIgnore struct {
	code   string
	reason string
}

// checkFileHygiene enforces FILE_SIZE and validates `// +ci:ignore <CODE> // <reason>` directives.
// It returns the set of package-relative directories with a valid `MISSING_TESTS` override.
func checkFileHygiene(root string, add func(code, subject, msg, hint string)) map[string]bool {
	ignoredMissingTests := make(map[string]bool)
	if err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "vendor" || name == "dist") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		content := string(data)
		for i, line := range strings.SplitN(content, "\n", 6) {
			if i < 5 && strings.Contains(line, "// Code generated ") {
				return nil
			}
		}

		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)

		ignoreFileSize := false
		for _, ig := range parseCIIgnores(content) {
			switch ig.code {
			case "FILE_SIZE", "MISSING_TESTS":
				if ig.reason == "" {
					add("INVALID_IGNORE", rel,
						fmt.Sprintf("+ci:ignore %s requires a '// <reason>' justification", ig.code),
						fmt.Sprintf("Use `// +ci:ignore %s // <reason>` with a non-empty explanation.", ig.code))
					continue
				}
				if ig.code == "FILE_SIZE" {
					ignoreFileSize = true
				} else {
					ignoredMissingTests[filepath.ToSlash(filepath.Dir(rel))] = true
				}
			default:
				add("INVALID_IGNORE", rel,
					fmt.Sprintf("hard invariant %q cannot be suppressed with +ci:ignore", ig.code),
					"Only FILE_SIZE and MISSING_TESTS may be suppressed with `// +ci:ignore`; fix the underlying invariant instead.")
			}
		}

		if ignoreFileSize {
			return nil
		}
		lines := strings.Count(content, "\n")
		if len(content) > 0 && content[len(content)-1] != '\n' {
			lines++
		}
		if lines > maxGoFileLines {
			add("FILE_SIZE", rel, fmt.Sprintf("Go file %s has %d lines (max %d)", rel, lines, maxGoFileLines), "Split cohesive responsibilities into sibling files in the same package (keep non-generated .go files <= 600 lines).")
		}
		return nil
	}); err != nil {
		add("FILE_SIZE", ".", fmt.Sprintf("cannot walk repository %s: %v", root, err), "Ensure repository directories and Go files are readable.")
	}
	return ignoredMissingTests
}

func parseCIIgnores(content string) []ciIgnore {
	var ignores []ciIgnore
	for line := range strings.SplitSeq(content, "\n") {
		after, ok := strings.CutPrefix(strings.TrimSpace(line), "// +ci:ignore")
		if !ok {
			continue
		}
		rest := strings.TrimSpace(after)
		codePart, reasonPart, hasReason := strings.Cut(rest, "//")
		code := strings.TrimSpace(codePart)
		reason := ""
		if hasReason {
			reason = strings.TrimSpace(reasonPart)
		}
		ignores = append(ignores, ciIgnore{code: code, reason: reason})
	}
	return ignores
}

func checkPackageTests(byRel map[string]shared.PackageInfo, ignoredPkgs map[string]bool, add func(code, subject, msg, hint string)) {
	for rel, pkg := range byRel {
		if len(pkg.GoFiles) == 0 || ignoredPkgs[rel] {
			continue
		}
		if !strings.HasPrefix(rel, "internal/adaptors/") &&
			!strings.HasPrefix(rel, "internal/usecases/") &&
			rel != "internal/dependencies" {
			continue
		}
		hasHandwrittenTest := slices.ContainsFunc(pkg.TestFiles, func(tf string) bool {
			return filepath.Base(tf) != "mockery_mocks_test.go"
		})
		if !hasHandwrittenTest {
			add("MISSING_TESTS", rel,
				fmt.Sprintf("package %q has production code without any unit tests", rel),
				fmt.Sprintf("Add a *_test.go file testing %s (generated mockery_mocks_test.go does not count).", rel))
		}
	}
}
