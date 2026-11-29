package equation

import "errors"

var (
	ErrInvalidEquation  = errors.New("invalid equation")
	ErrInvalidOperation = errors.New("invalid operation")
	ErrNoUniqueSolution = errors.New("equation has no unique integer solution")
)
