package app_test

import (
	"errors"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/entities"
	"github.com/pauldruce/agent-native-go/internal/usecases/app"

	"github.com/stretchr/testify/mock"
)

func TestApp_Version(t *testing.T) {
	calc := NewMockCalculator(t)
	upd := NewMockUpdater(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	disp.EXPECT().ShowMessage("app version: 1.2.3").Once()

	application := app.NewApp(calc, upd, disp, hist, "1.2.3")
	if err := application.Run([]string{"version"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_CalcBasic_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	upd := NewMockUpdater(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	calc.EXPECT().Calculate(entities.ModeBasic, "add", []int{10, 25}).Return("35", nil).Once()
	hist.EXPECT().Save(entities.Record{Operation: "[basic] add", Result: 35}).Return(nil).Once()
	disp.EXPECT().ShowMessage("[Result] 35").Once()

	application := app.NewApp(calc, upd, disp, hist, "1.0.0")
	if err := application.Run([]string{"calc", "basic", "add", "10", "25"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_CalcScientific_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	upd := NewMockUpdater(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	calc.EXPECT().Calculate(entities.ModeScientific, "pow", []int{2, 8}).Return("256", nil).Once()
	hist.EXPECT().Save(entities.Record{Operation: "[scientific] pow", Result: 256}).Return(nil).Once()
	disp.EXPECT().ShowMessage("[Result] 256").Once()

	application := app.NewApp(calc, upd, disp, hist, "1.0.0")
	if err := application.Run([]string{"calc", "scientific", "pow", "2", "8"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_CalcMatlab_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	upd := NewMockUpdater(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	calc.EXPECT().Calculate(entities.ModeMatlab, "1+1").Return("2", nil).Once()
	hist.EXPECT().Save(entities.Record{Operation: "[matlab] 1+1", Result: 2}).Return(nil).Once()
	disp.EXPECT().ShowMessage("[Result] 2").Once()

	application := app.NewApp(calc, upd, disp, hist, "1.0.0")
	if err := application.Run([]string{"calc", "matlab", "1+1"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_CalcVibe_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	upd := NewMockUpdater(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	calc.EXPECT().Calculate(entities.ModeVibe, "what is 20 + 22").Return("42", nil).Once()
	hist.EXPECT().Save(entities.Record{Operation: "[vibe] what is 20 + 22", Result: 42}).Return(nil).Once()
	disp.EXPECT().ShowMessage("[Result] 42").Once()

	application := app.NewApp(calc, upd, disp, hist, "1.0.0")
	if err := application.Run([]string{"calc", "vibe", "what is 20 + 22"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_CalcVibe_WithExplicitBackend_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	upd := NewMockUpdater(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	calc.EXPECT().Calculate(entities.ModeVibe, "claude: 5 * 5").Return("25", nil).Once()
	hist.EXPECT().Save(entities.Record{Operation: "[vibe] claude: 5 * 5", Result: 25}).Return(nil).Once()
	disp.EXPECT().ShowMessage("[Result] 25").Once()

	application := app.NewApp(calc, upd, disp, hist, "1.0.0")
	if err := application.Run([]string{"calc", "vibe", "claude", "5 * 5"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_History_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	upd := NewMockUpdater(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	records := []entities.Record{
		{Operation: "[basic] add", Result: 3},
		{Operation: "[scientific] pow", Result: 12},
	}
	hist.EXPECT().GetRecent(5).Return(records, nil).Once()
	disp.EXPECT().ShowMessage("[1] [basic] add = 3").Once()
	disp.EXPECT().ShowMessage("[2] [scientific] pow = 12").Once()

	application := app.NewApp(calc, upd, disp, hist, "1.0.0")
	if err := application.Run([]string{"history"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_Update_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	upd := NewMockUpdater(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	upd.EXPECT().ApplyUpdate("staging-dir", "target-dir", "2.0.0").Return(nil).Once()
	disp.EXPECT().ShowMessage("Successfully updated to 2.0.0").Once()

	application := app.NewApp(calc, upd, disp, hist, "1.0.0")
	if err := application.Run([]string{"update", "staging-dir", "target-dir", "2.0.0"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestApp_UpdateFailure_WithMocks(t *testing.T) {
	calc := NewMockCalculator(t)
	upd := NewMockUpdater(t)
	disp := NewMockDisplayer(t)
	hist := NewMockHistoryStore(t)

	applyErr := errors.New("signature verification failed")
	upd.EXPECT().ApplyUpdate("staging-dir", "target-dir", "2.0.0").Return(applyErr).Once()
	disp.EXPECT().ShowError(mock.MatchedBy(func(err error) bool {
		return err.Error() == "signature verification failed"
	})).Once()

	application := app.NewApp(calc, upd, disp, hist, "1.0.0")
	if err := application.Run([]string{"update", "staging-dir", "target-dir", "2.0.0"}); err == nil {
		t.Fatal("expected error, got nil")
	}
}
