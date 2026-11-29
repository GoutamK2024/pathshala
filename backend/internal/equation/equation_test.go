package equation

import (
	"errors"
	"testing"
)

func TestNewEquation(t *testing.T) {
	left := Term{Variable: Variable, Coefficient: 1, Constant: 5}
	right := Term{Variable: Variable, Coefficient: 0, Constant: 12}

	equation, err := NewEquation(left, right)
	if err != nil {
		t.Fatalf("NewEquation: %v", err)
	}
	if !equation.Equal(Equation{Left: left, Right: right}) {
		t.Fatalf("unexpected equation: %+v", equation)
	}
}

func TestNewEquationRejectsInvalidVariable(t *testing.T) {
	right := Term{Variable: Variable, Coefficient: 0, Constant: 12}

	tests := []struct {
		name string
		left Term
	}{
		{"empty variable", Term{Variable: "", Coefficient: 1, Constant: 5}},
		{"different variable", Term{Variable: "y", Coefficient: 1, Constant: 5}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewEquation(tc.left, right)
			if !errors.Is(err, ErrInvalidEquation) {
				t.Fatalf("expected ErrInvalidEquation, got %v", err)
			}
		})
	}
}

func TestValidateRejectsInvalidRightSide(t *testing.T) {
	equation := Equation{
		Left:  Term{Variable: Variable, Coefficient: 1, Constant: 5},
		Right: Term{Variable: "y", Coefficient: 0, Constant: 12},
	}
	if err := equation.Validate(); !errors.Is(err, ErrInvalidEquation) {
		t.Fatalf("expected ErrInvalidEquation, got %v", err)
	}
}

func TestEqual(t *testing.T) {
	equation := Equation{
		Left:  Term{Variable: Variable, Coefficient: 1, Constant: 5},
		Right: Term{Variable: Variable, Coefficient: 0, Constant: 12},
	}
	other := equation
	if !equation.Equal(other) {
		t.Fatal("identical equations should be equal")
	}
	other.Left.Constant = 6
	if equation.Equal(other) {
		t.Fatal("equations with different constants should not be equal")
	}
}
