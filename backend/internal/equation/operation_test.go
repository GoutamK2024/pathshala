package equation

import (
	"errors"
	"testing"
)

func demoEquation(t *testing.T) Equation {
	t.Helper()
	equation, err := NewEquation(
		Term{Variable: Variable, Coefficient: 1, Constant: 5},
		Term{Variable: Variable, Coefficient: 0, Constant: 12},
	)
	if err != nil {
		t.Fatalf("NewEquation: %v", err)
	}
	return equation
}

func TestNewOperation(t *testing.T) {
	operation, err := NewOperation(OperationSubtract, 5, ScopeBoth)
	if err != nil {
		t.Fatalf("NewOperation: %v", err)
	}
	if operation.Type != OperationSubtract || operation.Value != 5 || operation.Scope != ScopeBoth {
		t.Fatalf("unexpected operation: %+v", operation)
	}
}

func TestNewOperationRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name          string
		operationType string
		value         int
		scope         string
	}{
		{"unknown type", "multiply", 5, ScopeBoth},
		{"zero value", OperationSubtract, 0, ScopeBoth},
		{"negative value", OperationSubtract, -5, ScopeBoth},
		{"single side scope", OperationSubtract, 5, "left"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewOperation(tc.operationType, tc.value, tc.scope)
			if !errors.Is(err, ErrInvalidOperation) {
				t.Fatalf("expected ErrInvalidOperation, got %v", err)
			}
		})
	}
}

func TestApplySubtractFromBothSides(t *testing.T) {
	operation, err := NewOperation(OperationSubtract, 5, ScopeBoth)
	if err != nil {
		t.Fatalf("NewOperation: %v", err)
	}

	result, err := demoEquation(t).Apply(operation)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := Equation{
		Left:  Term{Variable: Variable, Coefficient: 1, Constant: 0},
		Right: Term{Variable: Variable, Coefficient: 0, Constant: 7},
	}
	if !result.Equal(want) {
		t.Fatalf("got %+v, want %+v", result, want)
	}
}

func TestApplyAddToBothSides(t *testing.T) {
	operation, err := NewOperation(OperationAdd, 5, ScopeBoth)
	if err != nil {
		t.Fatalf("NewOperation: %v", err)
	}

	result, err := demoEquation(t).Apply(operation)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := Equation{
		Left:  Term{Variable: Variable, Coefficient: 1, Constant: 10},
		Right: Term{Variable: Variable, Coefficient: 0, Constant: 17},
	}
	if !result.Equal(want) {
		t.Fatalf("got %+v, want %+v", result, want)
	}
}

func TestApplyRejectsInvalidInputs(t *testing.T) {
	invalidEquation := Equation{
		Left:  Term{Variable: "y", Coefficient: 1, Constant: 5},
		Right: Term{Variable: Variable, Coefficient: 0, Constant: 12},
	}
	invalidOperation := Operation{Type: OperationSubtract, Value: 0, Scope: ScopeBoth}

	if _, err := invalidEquation.Apply(Operation{Type: OperationSubtract, Value: 5, Scope: ScopeBoth}); !errors.Is(err, ErrInvalidEquation) {
		t.Fatalf("expected ErrInvalidEquation, got %v", err)
	}
	if _, err := demoEquation(t).Apply(invalidOperation); !errors.Is(err, ErrInvalidOperation) {
		t.Fatalf("expected ErrInvalidOperation, got %v", err)
	}
}

func TestValidateTransformation(t *testing.T) {
	equation := demoEquation(t)
	operation, err := NewOperation(OperationSubtract, 5, ScopeBoth)
	if err != nil {
		t.Fatalf("NewOperation: %v", err)
	}

	valid := Equation{
		Left:  Term{Variable: Variable, Coefficient: 1, Constant: 0},
		Right: Term{Variable: Variable, Coefficient: 0, Constant: 7},
	}
	if err := equation.ValidateTransformation(operation, valid); err != nil {
		t.Fatalf("ValidateTransformation rejected correct result: %v", err)
	}

	invalid := valid
	invalid.Right.Constant = 8
	if err := equation.ValidateTransformation(operation, invalid); !errors.Is(err, ErrInvalidOperation) {
		t.Fatalf("expected ErrInvalidOperation for wrong result, got %v", err)
	}

	badOperation := Operation{Type: "divide", Value: 5, Scope: ScopeBoth}
	if err := equation.ValidateTransformation(badOperation, valid); !errors.Is(err, ErrInvalidOperation) {
		t.Fatalf("expected ErrInvalidOperation for bad operation, got %v", err)
	}
}
