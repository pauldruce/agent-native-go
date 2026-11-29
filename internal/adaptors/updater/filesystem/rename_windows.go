//go:build windows

package filesystem

import (
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func replaceDirectory(sourceDir, targetDir string) error {
	if _, err := os.Stat(targetDir); err == nil {
		_ = os.RemoveAll(targetDir)
	}

	srcUTF16, err := windows.UTF16PtrFromString(sourceDir)
	if err != nil {
		return err
	}
	dstUTF16, err := windows.UTF16PtrFromString(targetDir)
	if err != nil {
		return err
	}

	// Retry loop for Windows Defender / anti-virus handle locks
	maxRetries := 5
	var lastErr error
	for i := 0; i < maxRetries; i++ {
		err = windows.MoveFileEx(
			srcUTF16,
			dstUTF16,
			windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH,
		)
		if err == nil {
			return nil
		}

		lastErr = err
		if err == windows.ERROR_ACCESS_DENIED || err == windows.ERROR_SHARING_VIOLATION {
			time.Sleep(time.Duration(20*(1<<i)) * time.Millisecond)
			continue
		}
		return err
	}

	return lastErr
}
