package dependencies

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

type ResolvedTool struct {
	ToolID       string
	Version      string
	BinaryPath   string
	Found        bool
	Source       string
	CheckedPaths []string
}

// Resolve identifies an external binary matching the requested tool ID and version.
// Resolution precedence prioritizes explicit environment overrides, then version-tagged
// PATH binaries, followed by platform-standard installation paths, and finally canonical
// binary names in PATH if the requested version is latest or matches runtime inspection.
func Resolve(toolID, version string) ResolvedTool {
	var checkedPaths []string

	if isLatest(version) {
		if res, paths, ok := resolveLatest(toolID, version, checkedPaths); ok {
			return res
		} else {
			checkedPaths = paths
		}
	}

	if res, paths, ok := resolveFromEnv(toolID, version, checkedPaths); ok {
		return res
	} else {
		checkedPaths = paths
	}

	if res, paths, ok := resolveFromPath(toolID, version, checkedPaths); ok {
		return res
	} else {
		checkedPaths = paths
	}

	if res, paths, ok := resolveFromCatalog(toolID, version, checkedPaths); ok {
		return res
	} else {
		checkedPaths = paths
	}

	if res, paths, ok := resolveCanonicalPath(toolID, version, checkedPaths); ok {
		return res
	} else {
		checkedPaths = paths
	}

	return ResolvedTool{
		ToolID:       toolID,
		Version:      version,
		BinaryPath:   "",
		Found:        false,
		Source:       "missing",
		CheckedPaths: checkedPaths,
	}
}

func resolveLatest(toolID, version string, checkedPaths []string) (ResolvedTool, []string, bool) {
	spec, ok := Catalog[toolID]
	if !ok || len(spec.Versions) == 0 {
		return ResolvedTool{}, checkedPaths, false
	}
	for i := len(spec.Versions) - 1; i >= 0; i-- {
		v := spec.Versions[i]
		if strings.EqualFold(v, "latest") {
			continue
		}
		candidate := Resolve(toolID, v)
		if candidate.Found {
			candidate.Version = version
			return candidate, checkedPaths, true
		}
		checkedPaths = append(checkedPaths, candidate.CheckedPaths...)
	}
	return ResolvedTool{}, checkedPaths, false
}

func resolveFromEnv(toolID, version string, checkedPaths []string) (ResolvedTool, []string, bool) {
	envKeys := []string{
		fmt.Sprintf("%s_%s_BIN", sanitizeEnvName(toolID), sanitizeEnvName(version)),
	}
	if rawKey := fmt.Sprintf("%s_%s_BIN", sanitizeEnvName(toolID), version); rawKey != envKeys[0] {
		envKeys = append(envKeys, rawKey)
	}

	for _, key := range envKeys {
		if envVal := os.Getenv(key); envVal != "" {
			checkedPaths = append(checkedPaths, envVal)
			if isExecutableFile(envVal) {
				return ResolvedTool{
					ToolID:       toolID,
					Version:      version,
					BinaryPath:   envVal,
					Found:        true,
					Source:       "env",
					CheckedPaths: checkedPaths,
				}, checkedPaths, true
			}
		}
	}
	return ResolvedTool{}, checkedPaths, false
}

func resolveFromPath(toolID, version string, checkedPaths []string) (ResolvedTool, []string, bool) {
	versionedName := strings.ToLower(fmt.Sprintf("%s-%s", toolID, version))
	if binPath, err := exec.LookPath(versionedName); err == nil {
		checkedPaths = append(checkedPaths, binPath)
		return ResolvedTool{
			ToolID:       toolID,
			Version:      version,
			BinaryPath:   binPath,
			Found:        true,
			Source:       "path",
			CheckedPaths: checkedPaths,
		}, checkedPaths, true
	}
	return ResolvedTool{}, checkedPaths, false
}

func resolveFromCatalog(toolID, version string, checkedPaths []string) (ResolvedTool, []string, bool) {
	spec, ok := Catalog[toolID]
	if !ok {
		return ResolvedTool{}, checkedPaths, false
	}
	paths, ok := spec.DefaultPaths[runtime.GOOS]
	if !ok {
		return ResolvedTool{}, checkedPaths, false
	}
	for _, p := range paths {
		if strings.Contains(p, "%s") {
			p = fmt.Sprintf(p, version)
		}
		expanded := expandPath(p)
		checkedPaths = append(checkedPaths, expanded)
		if isExecutableFile(expanded) {
			return ResolvedTool{
				ToolID:       toolID,
				Version:      version,
				BinaryPath:   expanded,
				Found:        true,
				Source:       "default-path",
				CheckedPaths: checkedPaths,
			}, checkedPaths, true
		}
	}
	return ResolvedTool{}, checkedPaths, false
}

func resolveCanonicalPath(toolID, version string, checkedPaths []string) (ResolvedTool, []string, bool) {
	canonicalName := strings.ToLower(toolID)
	binPath, err := exec.LookPath(canonicalName)
	if err != nil {
		return ResolvedTool{}, checkedPaths, false
	}
	if isLatest(version) {
		checkedPaths = append(checkedPaths, binPath)
		return ResolvedTool{
			ToolID:       toolID,
			Version:      version,
			BinaryPath:   binPath,
			Found:        true,
			Source:       "canonical-path",
			CheckedPaths: checkedPaths,
		}, checkedPaths, true
	}

	out := queryVersion(binPath)
	if out != "" && versionMatches(out, version) {
		checkedPaths = append(checkedPaths, binPath)
		return ResolvedTool{
			ToolID:       toolID,
			Version:      version,
			BinaryPath:   binPath,
			Found:        true,
			Source:       "canonical-path",
			CheckedPaths: checkedPaths,
		}, checkedPaths, true
	}
	checkedPaths = append(checkedPaths, binPath)
	return ResolvedTool{}, checkedPaths, false
}

func ResolveAll() []ResolvedTool {
	toolIDs := make([]string, 0, len(Catalog))
	for id := range Catalog {
		toolIDs = append(toolIDs, id)
	}
	sort.Strings(toolIDs)

	var resolved []ResolvedTool
	for _, id := range toolIDs {
		spec := Catalog[id]
		for _, ver := range spec.Versions {
			resolved = append(resolved, Resolve(id, ver))
		}
	}
	return resolved
}

func sanitizeEnvName(s string) string {
	s = strings.ToUpper(s)
	var b strings.Builder
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	return b.String()
}

func expandPath(path string) string {
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	} else if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			path = home
		}
	}
	if strings.Contains(path, "%USERPROFILE%") {
		if home := os.Getenv("USERPROFILE"); home != "" {
			path = strings.ReplaceAll(path, "%USERPROFILE%", home)
		} else if home, err := os.UserHomeDir(); err == nil {
			path = strings.ReplaceAll(path, "%USERPROFILE%", home)
		}
	}
	return filepath.Clean(path)
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(path))
		return ext == ".exe" || ext == ".cmd" || ext == ".bat" || ext == ".com"
	}
	return info.Mode().Perm()&0111 != 0
}

func queryVersion(binPath string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	for _, flag := range []string{"--version", "-version", "-v", "version"} {
		cmd := exec.CommandContext(ctx, binPath, flag)
		out, err := cmd.CombinedOutput()
		trimmed := strings.TrimSpace(string(out))
		if err == nil && len(trimmed) > 0 {
			return trimmed
		}
	}
	return ""
}

func versionMatches(output, version string) bool {
	return strings.Contains(strings.ToLower(output), strings.ToLower(version))
}

func isLatest(version string) bool {
	return version == "" || strings.EqualFold(version, "latest")
}
