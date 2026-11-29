package whiteboard

import "errors"

var (
	ErrInvalidState    = errors.New("invalid whiteboard state")
	ErrInvalidCommand  = errors.New("invalid presentation command")
	ErrObjectNotFound  = errors.New("whiteboard object not found")
	ErrObjectExists    = errors.New("whiteboard object already exists")
	ErrVersionConflict = errors.New("presentation version conflict")
	ErrInvalidEngine   = errors.New("invalid whiteboard engine")
)
