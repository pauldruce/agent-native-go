package display_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/external/platform/display"
)

func TestTerminalDisplay(t *testing.T) {
	var buf bytes.Buffer
	d := display.NewWithWriter(&buf)

	d.ShowError(errors.New("test failure"))
	if !strings.Contains(buf.String(), "[Error] test failure") {
		t.Errorf("ShowError output unexpected: %s", buf.String())
	}

	buf.Reset()
	d.ShowMessage("hello")
	if !strings.Contains(buf.String(), "hello") {
		t.Errorf("ShowMessage output unexpected: %s", buf.String())
	}
}
