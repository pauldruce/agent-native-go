package app_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pauldruce/agent-native-go/internal/entities"
	"github.com/pauldruce/agent-native-go/internal/usecases/app"
)

func TestApp_NoArgs(t *testing.T) {
	disp := NewMockDisplayer(t)
	disp.EXPECT().ShowMessage("App Version: 1.2.3").Once()
	disp.EXPECT().ShowMessage("Commands: calc <basic|scientific|matlab|vibe> <args...>, history [--limit <n>|--all], update <staged> <target> <ver>, version").Once()

	application := app.NewApp(nil, nil, disp, nil, "1.2.3")
	require.NoError(t, application.Run(nil))
}

func TestApp_Version(t *testing.T) {
	disp := NewMockDisplayer(t)
	disp.EXPECT().ShowMessage("app version: 1.2.3").Once()

	application := app.NewApp(nil, nil, disp, nil, "1.2.3")
	if err := application.Run([]string{"version"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// +ci:spec CALC-005 CALC-006
func TestApp_CalcBasic_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	calc.EXPECT().Calculate(entities.ModeBasic, "add", []int{10, 25}).Return("35", nil).Once()
	hist.EXPECT().Save(entities.Record{Operation: "[basic] add", Result: 35}).Return(nil).Once()
	disp.EXPECT().ShowMessage("[Result] 35").Once()

	application := app.NewApp(calc, nil, disp, hist, "1.0.0")
	if err := application.Run([]string{"calc", "basic", "add", "10", "25"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_CalcScientific_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	calc.EXPECT().Calculate(entities.ModeScientific, "pow", []int{2, 8}).Return("256", nil).Once()
	hist.EXPECT().Save(entities.Record{Operation: "[scientific] pow", Result: 256}).Return(nil).Once()
	disp.EXPECT().ShowMessage("[Result] 256").Once()

	application := app.NewApp(calc, nil, disp, hist, "1.0.0")
	if err := application.Run([]string{"calc", "scientific", "pow", "2", "8"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_CalcMatlab_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	calc.EXPECT().Calculate(entities.ModeMatlab, "1+1").Return("2", nil).Once()
	hist.EXPECT().Save(entities.Record{Operation: "[matlab] 1+1", Result: 2}).Return(nil).Once()
	disp.EXPECT().ShowMessage("[Result] 2").Once()

	application := app.NewApp(calc, nil, disp, hist, "1.0.0")
	if err := application.Run([]string{"calc", "matlab", "1+1"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_CalcVibe_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	calc.EXPECT().Calculate(entities.ModeVibe, "what is 20 + 22").Return("42", nil).Once()
	hist.EXPECT().Save(entities.Record{Operation: "[vibe] what is 20 + 22", Result: 42}).Return(nil).Once()
	disp.EXPECT().ShowMessage("[Result] 42").Once()

	application := app.NewApp(calc, nil, disp, hist, "1.0.0")
	if err := application.Run([]string{"calc", "vibe", "what is 20 + 22"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_CalcVibe_WithExplicitBackend_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	calc.EXPECT().Calculate(entities.ModeVibe, "claude: 5 * 5").Return("25", nil).Once()
	hist.EXPECT().Save(entities.Record{Operation: "[vibe] claude: 5 * 5", Result: 25}).Return(nil).Once()
	disp.EXPECT().ShowMessage("[Result] 25").Once()

	application := app.NewApp(calc, nil, disp, hist, "1.0.0")
	if err := application.Run([]string{"calc", "vibe", "claude", "5 * 5"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_CalcNonIntegerResultSkipsSave(t *testing.T) {
	calc := NewMockCalculator(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	calc.EXPECT().Calculate(entities.ModeMatlab, "pi").Return("3.14159", nil).Once()
	disp.EXPECT().ShowMessage("[Result] 3.14159").Once()

	application := app.NewApp(calc, nil, disp, hist, "1.0.0")
	if err := application.Run([]string{"calc", "matlab", "pi"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_CalcSaveError(t *testing.T) {
	calc := NewMockCalculator(t)
	hist := NewMockHistoryStore(t)

	calc.EXPECT().Calculate(entities.ModeBasic, "add", []int{1, 2}).Return("3", nil).Once()
	hist.EXPECT().Save(entities.Record{Operation: "[basic] add", Result: 3}).Return(errors.New("disk full")).Once()

	application := app.NewApp(calc, nil, nil, hist, "1.0.0")
	err := application.Run([]string{"calc", "add", "1", "2"})
	if err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("expected save error, got: %v", err)
	}
}

func TestApp_CalcError(t *testing.T) {
	calc := NewMockCalculator(t)
	calc.EXPECT().Calculate(entities.ModeBasic, "div", []int{1, 0}).Return("", errors.New("division by zero")).Once()

	application := app.NewApp(calc, nil, nil, nil, "1.0.0")
	err := application.Run([]string{"calc", "div", "1", "0"})
	if err == nil || err.Error() != "division by zero" {
		t.Fatalf("expected division by zero error, got: %v", err)
	}
}

func TestApp_ValidationErrors(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"unknown command", []string{"bogus"}, "unknown command"},
		{"calc missing mode", []string{"calc"}, "usage: calc [--output|-o <text|raw|json>] <basic|scientific|matlab|vibe> <args...> or calc <add|mul|div> <a> <b>"},
		{"calc unknown mode", []string{"calc", "quantum"}, "unknown calc mode"},
		{"basic missing args", []string{"calc", "basic", "add", "1"}, "usage: calc basic"},
		{"basic invalid operand a", []string{"calc", "basic", "add", "x", "2"}, "invalid operand a"},
		{"basic invalid operand b", []string{"calc", "basic", "add", "1", "y"}, "invalid operand b"},
		{"scientific missing args", []string{"calc", "scientific", "pow", "2"}, "usage: calc scientific"},
		{"scientific invalid operand", []string{"calc", "scientific", "pow", "x", "2"}, "invalid operand a"},
		{"shorthand missing args", []string{"calc", "add", "1"}, "usage: calc add"},
		{"shorthand invalid operand", []string{"calc", "mul", "1", "y"}, "invalid operand b"},
		{"matlab missing expr", []string{"calc", "matlab"}, "usage: calc matlab"},
		{"vibe missing prompt", []string{"calc", "vibe"}, "usage: calc vibe"},
		{"update missing args", []string{"update", "a", "b"}, "usage: update"},
	}

	application := app.NewApp(nil, nil, nil, nil, "1.0.0")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := application.Run(tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Run(%v) = %v; want error containing %q", tc.args, err, tc.wantErr)
			}
		})
	}
}

// +ci:spec HIST-001
func TestApp_History_WithMocks(t *testing.T) {
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	records := []entities.Record{
		{Operation: "[basic] add", Result: 3},
		{Operation: "[scientific] pow", Result: 12},
	}
	hist.EXPECT().GetRecent(5).Return(records, nil).Once()
	disp.EXPECT().ShowMessage("[1] [basic] add = 3").Once()
	disp.EXPECT().ShowMessage("[2] [scientific] pow = 12").Once()

	application := app.NewApp(nil, nil, disp, hist, "1.0.0")
	require.NoError(t, application.Run([]string{"history"}))
}

// +ci:spec HIST-001
func TestApp_History_WithLimit_WithMocks(t *testing.T) {
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	records := []entities.Record{
		{Operation: "[basic] add", Result: 10},
		{Operation: "[basic] mul", Result: 20},
	}
	hist.EXPECT().GetRecent(10).Return(records, nil).Once()
	disp.EXPECT().ShowMessage("[1] [basic] add = 10").Once()
	disp.EXPECT().ShowMessage("[2] [basic] mul = 20").Once()

	application := app.NewApp(nil, nil, disp, hist, "1.0.0")
	require.NoError(t, application.Run([]string{"history", "--limit", "10"}))
}

// +ci:spec HIST-001
func TestApp_History_WithAll_WithMocks(t *testing.T) {
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	records := []entities.Record{
		{Operation: "[basic] add", Result: 1},
		{Operation: "[basic] mul", Result: 2},
	}
	hist.EXPECT().GetRecent(0).Return(records, nil).Once()
	disp.EXPECT().ShowMessage("[1] [basic] add = 1").Once()
	disp.EXPECT().ShowMessage("[2] [basic] mul = 2").Once()

	application := app.NewApp(nil, nil, disp, hist, "1.0.0")
	require.NoError(t, application.Run([]string{"history", "--all"}))
}

// +ci:spec HIST-001
func TestApp_History_ValidationErrors(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"zero limit", []string{"history", "--limit", "0"}, "--limit must be greater than 0"},
		{"negative limit", []string{"history", "--limit", "-3"}, "--limit must be greater than 0"},
		{"non-integer limit", []string{"history", "--limit", "abc"}, "usage: history"},
		{"combine all and default limit", []string{"history", "--all", "--limit", "5"}, "cannot combine --limit and --all"},
		{"combine all and custom limit", []string{"history", "--all", "--limit", "10"}, "cannot combine --limit and --all"},
		{"unknown flag", []string{"history", "--unknown"}, "usage: history"},
		{"unexpected positional arg", []string{"history", "extra"}, "unexpected argument"},
		{"positional arg after flag", []string{"history", "--limit", "10", "extra"}, "unexpected argument"},
	}

	hist := NewMockHistoryStore(t) // no expectations: store must not be queried on invalid args
	application := app.NewApp(nil, nil, nil, hist, "1.0.0")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := application.Run(tc.args)
			require.Error(t, err)
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

// +ci:spec HIST-001
func TestApp_HistoryError(t *testing.T) {
	hist := NewMockHistoryStore(t)
	hist.EXPECT().GetRecent(5).Return(nil, errors.New("read failed")).Once()

	application := app.NewApp(nil, nil, nil, hist, "1.0.0")
	err := application.Run([]string{"history"})
	require.Error(t, err)
	assert.ErrorContains(t, err, "read failed")
}

func TestApp_Update_WithMocks(t *testing.T) {
	upd := NewMockUpdater(t)
	disp := NewMockDisplayer(t)

	upd.EXPECT().ApplyUpdate("staging-dir", "target-dir", "2.0.0").Return(nil).Once()
	disp.EXPECT().ShowMessage("Successfully updated to 2.0.0").Once()

	application := app.NewApp(nil, upd, disp, nil, "1.0.0")
	if err := application.Run([]string{"update", "staging-dir", "target-dir", "2.0.0"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_UpdateFailure_WithMocks(t *testing.T) {
	upd := NewMockUpdater(t)

	applyErr := errors.New("signature verification failed")
	upd.EXPECT().ApplyUpdate("staging-dir", "target-dir", "2.0.0").Return(applyErr).Once()

	application := app.NewApp(nil, upd, nil, nil, "1.0.0")
	err := application.Run([]string{"update", "staging-dir", "target-dir", "2.0.0"})
	if err == nil || err.Error() != "signature verification failed" {
		t.Fatalf("expected signature verification failed error, got: %v", err)
	}
}

// +ci:spec CALC-007
func TestApp_CalcOutputFormats_WithMocks(t *testing.T) {
	t.Run("explicit text format", func(t *testing.T) {
		calc := NewMockCalculator(t)
		disp := NewMockDisplayer(t)
		hist := NewMockHistoryStore(t)

		calc.EXPECT().Calculate(entities.ModeBasic, "add", []int{10, 25}).Return("35", nil).Once()
		hist.EXPECT().Save(entities.Record{Operation: "[basic] add", Result: 35}).Return(nil).Once()
		disp.EXPECT().ShowMessage("[Result] 35").Once()

		application := app.NewApp(calc, nil, disp, hist, "1.0.0")
		if err := application.Run([]string{"calc", "--output", "text", "add", "10", "25"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("raw format shorthand with negative operand", func(t *testing.T) {
		calc := NewMockCalculator(t)
		disp := NewMockDisplayer(t)
		hist := NewMockHistoryStore(t)

		calc.EXPECT().Calculate(entities.ModeBasic, "add", []int{-5, 10}).Return("5", nil).Once()
		hist.EXPECT().Save(entities.Record{Operation: "[basic] add", Result: 5}).Return(nil).Once()
		disp.EXPECT().ShowMessage("5").Once()

		application := app.NewApp(calc, nil, disp, hist, "1.0.0")
		if err := application.Run([]string{"calc", "-o", "raw", "add", "-5", "10"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("json format with multi-line non-integer vibe response", func(t *testing.T) {
		calc := NewMockCalculator(t)
		disp := NewMockDisplayer(t)
		hist := NewMockHistoryStore(t)

		prompt := "explain --output json for \"2+2\""
		resText := "line 1\n\"four\""
		calc.EXPECT().Calculate(entities.ModeVibe, prompt).Return(resText, nil).Once()

		var captured string
		disp.EXPECT().ShowMessage(func() string {
			b, err := json.Marshal(struct {
				Mode      entities.CalcMode `json:"mode"`
				Operation string            `json:"operation"`
				Result    string            `json:"result"`
			}{
				Mode:      entities.ModeVibe,
				Operation: prompt,
				Result:    resText,
			})
			if err != nil {
				t.Fatalf("marshal expected json: %v", err)
			}
			captured = string(b)
			return captured
		}()).Once()

		application := app.NewApp(calc, nil, disp, hist, "1.0.0")
		if err := application.Run([]string{"calc", "--output=json", "vibe", prompt}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("backend error emits no stdout message", func(t *testing.T) {
		calc := NewMockCalculator(t)
		disp := NewMockDisplayer(t)
		calc.EXPECT().Calculate(entities.ModeBasic, "div", []int{10, 0}).Return("", errors.New("division by zero")).Once()

		application := app.NewApp(calc, nil, disp, nil, "1.0.0")
		err := application.Run([]string{"calc", "-o", "json", "div", "10", "0"})
		if err == nil || err.Error() != "division by zero" {
			t.Fatalf("expected division by zero error, got: %v", err)
		}
	})
}

func TestApp_CalcOutputFlagErrors(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"invalid output format", []string{"calc", "--output", "xml", "add", "1", "2"}, "invalid output format"},
		{"invalid shorthand format", []string{"calc", "-o", "yaml", "add", "1", "2"}, "invalid output format"},
		{"unknown flag", []string{"calc", "--output-file", "/tmp/out.txt", "add", "1", "2"}, "usage: calc"},
		{"missing mode after valid flag", []string{"calc", "-o", "json"}, "usage: calc"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calc := NewMockCalculator(t)
			disp := NewMockDisplayer(t)
			application := app.NewApp(calc, nil, disp, nil, "1.0.0")
			err := application.Run(tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Run(%v) = %v; want error containing %q", tc.args, err, tc.wantErr)
			}
		})
	}
}
