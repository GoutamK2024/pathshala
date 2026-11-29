package teaching

import (
	"encoding/json"
	"fmt"

	"pathshala/backend/internal/whiteboard"
)

const SchemaVersion = "1.0"

const (
	InteractionFreeText       = "free_text"
	InteractionNumeric        = "numeric"
	InteractionMultipleChoice = "multiple_choice"

	CompletionPresentationComplete = "presentation_complete"
	CompletionStudentResponse      = "student_response"
	CompletionStudentTaskComplete  = "student_task_complete"
)

type Teacher struct {
	Message string `json:"message"`
}

type Presentation struct {
	Commands []whiteboard.Command `json:"commands"`
}

type ChoiceOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Interaction struct {
	Type    string         `json:"type"`
	Prompt  string         `json:"prompt"`
	Options []ChoiceOption `json:"options,omitempty"`
}

type Completion struct {
	WaitFor string `json:"wait_for"`
}

type TeachingAction struct {
	SchemaVersion               string       `json:"schema_version"`
	ActionID                    string       `json:"action_id"`
	Sequence                    int          `json:"sequence"`
	ExpectedPresentationVersion int          `json:"expected_presentation_version"`
	Teacher                     Teacher      `json:"teacher"`
	Presentation                Presentation `json:"presentation"`
	Interaction                 *Interaction `json:"interaction,omitempty"`
	Completion                  Completion   `json:"completion"`
}

func ParseAction(raw []byte) (TeachingAction, error) {
	var action TeachingAction
	if err := json.Unmarshal(raw, &action); err != nil {
		return TeachingAction{}, fmt.Errorf("%w: invalid JSON: %v", ErrInvalidAction, err)
	}
	if err := action.Validate(); err != nil {
		return TeachingAction{}, err
	}
	return action, nil
}

func (a TeachingAction) Validate() error {
	if a.SchemaVersion != SchemaVersion {
		return fmt.Errorf("%w: unsupported schema_version %q", ErrInvalidAction, a.SchemaVersion)
	}
	if a.ActionID == "" {
		return fmt.Errorf("%w: action_id is required", ErrInvalidAction)
	}
	if a.Sequence < 1 {
		return fmt.Errorf("%w: sequence must be at least 1", ErrInvalidAction)
	}
	if a.ExpectedPresentationVersion < 0 {
		return fmt.Errorf("%w: expected_presentation_version must not be negative", ErrInvalidAction)
	}
	if a.Teacher.Message == "" {
		return fmt.Errorf("%w: teacher.message is required", ErrInvalidAction)
	}
	if len(a.Presentation.Commands) == 0 {
		return fmt.Errorf("%w: presentation.commands must not be empty", ErrInvalidAction)
	}
	for _, command := range a.Presentation.Commands {
		if err := command.Validate(); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidAction, err)
		}
	}
	if err := a.validateInteraction(); err != nil {
		return err
	}
	switch a.Completion.WaitFor {
	case CompletionPresentationComplete, CompletionStudentResponse, CompletionStudentTaskComplete:
		return nil
	default:
		return fmt.Errorf("%w: unsupported completion.wait_for %q", ErrInvalidAction, a.Completion.WaitFor)
	}
}

func (a TeachingAction) validateInteraction() error {
	if a.Interaction == nil {
		return nil
	}
	if a.Interaction.Prompt == "" {
		return fmt.Errorf("%w: interaction.prompt is required", ErrInvalidAction)
	}
	switch a.Interaction.Type {
	case InteractionFreeText, InteractionNumeric:
		return nil
	case InteractionMultipleChoice:
		if len(a.Interaction.Options) < 2 {
			return fmt.Errorf("%w: multiple_choice needs at least two options", ErrInvalidAction)
		}
		for _, option := range a.Interaction.Options {
			if option.ID == "" || option.Label == "" {
				return fmt.Errorf("%w: multiple_choice options need id and label", ErrInvalidAction)
			}
		}
		return nil
	default:
		return fmt.Errorf("%w: unsupported interaction type %q", ErrInvalidAction, a.Interaction.Type)
	}
}

func (a TeachingAction) fingerprint() string {
	raw, err := json.Marshal(a)
	if err != nil {
		return a.ActionID
	}
	return string(raw)
}
