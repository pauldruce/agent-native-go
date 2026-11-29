package basic

import "errors"


type Engine struct{}

func New() *Engine {
	return &Engine{}
}

func (e *Engine) Add(a, b int) int {
	return a + b
}

func (e *Engine) Subtract(a, b int) int {
	return a - b
}

func (e *Engine) Multiply(a, b int) int {
	return a * b
}

func (e *Engine) Divide(a, b int) (int, error) {
	if b == 0 {
		return 0, errors.New("division by zero")
	}
	return a / b, nil
}
