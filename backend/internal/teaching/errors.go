package teaching

import "errors"

var (
	ErrInvalidLesson        = errors.New("invalid lesson specification")
	ErrInvalidAction        = errors.New("invalid teaching action")
	ErrActionConflict       = errors.New("action_id reused with a different payload")
	ErrSequenceMismatch     = errors.New("teaching action sequence mismatch")
	ErrVersionConflict      = errors.New("presentation version conflict")
	ErrInvalidProcessor     = errors.New("invalid teaching processor")
	ErrInvalidEvent         = errors.New("invalid runtime event")
	ErrUnknownAction        = errors.New("unknown teaching action")
	ErrActionCompleted      = errors.New("teaching action is already completed")
	ErrActionNotPending     = errors.New("teaching action is not pending")
	ErrEventTypeMismatch    = errors.New("runtime event type does not match completion condition")
	ErrEventConflict        = errors.New("event_id reused with a different payload")
	ErrCompletionRequired   = errors.New("pending teaching action has not completed")
	ErrResponseNotAvailable = errors.New("no accepted student response is available for this action")
	ErrNoInteractionPrompt  = errors.New("teaching action has no interaction prompt")
)
