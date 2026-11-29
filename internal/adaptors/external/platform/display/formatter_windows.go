//go:build windows

package display

func formatSuccess(text string) string {
	return ">>> " + text
}

func formatError(text string) string {
	return "!!! " + text
}
