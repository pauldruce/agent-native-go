package verifier

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)


type Verifier struct{}

func New() *Verifier {
	return &Verifier{}
}

func (v *Verifier) VerifyVersion(version string) error {
	version = strings.TrimSpace(version)
	if version == "" {
		return errors.New("empty version string")
	}
	return nil
}

func (v *Verifier) ReadStagedVersion(stagingDir string) (string, error) {
	versionFile := filepath.Join(stagingDir, "version.txt")
	content, err := os.ReadFile(versionFile)
	if err != nil {
		return "", fmt.Errorf("failed to read staged version: %w", err)
	}
	return strings.TrimSpace(string(content)), nil
}
