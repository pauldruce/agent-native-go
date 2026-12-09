package scientific_test

import (
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/scientific"
)

// +ci:spec CALC-002
func TestScientificCalculator(t *testing.T) {
	eng := scientific.New()

	got, err := eng.Power(2, 4)
	if err != nil || got != 16 {
		t.Errorf("Power(2, 4) = (%d, %v); want (16, nil)", got, err)
	}

	got, err = eng.Power(2, 0)
	if err != nil || got != 1 {
		t.Errorf("Power(2, 0) = (%d, %v); want (1, nil)", got, err)
	}

	_, err = eng.Power(2, -1)
	if err == nil {
		t.Error("Power(2, -1) expected error, got nil")
	}
}
