package arch

import (
	"sort"
	"strings"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
)

func loadTargetPackages(root string) (shared.GoModInfo, []shared.PackageInfo, error) {
	modInfo, err := shared.ReadGoMod(root)
	if err != nil {
		return shared.GoModInfo{}, nil, err
	}
	pkgs, err := shared.LoadModulePackagesForTargets(root, shared.DefaultBuildTargets)
	if err != nil {
		return shared.GoModInfo{}, nil, err
	}
	return modInfo, pkgs, nil
}

func indexPackagesByRel(modPath string, pkgs []shared.PackageInfo) map[string]shared.PackageInfo {
	m := make(map[string]shared.PackageInfo, len(pkgs))
	for _, p := range pkgs {
		m[shared.RelImportPath(modPath, p.ImportPath)] = p
	}
	return m
}

func reachablePackages(modPath string, byRel map[string]shared.PackageInfo, entrypoint string) map[string]bool {
	visited := make(map[string]bool)
	if _, ok := byRel[entrypoint]; !ok {
		return visited
	}
	queue := []string{entrypoint}
	visited[entrypoint] = true
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		p, ok := byRel[curr]
		if !ok {
			continue
		}
		for _, imp := range p.Imports {
			if imp != modPath && !strings.HasPrefix(imp, modPath+"/") {
				continue
			}
			impRel := shared.RelImportPath(modPath, imp)
			if visited[impRel] {
				continue
			}
			if _, exists := byRel[impRel]; exists {
				visited[impRel] = true
				queue = append(queue, impRel)
			}
		}
	}
	return visited
}

func sortedPackagesFromSet(byRel map[string]shared.PackageInfo, set map[string]bool) []shared.PackageInfo {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]shared.PackageInfo, 0, len(keys))
	for _, k := range keys {
		if p, ok := byRel[k]; ok {
			out = append(out, p)
		}
	}
	return out
}

func containersReachingAny(containers []Container, reach map[string]map[string]bool, modPath string, pkgs []shared.PackageInfo) []string {
	var owners []string
	for _, c := range containers {
		r := reach[c.ID]
		for _, p := range pkgs {
			if r[shared.RelImportPath(modPath, p.ImportPath)] {
				owners = append(owners, c.ID)
				break
			}
		}
	}
	sort.Strings(owners)
	return owners
}

func buildReverseDeps(modPath string, pkgs []shared.PackageInfo) map[string][]string {
	rev := make(map[string][]string)
	for _, p := range pkgs {
		srcRel := shared.RelImportPath(modPath, p.ImportPath)
		for _, imp := range p.Imports {
			if imp == modPath || strings.HasPrefix(imp, modPath+"/") {
				impRel := shared.RelImportPath(modPath, imp)
				rev[impRel] = append(rev[impRel], srcRel)
			}
		}
	}
	for k := range rev {
		sort.Strings(rev[k])
	}
	return rev
}

func buildSnapshots(modPath string, pkgs []shared.PackageInfo, revDeps map[string][]string) []PackageSnapshot {
	snaps := make([]PackageSnapshot, 0, len(pkgs))
	for _, p := range pkgs {
		rel := shared.RelImportPath(modPath, p.ImportPath)
		var internalImps []string
		for _, imp := range p.Imports {
			if imp == modPath || strings.HasPrefix(imp, modPath+"/") {
				internalImps = append(internalImps, shared.RelImportPath(modPath, imp))
			}
		}
		sort.Strings(internalImps)
		snaps = append(snaps, PackageSnapshot{
			ImportPath:      p.ImportPath,
			RelPath:         rel,
			PackageName:     p.PackageName,
			GoFiles:         p.GoFiles,
			InternalImports: internalImps,
			ImportedBy:      revDeps[rel],
			TestFiles:       p.TestFiles,
		})
	}
	return snaps
}

func limitPackages(pkgs []shared.PackageInfo, limit int) ([]shared.PackageInfo, int, bool) {
	total := len(pkgs)
	if limit > 0 && total > limit {
		return pkgs[:limit], total, true
	}
	return pkgs, total, false
}

func matchPackages(modPath string, pkgs []shared.PackageInfo, patterns []string) []shared.PackageInfo {
	var out []shared.PackageInfo
	for _, p := range pkgs {
		rel := shared.RelImportPath(modPath, p.ImportPath)
		if matchesAny(rel, patterns) {
			out = append(out, p)
		}
	}
	return out
}

func matchesAny(rel string, patterns []string) bool {
	for _, pat := range patterns {
		if matchPattern(rel, pat) {
			return true
		}
	}
	return false
}

func isValidEntrypointPath(ep string) bool {
	if strings.TrimSpace(ep) == "" || strings.Contains(ep, "...") || strings.HasPrefix(ep, "./") {
		return false
	}
	return ep == "." || !strings.HasSuffix(ep, "/")
}

func isValidPackagePattern(pat string) bool {
	if strings.TrimSpace(pat) == "" || strings.HasPrefix(pat, "./") {
		return false
	}
	if pat == "..." {
		return true
	}
	if strings.Contains(pat, "...") && !strings.HasSuffix(pat, "/...") {
		return false
	}
	return pat == "." || !strings.HasSuffix(pat, "/")
}

func matchPattern(rel, pattern string) bool {
	if pattern == "..." {
		return true
	}
	if prefix, ok := strings.CutSuffix(pattern, "/..."); ok {
		return rel == prefix || strings.HasPrefix(rel, prefix+"/")
	}
	return rel == pattern
}
