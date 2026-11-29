package equation

import (
	"errors"
	"testing"
)

func TestSolution(t *testing.T) {
	solution, err := demoEquation(t).Solution()
	if err != nil {
		t.Fatalf("Solution: %v", err)
	}
	if solution != 7 {
		t.Fatalf("got %d, want 7", solution)
	}
}

func TestCheckSolution(t *testing.T) {
	equation := demoEquation(t)

	valid, err := equation.CheckSolution(7)
	if err != nil {
		t.Fatalf("CheckSolution(7): %v", err)
	}
	if !valid {
		t.Fatal("x = 7 should be a valid solution")
	}

	invalid, err := equation.CheckSolution(8)
	if err != nil {
		t.Fatalf("CheckSolution(8): %v", err)
	}
	if invalid {
		t.Fatal("x = 8 should not be a valid solution")
	}
}

func TestSolutionWithoutUniqueIntegerAnswer(t *testing.T) {
	tests := []struct {
		name  string
		left  Term
		right Term
	}{
		{
			name:  "identity",
			left:  Term{Variable: Variable, Coefficient: 1, Constant: 0},
			right: Term{Variable: Variable, Coefficient: 1, Constant: 0},
		},
		{
			name:  "no solution",
			left:  Term{Variable: Variable, Coefficient: 1, Constant: 0},
			right: Term{Variable: Variable, Coefficient: 1, Constant: 1},
		},
		{
			name:  "non integer solution",
			left:  Term{Variable: Variable, Coefficient: 2, Constant: 0},
			right: Term{Variable: Variable, Coefficient: 0, Constant: 5},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			equation, err := NewEquation(tc.left, tc.right)
			if err != nil {
				t.Fatalf("NewEquation: %v", err)
			}
			if _, err := equation.Solution(); !errors.Is(err, ErrNoUniqueSolution) {
				t.Fatalf("expected ErrNoUniqueSolution, got %v", err)
			}
			if _, err := equation.CheckSolution(7); !errors.Is(err, ErrNoUniqueSolution) {
				t.Fatalf("expected ErrNoUniqueSolution from CheckSolution, got %v", err)
			}
		})
	}
}

func TestCheckSolutionRejectsInvalidEquation(t *testing.T) {
	equation := Equation{
		Left:  Term{Variable: "y", Coefficient: 1, Constant: 5},
		Right: Term{Variable: Variable, Coefficient: 0, Constant: 12},
	}
	if _, err := equation.CheckSolution(7); !errors.Is(err, ErrInvalidEquation) {
		t.Fatalf("expected ErrInvalidEquation, got %v", err)
	}
}
