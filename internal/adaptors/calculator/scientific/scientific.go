package scientific

import (
	"errors"
	"math"
)


type Engine struct{}

func New() *Engine {
	return &Engine{}
}

func (e *Engine) Power(a, b int) int {
	res := 1
	for i := 0; i < b; i++ {
		res *= a
	}
	return res
}

func (e *Engine) SquareRoot(a int) (int, error) {
	if a < 0 {
		return 0, errors.New("cannot calculate square root of negative number")
	}
	return int(math.Sqrt(float64(a))), nil
}

func (e *Engine) Factorial(n int) (int, error) {
	if n < 0 {
		return 0, errors.New("cannot calculate factorial of negative number")
	}
	res := 1
	for i := 2; i <= n; i++ {
		res *= i
	}
	return res, nil
}
