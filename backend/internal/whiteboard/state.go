package whiteboard

import (
	"encoding/json"
	"fmt"

	"pathshala/backend/internal/equation"
)

const (
	SchemaVersion = "1.0"

	ObjectTypeEquation   = "equation"
	ObjectTypeText       = "text"
	ObjectTypeAnnotation = "annotation"
	ObjectTypeDiagram    = "diagram"

	ContentKindEquation   = ObjectTypeEquation
	ContentKindText       = ObjectTypeText
	ContentKindAnnotation = ObjectTypeAnnotation
	ContentKindDiagram    = ObjectTypeDiagram

	SideLeft  = "left"
	SideRight = "right"

	TermVariable = "variable"
	TermConstant = "constant"
	TermAll      = "all"
)

type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type HighlightTarget struct {
	Side string `json:"side"`
	Term string `json:"term"`
}

type EquationContent struct {
	Kind       string            `json:"kind"`
	Equation   equation.Equation `json:"equation"`
	Highlights []HighlightTarget `json:"highlights"`
}

type TextContent struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type AnnotationContent struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type DiagramContent struct {
	Kind        string `json:"kind"`
	Description string `json:"description"`
}

type Content interface {
	kind() string
}

func (c EquationContent) kind() string   { return c.Kind }
func (c TextContent) kind() string       { return c.Kind }
func (c AnnotationContent) kind() string { return c.Kind }
func (c DiagramContent) kind() string    { return c.Kind }

type Object struct {
	ObjectID string   `json:"object_id"`
	Type     string   `json:"type"`
	Position Position `json:"position"`
	Visible  bool     `json:"visible"`
	Content  Content  `json:"content"`
}

func (o *Object) UnmarshalJSON(data []byte) error {
	var wire struct {
		ObjectID string          `json:"object_id"`
		Type     string          `json:"type"`
		Position Position        `json:"position"`
		Visible  bool            `json:"visible"`
		Content  json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	o.ObjectID = wire.ObjectID
	o.Type = wire.Type
	o.Position = wire.Position
	o.Visible = wire.Visible

	switch wire.Type {
	case ObjectTypeEquation:
		var content EquationContent
		if err := json.Unmarshal(wire.Content, &content); err != nil {
			return err
		}
		o.Content = content
	case ObjectTypeText:
		var content TextContent
		if err := json.Unmarshal(wire.Content, &content); err != nil {
			return err
		}
		o.Content = content
	case ObjectTypeAnnotation:
		var content AnnotationContent
		if err := json.Unmarshal(wire.Content, &content); err != nil {
			return err
		}
		o.Content = content
	case ObjectTypeDiagram:
		var content DiagramContent
		if err := json.Unmarshal(wire.Content, &content); err != nil {
			return err
		}
		o.Content = content
	default:
		return fmt.Errorf("%w: unknown object type %q", ErrInvalidState, wire.Type)
	}
	return nil
}

type State struct {
	SchemaVersion string   `json:"schema_version"`
	BoardID       string   `json:"board_id"`
	Version       int      `json:"version"`
	LessonID      string   `json:"lesson_id"`
	Objects       []Object `json:"objects"`
}

func NewEquationContent(value equation.Equation) EquationContent {
	return EquationContent{
		Kind:       ContentKindEquation,
		Equation:   value,
		Highlights: []HighlightTarget{},
	}
}

func NewState(boardID, lessonID string, initial equation.Equation) (State, error) {
	if boardID == "" || lessonID == "" {
		return State{}, fmt.Errorf("%w: board_id and lesson_id are required", ErrInvalidState)
	}
	if err := initial.Validate(); err != nil {
		return State{}, fmt.Errorf("%w: %v", ErrInvalidState, err)
	}

	return State{
		SchemaVersion: SchemaVersion,
		BoardID:       boardID,
		Version:       0,
		LessonID:      lessonID,
		Objects: []Object{
			{
				ObjectID: "equation-1",
				Type:     ObjectTypeEquation,
				Position: Position{X: 40, Y: 40},
				Visible:  true,
				Content:  NewEquationContent(initial),
			},
		},
	}, nil
}

func (s State) Validate() error {
	if s.SchemaVersion != SchemaVersion {
		return fmt.Errorf("%w: unsupported schema_version %q", ErrInvalidState, s.SchemaVersion)
	}
	if s.BoardID == "" || s.LessonID == "" {
		return fmt.Errorf("%w: board_id and lesson_id are required", ErrInvalidState)
	}
	if s.Version < 0 {
		return fmt.Errorf("%w: version must not be negative", ErrInvalidState)
	}
	if s.Objects == nil {
		return fmt.Errorf("%w: objects must be an array", ErrInvalidState)
	}

	seen := make(map[string]bool, len(s.Objects))
	for _, object := range s.Objects {
		if object.ObjectID == "" {
			return fmt.Errorf("%w: object_id is required", ErrInvalidState)
		}
		if seen[object.ObjectID] {
			return fmt.Errorf("%w: duplicate object_id %q", ErrInvalidState, object.ObjectID)
		}
		seen[object.ObjectID] = true
		if object.Content == nil || object.Content.kind() != object.Type {
			return fmt.Errorf("%w: object %q type and content kind differ", ErrInvalidState, object.ObjectID)
		}
		if object.Type == ObjectTypeEquation {
			content, ok := object.Content.(EquationContent)
			if !ok {
				return fmt.Errorf("%w: object %q has invalid equation content", ErrInvalidState, object.ObjectID)
			}
			if err := content.Equation.Validate(); err != nil {
				return fmt.Errorf("%w: object %q: %v", ErrInvalidState, object.ObjectID, err)
			}
		}
	}
	return nil
}

func cloneState(state State) State {
	clone := state
	clone.Objects = make([]Object, len(state.Objects))
	for i, object := range state.Objects {
		clone.Objects[i] = object
		switch content := object.Content.(type) {
		case EquationContent:
			highlights := make([]HighlightTarget, len(content.Highlights))
			copy(highlights, content.Highlights)
			content.Highlights = highlights
			clone.Objects[i].Content = content
		}
	}
	return clone
}
