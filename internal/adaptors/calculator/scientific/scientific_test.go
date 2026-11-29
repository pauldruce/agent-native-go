package scientific_test

import (
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/scientific"
)

func TestScientificCalculator(t *testing.T) {
	eng := scientific.New()

	if got := eng.Power(2, 4); got != 16 {
		t.Errorf("Power(2, 4) = %d; want 16", got)
	}

	sqrt, err := eng.SquareRoot(49)
	if err != nil || sqrt != 7 {
		t.Errorf("SquareRoot(49) = (%d, %v); want (7, nil)", sqrt, err)
	}

	_, err = eng.SquareRoot(-1)
	if err == nil {
		t.Error("SquareRoot(-1) expected error, got nil")
	}

	fact, err := eng.Factorial(5)
	if err != nil || fact != 120 {
		t.Errorf("Factorial(5) = (%d, %v); want (120, nil)", fact, err)
	}

	_, err = eng.Factorial(-2)
	if err == nil {
		t.Error("Factorial(-2) expected error, got nil")
	}
}
