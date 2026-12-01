package arch

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	styleFileName = "_style.d2"
	svgMarkerRe   = regexp.MustCompile(`<!--\s*arch-d2-sha256:\s*([0-9a-f]+)\s+d2:([^\s>]+)\s*-->`)
)

// RenderDiagrams writes deterministic D2 sources and renders SVGs embedding .d2 SHA-256 + d2 version markers.
func RenderDiagrams(root, manifestRel string, renderSVG bool) ([]string, error) {
	m, err := LoadManifest(root, manifestRel)
	if err != nil {
		return nil, err
	}
	if m.Diagrams.Dir == "" {
		return nil, fmt.Errorf("diagrams.dir is not configured in %s", manifestRel)
	}

	outDir := filepath.Join(root, filepath.FromSlash(m.Diagrams.Dir))
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return nil, err
	}

	written := make([]string, 0, 4)
	stylePath := filepath.Join(outDir, styleFileName)
	styleBytes, err := os.ReadFile(stylePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read shared diagram style %s: %w", filepath.ToSlash(filepath.Join(m.Diagrams.Dir, styleFileName)), err)
	}

	d2Specs := []struct {
		file    string
		content string
	}{
		{m.Diagrams.Context, generateContextD2(m)},
		{m.Diagrams.Containers, generateContainersD2(m)},
	}

	for _, spec := range d2Specs {
		dst := filepath.Join(outDir, spec.file)
		if err := os.WriteFile(dst, []byte(spec.content), 0644); err != nil {
			return nil, err
		}
		written = append(written, filepath.ToSlash(filepath.Join(m.Diagrams.Dir, spec.file)))
	}

	if renderSVG {
		miseCfg, err := readMiseConfig(root)
		if err != nil {
			return nil, fmt.Errorf("failed to read mise.toml for pinned d2 version: %w", err)
		}
		d2Pin, ok := miseCfg.toolPin("d2")
		if !ok || !exactSemverRe.MatchString(d2Pin) {
			return nil, fmt.Errorf("d2 must be pinned to an exact X.Y.Z version in mise.toml before rendering SVGs")
		}
		d2Bin, err := exec.LookPath("d2")
		if err != nil {
			return nil, fmt.Errorf("d2 CLI not found on PATH (pass --d2-only to generate .d2 sources only): %w", err)
		}
		verOut, err := exec.Command(d2Bin, "--version").Output()
		if err != nil {
			return nil, fmt.Errorf("failed to inspect d2 --version: %w", err)
		}
		actualVer := normalizeD2Version(string(verOut))
		if actualVer != d2Pin {
			return nil, fmt.Errorf("d2 CLI version %q does not match mise.toml pin %q", actualVer, d2Pin)
		}

		for _, spec := range d2Specs {
			src := filepath.Join(outDir, spec.file)
			svgPath := strings.TrimSuffix(src, ".d2") + ".svg"
			cmd := exec.Command(d2Bin, "--layout=elk", "--theme=201", "--pad=48", "--scale=1", src, svgPath)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			if err := cmd.Run(); err != nil {
				return nil, fmt.Errorf("d2 render failed for %s: %w (%s)", src, err, strings.TrimSpace(stderr.String()))
			}
			svgBytes, err := os.ReadFile(svgPath)
			if err != nil {
				return nil, err
			}
			stamped := stampSVGMarker(string(svgBytes), diagramHashPayload(styleBytes, []byte(spec.content)), d2Pin)
			if err := os.WriteFile(svgPath, []byte(stamped), 0644); err != nil {
				return nil, err
			}
			if err := os.Chmod(svgPath, 0644); err != nil {
				return nil, err
			}
			rel, err := filepath.Rel(root, svgPath)
			if err != nil {
				return nil, err
			}
			written = append(written, filepath.ToSlash(rel))
		}
	}

	return written, nil
}

func normalizeD2Version(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}
	return strings.TrimPrefix(fields[0], "v")
}

func diagramHashPayload(styleBytes, d2Bytes []byte) []byte {
	payload := make([]byte, 0, len(styleBytes)+1+len(d2Bytes))
	payload = append(payload, styleBytes...)
	payload = append(payload, '\n')
	payload = append(payload, d2Bytes...)
	return payload
}

func stampSVGMarker(svgStr string, hashPayload []byte, d2Version string) string {
	sum := sha256.Sum256(hashPayload)
	marker := fmt.Sprintf("<!-- arch-d2-sha256: %s d2:%s -->", hex.EncodeToString(sum[:]), d2Version)
	if idx := strings.LastIndex(svgStr, "</svg>"); idx >= 0 {
		return svgStr[:idx] + marker + svgStr[idx:]
	}
	return svgStr + "\n" + marker + "\n"
}

func wrapWords(s string, maxLine int) string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return ""
	}
	var lines []string
	cur := words[0]
	for _, w := range words[1:] {
		if len(cur)+1+len(w) > maxLine {
			lines = append(lines, cur)
			cur = w
		} else {
			cur += " " + w
		}
	}
	lines = append(lines, cur)
	return strings.Join(lines, "\n")
}

func formatExtLabel(s ExtSystem) string {
	if s.Technology != "" {
		return fmt.Sprintf("%s\n[%s]", s.Name, s.Technology)
	}
	return s.Name
}

func formatContainerLabel(c Container) string {
	tech := c.Entrypoint
	if c.Technology != "" {
		tech = fmt.Sprintf("%s · %s", c.Technology, c.Entrypoint)
	}
	if c.Description != "" {
		return fmt.Sprintf("%s\n[%s]\n%s", c.Name, tech, wrapWords(c.Description, 34))
	}
	return fmt.Sprintf("%s\n[%s]", c.Name, tech)
}

func formatActorLabel(a Actor) string {
	if a.Description != "" {
		return fmt.Sprintf("%s\n%s", a.Name, wrapWords(a.Description, 28))
	}
	return a.Name
}

func generateContextD2(m *Manifest) string {
	var b strings.Builder
	b.WriteString("# Auto-generated from docs/arch.yaml via `mise run arch:render`. Do not edit by hand.\n")
	b.WriteString("direction: right\n\n")
	b.WriteString("...@_style\n")
	b.WriteString("\n")

	for _, a := range m.Actors {
		fmt.Fprintf(&b, "%s: %q {\n  class: person\n}\n", d2ID(a.ID), formatActorLabel(a))
	}
	b.WriteString("\n")

	sysLabel := fmt.Sprintf("%s\n[Software System]\n%s", m.System.Name, wrapWords(m.System.Description, 36))
	fmt.Fprintf(&b, "%s: %q {\n  class: system\n}\n\n", d2ID(m.System.ID), sysLabel)

	for _, s := range m.Systems {
		fmt.Fprintf(&b, "%s: %q {\n  class: external\n}\n", d2ID(s.ID), formatExtLabel(s))
	}
	b.WriteString("\n")

	for _, a := range m.Actors {
		label := a.ContextLabel
		if label == "" {
			labels := make([]string, 0, len(a.Uses))
			for _, u := range a.Uses {
				labels = append(labels, u.Label)
			}
			label = strings.Join(labels, " / ")
		}
		fmt.Fprintf(&b, "%s -> %s: %q {\n  class: edge\n}\n", d2ID(a.ID), d2ID(m.System.ID), label)
	}

	seen := make(map[string]bool)
	for _, c := range m.Containers {
		for _, u := range c.Uses {
			if isSystem(m, u.Target) && !seen[u.Target] {
				seen[u.Target] = true
				fmt.Fprintf(&b, "%s -> %s: %q {\n  class: edge\n}\n", d2ID(m.System.ID), d2ID(u.Target), u.Label)
			}
		}
	}
	return b.String()
}

func generateContainersD2(m *Manifest) string {
	var b strings.Builder
	b.WriteString("# Auto-generated from docs/arch.yaml via `mise run arch:render`. Do not edit by hand.\n")
	b.WriteString("direction: down\n\n")
	b.WriteString("...@_style\n")
	b.WriteString("\n")

	for _, a := range m.Actors {
		fmt.Fprintf(&b, "%s: %q {\n  class: person\n}\n", d2ID(a.ID), formatActorLabel(a))
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "boundary: %q {\n  class: boundary\n", m.System.Name+" [System Boundary]")
	for _, c := range m.Containers {
		cls := "runtime"
		if c.Role == "tooling" {
			cls = "tooling"
		}
		fmt.Fprintf(&b, "  %s: %q {\n    class: %s\n  }\n", d2ID(c.ID), formatContainerLabel(c), cls)
	}
	b.WriteString("}\n\n")

	for _, s := range m.Systems {
		fmt.Fprintf(&b, "%s: %q {\n  class: external\n}\n", d2ID(s.ID), formatExtLabel(s))
	}
	b.WriteString("\n")

	for _, a := range m.Actors {
		for _, u := range a.Uses {
			fmt.Fprintf(&b, "%s -> boundary.%s: %q {\n  class: edge\n}\n", d2ID(a.ID), d2ID(u.Target), u.Label)
		}
	}

	for _, c := range m.Containers {
		for _, u := range c.Uses {
			if isContainer(m, u.Target) {
				fmt.Fprintf(&b, "boundary.%s -> boundary.%s: %q {\n  class: edge_build\n}\n", d2ID(c.ID), d2ID(u.Target), u.Label)
			} else {
				fmt.Fprintf(&b, "boundary.%s -> %s: %q {\n  class: edge\n}\n", d2ID(c.ID), d2ID(u.Target), u.Label)
			}
		}
	}
	return b.String()
}

func d2ID(id string) string {
	return strings.ReplaceAll(id, "-", "_")
}

func isSystem(m *Manifest, id string) bool {
	for _, s := range m.Systems {
		if s.ID == id {
			return true
		}
	}
	return false
}

func isContainer(m *Manifest, id string) bool {
	for _, c := range m.Containers {
		if c.ID == id {
			return true
		}
	}
	return false
}
