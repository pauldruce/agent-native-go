package display_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pauldruce/agent-native-go/internal/adaptors/external/platform/display"
)

func TestTerminalDisplay(t *testing.T) {
	var buf bytes.Buffer
	d := display.NewWithWriter(&buf)

	d.ShowError(errors.New("test failure"))
	assert.Contains(t, buf.String(), "[Error] test failure")

	buf.Reset()
	d.ShowMessage("hello")
	assert.Contains(t, buf.String(), "hello")
}
