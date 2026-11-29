package filesystem

import (
	"fmt"
	"os"
	"path/filepath"
)


type OSFileSystem struct{}

func New() *OSFileSystem {
	return &OSFileSystem{}
}

func (fs *OSFileSystem) StageVersion(stagingDir, version string) error {
	if err := os.MkdirAll(stagingDir, 0755); err != nil {
		return fmt.Errorf("failed to create staging directory: %w", err)
	}
	versionFile := filepath.Join(stagingDir, "version.txt")
	if err := os.WriteFile(versionFile, []byte(version), 0644); err != nil {
		return fmt.Errorf("failed to write version in staging: %w", err)
	}
	return nil
}

func (fs *OSFileSystem) Replace(stagingDir, targetDir string) error {
	if err := replaceDirectory(stagingDir, targetDir); err != nil {
		return fmt.Errorf("atomic directory replacement failed: %w", err)
	}
	return nil
}
