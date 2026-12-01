//go:build windows

package display

func formatError(text string) string {
	return "!!! " + text
}
