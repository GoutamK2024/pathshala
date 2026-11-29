package teaching

import (
	"encoding/json"
	"fmt"
)

const (
	EventPresentationComplete = "presentation_complete"
	EventStudentResponse      = "student_response"
	EventStudentTaskComplete  = "student_task_complete"
)

type RuntimeEvent struct {
	SchemaVersion string `json:"schema_version"`
	EventID       string `json:"event_id"`
	ActionID      string `json:"action_id"`
	Type          string `json:"type"`
	Response      string `json:"response,omitempty"`
}

type EventResult struct {
	EventID         string `json:"event_id"`
	ActionID        string `json:"action_id"`
	Applied         bool   `json:"applied"`
	Idempotent      bool   `json:"idempotent"`
	ActionCompleted bool   `json:"action_completed"`
}

func ParseEvent(raw []byte) (RuntimeEvent, error) {
	var event RuntimeEvent
	if err := json.Unmarshal(raw, &event); err != nil {
		return RuntimeEvent{}, fmt.Errorf("%w: invalid JSON: %v", ErrInvalidEvent, err)
	}
	if err := event.Validate(); err != nil {
		return RuntimeEvent{}, err
	}
	return event, nil
}

func (e RuntimeEvent) Validate() error {
	if e.SchemaVersion != SchemaVersion {
		return fmt.Errorf("%w: unsupported schema_version %q", ErrInvalidEvent, e.SchemaVersion)
	}
	if e.EventID == "" {
		return fmt.Errorf("%w: event_id is required", ErrInvalidEvent)
	}
	if e.ActionID == "" {
		return fmt.Errorf("%w: action_id is required", ErrInvalidEvent)
	}

	switch e.Type {
	case EventStudentResponse:
		if e.Response == "" {
			return fmt.Errorf("%w: response is required for %s", ErrInvalidEvent, EventStudentResponse)
		}
	case EventPresentationComplete, EventStudentTaskComplete:
		if e.Response != "" {
			return fmt.Errorf("%w: response is not allowed for %s", ErrInvalidEvent, e.Type)
		}
	default:
		return fmt.Errorf("%w: unsupported type %q", ErrInvalidEvent, e.Type)
	}
	return nil
}

func (e RuntimeEvent) fingerprint() string {
	raw, err := json.Marshal(e)
	if err != nil {
		return e.EventID
	}
	return string(raw)
}
