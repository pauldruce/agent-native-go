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

	d.ShowResult("add", 42)
	if !strings.Contains(buf.String(), "[Result] add = 42") {
		t.Errorf("ShowResult output unexpected: %s", buf.String())
	}

	buf.Reset()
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
