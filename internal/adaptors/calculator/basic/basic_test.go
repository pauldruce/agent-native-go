package basic_test

import (
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/basic"
)

func TestBasicCalculator(t *testing.T) {
	eng := basic.New()

	if got := eng.Add(2, 3); got != 5 {
		t.Errorf("Add(2, 3) = %d; want 5", got)
	}

	if got := eng.Subtract(5, 2); got != 3 {
		t.Errorf("Subtract(5, 2) = %d; want 3", got)
	}

	if got := eng.Multiply(4, 3); got != 12 {
		t.Errorf("Multiply(4, 3) = %d; want 12", got)
	}

	div, err := eng.Divide(10, 2)
	if err != nil || div != 5 {
		t.Errorf("Divide(10, 2) = (%d, %v); want (5, nil)", div, err)
	}

	_, err = eng.Divide(10, 0)
	if err == nil {
		t.Error("Divide(10, 0) expected error, got nil")
	}
}
