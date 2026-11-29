package calculator

import (
	"fmt"
	"strconv"

	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/basic"
	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/matlab"
	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/scientific"
	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator/vibe"
	"github.com/pauldruce/agent-native-go/internal/entities"
)

type BasicEngine interface {
	Add(a, b int) int
	Multiply(a, b int) int
	Divide(a, b int) (int, error)
}

type ScientificEngine interface {
	Power(a, b int) int
}

type MatlabEngine interface {
	Eval(expr string) (string, error)
}

type VibeEngine interface {
	Calculate(prompt string) (string, error)
}

type Service struct {
	basic      BasicEngine
	scientific ScientificEngine
	matlab     MatlabEngine
	vibe       VibeEngine
}

func New() *Service {
	return &Service{
		basic:      basic.New(),
		scientific: scientific.New(),
		matlab:     matlab.NewDefault(),
		vibe:       vibe.NewDefault(),
	}
}

func NewWithAllEngines(
	b BasicEngine,
	s ScientificEngine,
	m MatlabEngine,
	v VibeEngine,
) *Service {
	return &Service{
		basic:      b,
		scientific: s,
		matlab:     m,
		vibe:       v,
	}
}

var defaultService = New()

func (s *Service) Calculate(mode entities.CalcMode, exprOrOp string, args ...int) (string, error) {
	switch mode {
	case entities.ModeBasic:
		switch exprOrOp {
		case "add":
			if len(args) < 2 {
				return "", fmt.Errorf("add requires 2 integer operands")
			}
			return strconv.Itoa(s.basic.Add(args[0], args[1])), nil
		case "mul":
			if len(args) < 2 {
				return "", fmt.Errorf("mul requires 2 integer operands")
			}
			return strconv.Itoa(s.basic.Multiply(args[0], args[1])), nil
		case "div":
			if len(args) < 2 {
				return "", fmt.Errorf("div requires 2 integer operands")
			}
			res, err := s.basic.Divide(args[0], args[1])
			if err != nil {
				return "", err
			}
			return strconv.Itoa(res), nil
		default:
			return "", fmt.Errorf("unsupported basic operation: %s", exprOrOp)
		}

	case entities.ModeScientific:
		switch exprOrOp {
		case "pow":
			if len(args) < 2 {
				return "", fmt.Errorf("pow requires 2 integer operands")
			}
			return strconv.Itoa(s.scientific.Power(args[0], args[1])), nil
		default:
			return "", fmt.Errorf("unsupported scientific operation: %s", exprOrOp)
		}

	case entities.ModeMatlab:
		return s.matlab.Eval(exprOrOp)

	case entities.ModeVibe:
		return s.vibe.Calculate(exprOrOp)

	default:
		return "", fmt.Errorf("unknown calculation mode: %s", mode)
	}
}

func (s *Service) Add(a, b int) int {
	return s.basic.Add(a, b)
}

func (s *Service) Multiply(a, b int) int {
	return s.basic.Multiply(a, b)
}

func (s *Service) Divide(a, b int) (int, error) {
	return s.basic.Divide(a, b)
}

func (s *Service) Power(a, b int) int {
	return s.scientific.Power(a, b)
}

func Add(a, b int) int {
	return defaultService.Add(a, b)
}

func Multiply(a, b int) int {
	return defaultService.Multiply(a, b)
}

func Divide(a, b int) (int, error) {
	return defaultService.Divide(a, b)
}

func Power(a, b int) int {
	return defaultService.Power(a, b)
}
