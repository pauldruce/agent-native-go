//go:build !windows

package history

import (
	"os"
	"path/filepath"
)

func DefaultHistoryPath() string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "calculator", "history.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".calculator_history.json")
}
