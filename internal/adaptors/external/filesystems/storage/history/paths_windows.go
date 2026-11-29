//go:build windows

package history

import (
	"os"
	"path/filepath"
)

func DefaultHistoryPath() string {
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "Calculator", "history.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "AppData", "Roaming", "Calculator", "history.json")
}
