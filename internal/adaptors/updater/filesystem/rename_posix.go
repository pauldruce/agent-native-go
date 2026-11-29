//go:build unix || darwin || linux

package filesystem

import (
	"os"
)

func replaceDirectory(sourceDir, targetDir string) error {
	if _, err := os.Stat(targetDir); err == nil {
		if err := os.RemoveAll(targetDir); err != nil {
			return err
		}
	}
	return os.Rename(sourceDir, targetDir)
}
