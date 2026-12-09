package app_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/entities"
	"github.com/pauldruce/agent-native-go/internal/usecases/app"
)

func TestApp_NoArgs(t *testing.T) {
	disp := NewMockDisplayer(t)
	disp.EXPECT().ShowMessage("App Version: 1.2.3").Once()
	disp.EXPECT().ShowMessage("Commands: calc <basic|scientific|matlab|vibe> <args...>, history, update <staged> <target> <ver>, version").Once()

	application := app.NewApp(nil, nil, disp, nil, "1.2.3")
	if err := application.Run(nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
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
		{"calc missing mode", []string{"calc"}, "usage: calc"},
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
	if err := application.Run([]string{"history"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_HistoryError(t *testing.T) {
	hist := NewMockHistoryStore(t)
	hist.EXPECT().GetRecent(5).Return(nil, errors.New("read failed")).Once()

	application := app.NewApp(nil, nil, nil, hist, "1.0.0")
	err := application.Run([]string{"history"})
	if err == nil || !strings.Contains(err.Error(), "read failed") {
		t.Fatalf("expected history error, got: %v", err)
	}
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
func TestApp_CalcFormat_WithMocks(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		res     string
		wantMsg string
	}{
		{
			name:    "explicit text format",
			args:    []string{"calc", "--format", "text", "add", "1", "2"},
			res:     "3",
			wantMsg: "[Result] 3",
		},
		{
			name:    "raw format",
			args:    []string{"calc", "--format", "raw", "add", "1", "2"},
			res:     "3",
			wantMsg: "3",
		},
		{
			name:    "raw format with equals and multi-word output",
			args:    []string{"calc", "--format=raw", "vibe", "hello"},
			res:     "forty two",
			wantMsg: "forty two",
		},
		{
			name:    "json format",
			args:    []string{"calc", "--format=json", "add", "1", "2"},
			res:     "3",
			wantMsg: `{"result":"3"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calc := NewMockCalculator(t)
			disp := NewMockDisplayer(t)
			hist := NewMockHistoryStore(t)

			if tc.args[len(tc.args)-2] == "vibe" {
				calc.EXPECT().Calculate(entities.ModeVibe, "hello").Return(tc.res, nil).Once()
			} else {
				calc.EXPECT().Calculate(entities.ModeBasic, "add", []int{1, 2}).Return(tc.res, nil).Once()
				hist.EXPECT().Save(entities.Record{Operation: "[basic] add", Result: 3}).Return(nil).Once()
			}
			disp.EXPECT().ShowMessage(tc.wantMsg).Once()

			application := app.NewApp(calc, nil, disp, hist, "1.0.0")
			if err := application.Run(tc.args); err != nil {
				t.Fatalf("Run(%v) unexpected error: %v", tc.args, err)
			}
		})
	}
}

// +ci:spec CALC-007
func TestApp_CalcFormatErrors(t *testing.T) {
	application := app.NewApp(nil, nil, nil, nil, "1.0.0")
	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "missing format value",
			args:    []string{"calc", "--format"},
			wantErr: "flag needs an argument: --format",
		},
		{
			name:    "invalid format value",
			args:    []string{"calc", "--format", "xml", "add", "1", "2"},
			wantErr: `invalid format "xml"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := application.Run(tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Run(%v) = %v; want error containing %q", tc.args, err, tc.wantErr)
			}
		})
	}
}

