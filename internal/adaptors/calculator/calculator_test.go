package calculator_test

import (
	"errors"
	"testing"

	"github.com/pauldruce/agent-native-go/internal/adaptors/calculator"
	"github.com/pauldruce/agent-native-go/internal/entities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_Calculate_Basic(t *testing.T) {
	t.Run("add", func(t *testing.T) {
		basicMock := NewMockBasicEngine(t)
		basicMock.EXPECT().Add(10, 25).Return(35).Once()
		svc := calculator.NewWithAllEngines(basicMock, nil, nil, nil)

		res, err := svc.Calculate(entities.ModeBasic, "add", 10, 25)
		require.NoError(t, err)
		assert.Equal(t, "35", res)
	})

	t.Run("mul", func(t *testing.T) {
		basicMock := NewMockBasicEngine(t)
		basicMock.EXPECT().Multiply(4, 5).Return(20).Once()
		svc := calculator.NewWithAllEngines(basicMock, nil, nil, nil)

		res, err := svc.Calculate(entities.ModeBasic, "mul", 4, 5)
		require.NoError(t, err)
		assert.Equal(t, "20", res)
	})

	t.Run("div", func(t *testing.T) {
		basicMock := NewMockBasicEngine(t)
		basicMock.EXPECT().Divide(10, 2).Return(5, nil).Once()
		svc := calculator.NewWithAllEngines(basicMock, nil, nil, nil)

		res, err := svc.Calculate(entities.ModeBasic, "div", 10, 2)
		require.NoError(t, err)
		assert.Equal(t, "5", res)
	})

	t.Run("div error", func(t *testing.T) {
		basicMock := NewMockBasicEngine(t)
		basicMock.EXPECT().Divide(10, 0).Return(0, errors.New("division by zero")).Once()
		svc := calculator.NewWithAllEngines(basicMock, nil, nil, nil)

		_, err := svc.Calculate(entities.ModeBasic, "div", 10, 0)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "division by zero")
	})

	t.Run("missing operands", func(t *testing.T) {
		svc := calculator.NewWithAllEngines(NewMockBasicEngine(t), nil, nil, nil)

		for _, op := range []string{"add", "mul", "div"} {
			_, err := svc.Calculate(entities.ModeBasic, op, 1)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "requires 2 integer operands")
		}
	})

	t.Run("unsupported operation", func(t *testing.T) {
		svc := calculator.NewWithAllEngines(NewMockBasicEngine(t), nil, nil, nil)

		_, err := svc.Calculate(entities.ModeBasic, "mod", 10, 3)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsupported basic operation")
	})
}

func TestService_Calculate_Scientific(t *testing.T) {
	t.Run("pow", func(t *testing.T) {
		sciMock := NewMockScientificEngine(t)
		sciMock.EXPECT().Power(2, 4).Return(16, nil).Once()
		svc := calculator.NewWithAllEngines(nil, sciMock, nil, nil)

		res, err := svc.Calculate(entities.ModeScientific, "pow", 2, 4)
		require.NoError(t, err)
		assert.Equal(t, "16", res)
	})

	t.Run("pow error", func(t *testing.T) {
		sciMock := NewMockScientificEngine(t)
		sciMock.EXPECT().Power(2, -1).Return(0, errors.New("negative exponent")).Once()
		svc := calculator.NewWithAllEngines(nil, sciMock, nil, nil)

		_, err := svc.Calculate(entities.ModeScientific, "pow", 2, -1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "negative exponent")
	})

	t.Run("missing operands", func(t *testing.T) {
		svc := calculator.NewWithAllEngines(nil, NewMockScientificEngine(t), nil, nil)

		_, err := svc.Calculate(entities.ModeScientific, "pow", 2)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "requires 2 integer operands")
	})

	t.Run("unsupported operation", func(t *testing.T) {
		svc := calculator.NewWithAllEngines(nil, NewMockScientificEngine(t), nil, nil)

		_, err := svc.Calculate(entities.ModeScientific, "sqrt", 9)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsupported scientific operation")
	})
}

func TestService_Calculate_Matlab(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		matlabMock := NewMockMatlabEngine(t)
		matlabMock.EXPECT().Eval("disp(1+1)").Return("2", nil).Once()
		svc := calculator.NewWithAllEngines(nil, nil, matlabMock, nil)

		res, err := svc.Calculate(entities.ModeMatlab, "disp(1+1)")
		require.NoError(t, err)
		assert.Equal(t, "2", res)
	})

	t.Run("error", func(t *testing.T) {
		matlabMock := NewMockMatlabEngine(t)
		matlabMock.EXPECT().Eval("bad").Return("", errors.New("matlab failed")).Once()
		svc := calculator.NewWithAllEngines(nil, nil, matlabMock, nil)

		_, err := svc.Calculate(entities.ModeMatlab, "bad")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "matlab failed")
	})
}

func TestService_Calculate_Vibe(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		vibeMock := NewMockVibeEngine(t)
		vibeMock.EXPECT().Calculate("2 + 2").Return("4", nil).Once()
		svc := calculator.NewWithAllEngines(nil, nil, nil, vibeMock)

		res, err := svc.Calculate(entities.ModeVibe, "2 + 2")
		require.NoError(t, err)
		assert.Equal(t, "4", res)
	})

	t.Run("error", func(t *testing.T) {
		vibeMock := NewMockVibeEngine(t)
		vibeMock.EXPECT().Calculate("2 + 2").Return("", errors.New("vibe failed")).Once()
		svc := calculator.NewWithAllEngines(nil, nil, nil, vibeMock)

		_, err := svc.Calculate(entities.ModeVibe, "2 + 2")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "vibe failed")
	})
}

func TestService_Calculate_UnknownMode(t *testing.T) {
	svc := calculator.NewWithAllEngines(nil, nil, nil, nil)

	_, err := svc.Calculate(entities.CalcMode("quantum"), "1+1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown calculation mode")
}
