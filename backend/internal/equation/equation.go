package equation

import "fmt"

const Variable = "x"

type Term struct {
	Variable    string `json:"variable"`
	Coefficient int    `json:"coefficient"`
	Constant    int    `json:"constant"`
}

type Equation struct {
	Left  Term `json:"left"`
	Right Term `json:"right"`
}

func NewEquation(left, right Term) (Equation, error) {
	equation := Equation{Left: left, Right: right}
	if err := equation.Validate(); err != nil {
		return Equation{}, err
	}
	return equation, nil
}

func (e Equation) Validate() error {
	if err := validateTerm(e.Left, "left"); err != nil {
		return err
	}
	return validateTerm(e.Right, "right")
}

func (e Equation) Equal(other Equation) bool {
	return e.Left == other.Left && e.Right == other.Right
}

func validateTerm(term Term, side string) error {
	if term.Variable != Variable {
		return fmt.Errorf("%w: %s side variable must be %q, got %q", ErrInvalidEquation, side, Variable, term.Variable)
	}
	return nil
}
