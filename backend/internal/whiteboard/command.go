package whiteboard

import (
	"fmt"

	"pathshala/backend/internal/equation"
)

const (
	CommandDisplayEquation   = "display_equation"
	CommandHighlight         = "highlight"
	CommandTransformEquation = "transform_equation"
	CommandAnnotate          = "annotate"
	CommandRemove            = "remove"
	CommandClear             = "clear"
)

type AnnotationPayload struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type Command struct {
	Type      string              `json:"type"`
	ObjectID  string              `json:"object_id,omitempty"`
	Equation  *equation.Equation  `json:"equation,omitempty"`
	Target    *HighlightTarget    `json:"target,omitempty"`
	Operation *equation.Operation `json:"operation,omitempty"`
	Position  *Position           `json:"position,omitempty"`
	Content   *AnnotationPayload  `json:"content,omitempty"`
}

func (c Command) Validate() error {
	switch c.Type {
	case CommandDisplayEquation:
		if c.ObjectID == "" || c.Equation == nil {
			return fmt.Errorf("%w: %s requires object_id and equation", ErrInvalidCommand, c.Type)
		}
		if err := c.Equation.Validate(); err != nil {
			return fmt.Errorf("%w: %s has invalid equation: %v", ErrInvalidCommand, c.Type, err)
		}
		return nil
	case CommandHighlight:
		if c.ObjectID == "" || c.Target == nil {
			return fmt.Errorf("%w: %s requires object_id and target", ErrInvalidCommand, c.Type)
		}
		if c.Target.Side != SideLeft && c.Target.Side != SideRight {
			return fmt.Errorf("%w: target side must be %q or %q, got %q", ErrInvalidCommand, SideLeft, SideRight, c.Target.Side)
		}
		if c.Target.Term != TermVariable && c.Target.Term != TermConstant && c.Target.Term != TermAll {
			return fmt.Errorf("%w: target term must be %q, %q or %q, got %q", ErrInvalidCommand, TermVariable, TermConstant, TermAll, c.Target.Term)
		}
		return nil
	case CommandTransformEquation:
		if c.ObjectID == "" || c.Operation == nil {
			return fmt.Errorf("%w: %s requires object_id and operation", ErrInvalidCommand, c.Type)
		}
		return nil
	case CommandAnnotate:
		if c.ObjectID == "" || c.Position == nil || c.Content == nil {
			return fmt.Errorf("%w: %s requires object_id, position and content", ErrInvalidCommand, c.Type)
		}
		if c.Content.Kind != ContentKindAnnotation || c.Content.Text == "" {
			return fmt.Errorf("%w: %s requires annotation content with text", ErrInvalidCommand, c.Type)
		}
		return nil
	case CommandRemove:
		if c.ObjectID == "" {
			return fmt.Errorf("%w: %s requires object_id", ErrInvalidCommand, c.Type)
		}
		return nil
	case CommandClear:
		return nil
	default:
		return fmt.Errorf("%w: unknown command type %q", ErrInvalidCommand, c.Type)
	}
}
