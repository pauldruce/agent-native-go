package arch

import (
	"fmt"
	"sort"
	"strings"

	"github.com/pauldruce/agent-native-go/internal/tools/ci/shared"
)

// BuildMap combines the C4 manifest with derived 4-target entrypoint reachability package counts.
func BuildMap(root, manifestRel string) (*MapReport, error) {
	m, err := LoadManifest(root, manifestRel)
	if err != nil {
		return nil, err
	}
	modInfo, pkgs, err := loadTargetPackages(root)
	if err != nil {
		return nil, err
	}
	byRel := indexPackagesByRel(modInfo.ModulePath, pkgs)

	summaries := make([]ContainerSummary, 0, len(m.Containers))
	for _, c := range m.Containers {
		reachable := reachablePackages(modInfo.ModulePath, byRel, c.Entrypoint)
		summaries = append(summaries, ContainerSummary{
			ID:           c.ID,
			Name:         c.Name,
			Role:         c.Role,
			Description:  c.Description,
			Entrypoint:   c.Entrypoint,
			Doc:          c.Doc,
			PackageCount: len(reachable),
			SystemTests:  c.SystemTests,
		})
	}

	return &MapReport{
		Module:     modInfo.ModulePath,
		System:     m.System,
		Actors:     m.Actors,
		Systems:    m.Systems,
		Containers: summaries,
	}, nil
}

// Inspect resolves a container ID, external system ID, or Go package path into
// its linked Markdown doc excerpt and derived package metadata.
func Inspect(root, manifestRel, target string, limit int) (*InspectReport, error) {
	if limit <= 0 {
		limit = 50
	}
	m, err := LoadManifest(root, manifestRel)
	if err != nil {
		return nil, err
	}
	modInfo, pkgs, err := loadTargetPackages(root)
	if err != nil {
		return nil, err
	}
	byRel := indexPackagesByRel(modInfo.ModulePath, pkgs)
	revDeps := buildReverseDeps(modInfo.ModulePath, pkgs)
	containerReach := make(map[string]map[string]bool, len(m.Containers))
	for _, c := range m.Containers {
		containerReach[c.ID] = reachablePackages(modInfo.ModulePath, byRel, c.Entrypoint)
	}

	for _, c := range m.Containers {
		if c.ID == target {
			return inspectContainer(root, modInfo.ModulePath, c, byRel, revDeps, containerReach, limit)
		}
	}

	for _, s := range m.Systems {
		if s.ID == target {
			return inspectSystem(root, modInfo.ModulePath, m, s, pkgs, revDeps, containerReach, limit)
		}
	}

	return inspectPackage(root, modInfo.ModulePath, m, pkgs, revDeps, containerReach, target, limit)
}

func inspectContainer(
	root, modPath string,
	c Container,
	byRel map[string]shared.PackageInfo,
	revDeps map[string][]string,
	containerReach map[string]map[string]bool,
	limit int,
) (*InspectReport, error) {
	matched := sortedPackagesFromSet(byRel, containerReach[c.ID])
	excerpt, err := extractDocSection(root, c.Doc)
	if err != nil {
		return nil, err
	}
	sliced, total, truncated := limitPackages(matched, limit)
	return &InspectReport{
		Kind:          "container",
		Target:        c.ID,
		Name:          c.Name,
		Description:   c.Description,
		DocRef:        c.Doc,
		DocExcerpt:    excerpt,
		Containers:    []string{c.ID},
		SystemTests:   c.SystemTests,
		TotalPackages: total,
		Truncated:     truncated,
		Packages:      buildSnapshots(modPath, sliced, revDeps),
	}, nil
}

func inspectSystem(
	root, modPath string,
	m *Manifest,
	s ExtSystem,
	pkgs []shared.PackageInfo,
	revDeps map[string][]string,
	containerReach map[string]map[string]bool,
	limit int,
) (*InspectReport, error) {
	matched := matchPackages(modPath, pkgs, s.Adaptors)
	excerpt, err := extractDocSection(root, s.Doc)
	if err != nil {
		return nil, err
	}
	owners := containersReachingAny(m.Containers, containerReach, modPath, matched)
	sliced, total, truncated := limitPackages(matched, limit)
	return &InspectReport{
		Kind:          "system",
		Target:        s.ID,
		Name:          s.Name,
		Description:   s.Description,
		DocRef:        s.Doc,
		DocExcerpt:    excerpt,
		Containers:    owners,
		TotalPackages: total,
		Truncated:     truncated,
		Packages:      buildSnapshots(modPath, sliced, revDeps),
	}, nil
}

func inspectPackage(
	root, modPath string,
	m *Manifest,
	pkgs []shared.PackageInfo,
	revDeps map[string][]string,
	containerReach map[string]map[string]bool,
	target string,
	limit int,
) (*InspectReport, error) {
	cleanTarget := shared.RelImportPath(modPath, strings.TrimPrefix(target, "./"))
	matched := matchPackages(modPath, pkgs, []string{cleanTarget})
	if len(matched) == 0 {
		return nil, fmt.Errorf("target %q not found as container ID, system ID, or Go package", target)
	}

	owners := containersReachingAny(m.Containers, containerReach, modPath, matched)
	docRef := m.System.Doc
	var sysTests []string
	sysSeen := make(map[string]bool)
	ownerSet := make(map[string]bool, len(owners))
	for _, id := range owners {
		ownerSet[id] = true
	}
	for _, c := range m.Containers {
		if !ownerSet[c.ID] {
			continue
		}
		if docRef == m.System.Doc && c.Doc != "" {
			docRef = c.Doc
		}
		for _, st := range c.SystemTests {
			if !sysSeen[st] {
				sysSeen[st] = true
				sysTests = append(sysTests, st)
			}
		}
	}
	sort.Strings(sysTests)

	excerpt, err := extractDocSection(root, docRef)
	if err != nil {
		return nil, err
	}
	sliced, total, truncated := limitPackages(matched, limit)
	return &InspectReport{
		Kind:          "package",
		Target:        cleanTarget,
		Name:          cleanTarget,
		DocRef:        docRef,
		DocExcerpt:    excerpt,
		Containers:    owners,
		SystemTests:   sysTests,
		TotalPackages: total,
		Truncated:     truncated,
		Packages:      buildSnapshots(modPath, sliced, revDeps),
	}, nil
}
