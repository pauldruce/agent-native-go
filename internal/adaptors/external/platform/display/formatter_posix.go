//go:build !windows

package display

func formatSuccess(text string) string {
	return "\033[32m" + text + "\033[0m"
}

func formatError(text string) string {
	return "\033[31m" + text + "\033[0m"
}
