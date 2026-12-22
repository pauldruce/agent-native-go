//go:build windows

package filesystem

import (
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func replaceDirectory(sourceDir, targetDir string) error {
	backupDir := targetDir + ".bak"
	hadTarget := false

	if _, err := os.Stat(targetDir); err == nil {
		if err := os.RemoveAll(backupDir); err != nil {
			return fmt.Errorf("remove stale backup: %w", err)
		}
		if err := moveDirWithRetry(targetDir, backupDir); err != nil {
			return fmt.Errorf("backup existing target: %w", err)
		}
		hadTarget = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat target: %w", err)
	}

	if err := moveDirWithRetry(sourceDir, targetDir); err != nil {
		if hadTarget {
			if rbErr := moveDirWithRetry(backupDir, targetDir); rbErr != nil {
				return fmt.Errorf("move source failed (%w); rollback also failed (%w)", err, rbErr)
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

func moveDirWithRetry(src, dst string) error {
	srcUTF16, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	dstUTF16, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}

	const maxRetries = 5
	var lastErr error
	for i := range maxRetries {
		err = windows.MoveFileEx(
			srcUTF16,
			dstUTF16,
			windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH,
		)
		if err == nil {
			return nil
		}

		lastErr = err
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			time.Sleep(time.Duration(20*(1<<i)) * time.Millisecond)
			continue
		}
		return err
	}

	return lastErr
}
