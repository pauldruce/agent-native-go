//go:build !windows

package display

func formatError(text string) string {
	return "\033[31m" + text + "\033[0m"
}
