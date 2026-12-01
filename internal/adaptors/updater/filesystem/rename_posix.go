//go:build unix

package filesystem

import (
	"errors"
	"fmt"
	"os"
)

func replaceDirectory(sourceDir, targetDir string) error {
	backupDir := targetDir + ".bak"
	hadTarget := false

	if _, err := os.Stat(targetDir); err == nil {
		if err := os.RemoveAll(backupDir); err != nil {
			return fmt.Errorf("remove stale backup: %w", err)
		}
		if err := os.Rename(targetDir, backupDir); err != nil {
			return fmt.Errorf("backup existing target: %w", err)
		}
		hadTarget = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat target: %w", err)
	}

	if err := os.Rename(sourceDir, targetDir); err != nil {
		if hadTarget {
			if rbErr := os.Rename(backupDir, targetDir); rbErr != nil {
				return fmt.Errorf("rename source failed (%w); rollback also failed (%w)", err, rbErr)
			}
		}
		return err
	}

	if hadTarget {
		if err := os.RemoveAll(backupDir); err != nil {
			return fmt.Errorf("cleanup backup: %w", err)
		}
	}
	return nil
}
