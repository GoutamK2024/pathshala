package equation

import "fmt"

func (e Equation) Solution() (int, error) {
	if err := e.Validate(); err != nil {
		return 0, err
	}

	coefficient := e.Left.Coefficient - e.Right.Coefficient
	constant := e.Right.Constant - e.Left.Constant

	if coefficient == 0 {
		if constant == 0 {
			return 0, fmt.Errorf("%w: true for every value of %s", ErrNoUniqueSolution, Variable)
		}
		return 0, fmt.Errorf("%w: no value of %s satisfies the equation", ErrNoUniqueSolution, Variable)
	}
	if constant%coefficient != 0 {
		return 0, fmt.Errorf("%w: solution is not an integer", ErrNoUniqueSolution)
	}
	return constant / coefficient, nil
}

func (e Equation) CheckSolution(value int) (bool, error) {
	solution, err := e.Solution()
	if err != nil {
		return false, err
	}
	return value == solution, nil
}
