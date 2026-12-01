package arch

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var slugNonAlnumRe = regexp.MustCompile(`[^a-z0-9_ -]`)

func headingSlug(heading string) string {
	h := strings.TrimSpace(heading)
	if idx := strings.LastIndexAny(h, " \t"); idx >= 0 && strings.Trim(h[idx+1:], "#") == "" {
		h = strings.TrimSpace(h[:idx])
	} else if strings.Trim(h, "#") == "" {
		h = ""
	}
	s := strings.ToLower(h)
	s = slugNonAlnumRe.ReplaceAllString(s, "")
	return strings.ReplaceAll(s, " ", "-")
}

func splitDocRef(ref string) (file, anchor string) {
	parts := strings.SplitN(ref, "#", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return parts[0], ""
}

func updateFenceState(line string, inFence bool, fenceChar byte, fenceLen int) (bool, byte, int, bool) {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 3 {
		return inFence, fenceChar, fenceLen, false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return inFence, fenceChar, fenceLen, false
	}
	count := 0
	for count < len(trimmed) && trimmed[count] == ch {
		count++
	}
	if count < 3 {
		return inFence, fenceChar, fenceLen, false
	}
	if !inFence {
		return true, ch, count, true
	}
	if ch == fenceChar && count >= fenceLen && strings.TrimSpace(trimmed[count:]) == "" {
		return false, 0, 0, true
	}
	return inFence, fenceChar, fenceLen, false
}

func verifyDocRef(root, ref string) error {
	if ref == "" {
		return fmt.Errorf("empty doc reference")
	}
	file, anchor := splitDocRef(ref)
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return fmt.Errorf("file not found: %w", err)
	}
	if anchor == "" {
		return nil
	}
	var inFence bool
	var fenceChar byte
	var fenceLen int
	for line := range strings.SplitSeq(string(data), "\n") {
		var toggled bool
		inFence, fenceChar, fenceLen, toggled = updateFenceState(line, inFence, fenceChar, fenceLen)
		if toggled || inFence {
			continue
		}
		if strings.HasPrefix(line, "#") {
			title := strings.TrimSpace(strings.TrimLeft(line, "#"))
			if headingSlug(title) == anchor {
				return nil
			}
		}
	}
	return fmt.Errorf("heading anchor #%s not found in %s", anchor, file)
}

func extractDocSection(root, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	file, anchor := splitDocRef(ref)
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return "", err
	}
	if anchor == "" {
		return strings.TrimSpace(string(data)), nil
	}

	lines := strings.Split(string(data), "\n")
	start := -1
	startLevel := 0
	var inFence bool
	var fenceChar byte
	var fenceLen int
	for i, line := range lines {
		var toggled bool
		inFence, fenceChar, fenceLen, toggled = updateFenceState(line, inFence, fenceChar, fenceLen)
		if toggled || inFence {
			continue
		}
		if strings.HasPrefix(line, "#") {
			level := len(line) - len(strings.TrimLeft(line, "#"))
			title := strings.TrimSpace(line[level:])
			if start == -1 {
				if headingSlug(title) == anchor {
					start = i
					startLevel = level
				}
			} else if level <= startLevel {
				return strings.TrimSpace(strings.Join(lines[start:i], "\n")), nil
			}
		}
	}
	if start != -1 {
		return strings.TrimSpace(strings.Join(lines[start:], "\n")), nil
	}
	return "", fmt.Errorf("anchor #%s not found in %s", anchor, file)
}
