package calculator_test

import (
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator"
	"github.com/pauldruce/agent-native-go/internal/entities"
)

func TestAdd(t *testing.T) {
	result := calculator.Add(2, 3)
	if result != 5 {
		t.Fatalf("expected 5, got %d", result)
	}
}

func TestMultiply(t *testing.T) {
	result := calculator.Multiply(4, 5)
	if result != 20 {
		t.Fatalf("expected 20, got %d", result)
	}
}

func TestDivide(t *testing.T) {
	val, err := calculator.Divide(10, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != 5 {
		t.Fatalf("expected 5, got %d", val)
	}

	_, err = calculator.Divide(10, 0)
	if err == nil {
		t.Fatal("expected division by zero error, got nil")
	}
}

func TestPower(t *testing.T) {
	if calculator.Power(2, 3) != 8 {
		t.Fatalf("expected 8, got %d", calculator.Power(2, 3))
	}
}

func TestCalculateMethod(t *testing.T) {
	svc := calculator.New()

	res, err := svc.Calculate(entities.ModeBasic, "add", 10, 25)
	if err != nil || res != "35" {
		t.Fatalf("Calculate(basic, add) = (%q, %v); want (\"35\", nil)", res, err)
	}

	res, err = svc.Calculate(entities.ModeScientific, "pow", 2, 4)
	if err != nil || res != "16" {
		t.Fatalf("Calculate(scientific, pow) = (%q, %v); want (\"16\", nil)", res, err)
	}
}
