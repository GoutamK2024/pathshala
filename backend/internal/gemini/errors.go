package gemini

import "errors"

var (
	ErrMissingConfig   = errors.New("missing llm configuration")
	ErrInvalidConfig   = errors.New("invalid llm configuration")
	ErrUnauthorized    = errors.New("llm provider unauthorized")
	ErrRateLimited     = errors.New("llm provider rate limited")
	ErrProvider        = errors.New("llm provider error")
	ErrNetwork         = errors.New("llm network error")
	ErrCanceled        = errors.New("llm request canceled")
	ErrTimeout         = errors.New("llm request timeout")
	ErrInvalidResponse = errors.New("invalid llm response")
)
