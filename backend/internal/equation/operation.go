package equation

import "fmt"

const (
	OperationAdd      = "add"
	OperationSubtract = "subtract"
	ScopeBoth         = "both"
)

type Operation struct {
	Type  string `json:"type"`
	Value int    `json:"value"`
	Scope string `json:"scope"`
}

func NewOperation(operationType string, value int, scope string) (Operation, error) {
	operation := Operation{Type: operationType, Value: value, Scope: scope}
	if err := operation.Validate(); err != nil {
		return Operation{}, err
	}
	return operation, nil
}

func (o Operation) Validate() error {
	if o.Type != OperationAdd && o.Type != OperationSubtract {
		return fmt.Errorf("%w: type must be %q or %q, got %q", ErrInvalidOperation, OperationAdd, OperationSubtract, o.Type)
	}
	if o.Value < 1 {
		return fmt.Errorf("%w: value must be at least 1, got %d", ErrInvalidOperation, o.Value)
	}
	if o.Scope != ScopeBoth {
		return fmt.Errorf("%w: scope must be %q, got %q", ErrInvalidOperation, ScopeBoth, o.Scope)
	}
	return nil
}

func (e Equation) Apply(operation Operation) (Equation, error) {
	if err := e.Validate(); err != nil {
		return Equation{}, err
	}
	if err := operation.Validate(); err != nil {
		return Equation{}, err
	}

	delta := operation.Value
	if operation.Type == OperationSubtract {
		delta = -delta
	}

	next := e
	next.Left.Constant += delta
	next.Right.Constant += delta
	return next, nil
}

func (e Equation) ValidateTransformation(operation Operation, proposed Equation) error {
	expected, err := e.Apply(operation)
	if err != nil {
		return err
	}
	if !expected.Equal(proposed) {
		return fmt.Errorf("%w: proposed result does not match applying %s %d to both sides", ErrInvalidOperation, operation.Type, operation.Value)
	}
	return nil
}
