package scientific

import "errors"

type Engine struct{}

func New() *Engine {
	return &Engine{}
}

func (e *Engine) Power(a, b int) (int, error) {
	if b < 0 {
		return 0, errors.New("negative exponent not supported for integer power")
	}
	res := 1
	for range b {
		res *= a
	}
	return res, nil
}
