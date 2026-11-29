package display

import (
	"fmt"
	"io"
	"os"
)


type TerminalDisplay struct {
	writer io.Writer
}

func New() *TerminalDisplay {
	return &TerminalDisplay{writer: os.Stdout}
}

func NewWithWriter(w io.Writer) *TerminalDisplay {
	return &TerminalDisplay{writer: w}
}

func (d *TerminalDisplay) ShowResult(operation string, result int) {
	formatted := formatSuccess(fmt.Sprintf("[Result] %s = %d", operation, result))
	_, _ = fmt.Fprintln(d.writer, formatted)
}

func (d *TerminalDisplay) ShowError(err error) {
	formatted := formatError(fmt.Sprintf("[Error] %v", err))
	_, _ = fmt.Fprintln(d.writer, formatted)
}

func (d *TerminalDisplay) ShowMessage(msg string) {
	_, _ = fmt.Fprintln(d.writer, msg)
}
