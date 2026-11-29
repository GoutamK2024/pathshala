package whiteboard

import (
	"fmt"
	"sync"

	"pathshala/backend/internal/equation"
)

type EquationTransformer interface {
	Apply(value equation.Equation, operation equation.Operation) (equation.Equation, error)
}

type Engine struct {
	mu          sync.Mutex
	state       State
	transformer EquationTransformer
}

func NewEngine(state State, transformer EquationTransformer) (*Engine, error) {
	if transformer == nil {
		return nil, fmt.Errorf("%w: equation transformer is required", ErrInvalidEngine)
	}
	if err := state.Validate(); err != nil {
		return nil, err
	}
	return &Engine{state: cloneState(state), transformer: transformer}, nil
}

func (e *Engine) Snapshot() State {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneState(e.state)
}

func (e *Engine) Reset(state State) error {
	if err := state.Validate(); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.state = cloneState(state)
	return nil
}

func (e *Engine) Apply(expectedVersion int, commands []Command) (State, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if expectedVersion != e.state.Version {
		return State{}, fmt.Errorf("%w: expected version %d, current version %d", ErrVersionConflict, expectedVersion, e.state.Version)
	}
	if len(commands) == 0 {
		return State{}, fmt.Errorf("%w: at least one command is required", ErrInvalidCommand)
	}

	next := cloneState(e.state)
	for _, command := range commands {
		if err := e.applyCommand(&next, command); err != nil {
			return State{}, err
		}
	}

	next.Version++
	if err := next.Validate(); err != nil {
		return State{}, err
	}
	e.state = next
	return cloneState(e.state), nil
}

func (e *Engine) applyCommand(state *State, command Command) error {
	if err := command.Validate(); err != nil {
		return err
	}

	switch command.Type {
	case CommandDisplayEquation:
		index, found := objectIndex(*state, command.ObjectID)
		if !found {
			state.Objects = append(state.Objects, Object{
				ObjectID: command.ObjectID,
				Type:     ObjectTypeEquation,
				Position: Position{X: 40, Y: 40},
				Visible:  true,
				Content:  NewEquationContent(*command.Equation),
			})
			return nil
		}
		if state.Objects[index].Type != ObjectTypeEquation {
			return fmt.Errorf("%w: object %q is not an equation", ErrInvalidCommand, command.ObjectID)
		}
		state.Objects[index].Content = NewEquationContent(*command.Equation)
		return nil

	case CommandHighlight:
		index, found := objectIndex(*state, command.ObjectID)
		if !found {
			return fmt.Errorf("%w: %q", ErrObjectNotFound, command.ObjectID)
		}
		object := &state.Objects[index]
		if !object.Visible || object.Type != ObjectTypeEquation {
			return fmt.Errorf("%w: %q is not a visible equation", ErrObjectNotFound, command.ObjectID)
		}
		content, ok := object.Content.(EquationContent)
		if !ok {
			return fmt.Errorf("%w: %q has invalid equation content", ErrInvalidState, command.ObjectID)
		}
		for _, existing := range content.Highlights {
			if existing == *command.Target {
				return nil
			}
		}
		content.Highlights = append(content.Highlights, *command.Target)
		object.Content = content
		return nil

	case CommandTransformEquation:
		index, found := objectIndex(*state, command.ObjectID)
		if !found {
			return fmt.Errorf("%w: %q", ErrObjectNotFound, command.ObjectID)
		}
		object := &state.Objects[index]
		if !object.Visible || object.Type != ObjectTypeEquation {
			return fmt.Errorf("%w: %q is not a visible equation", ErrObjectNotFound, command.ObjectID)
		}
		content, ok := object.Content.(EquationContent)
		if !ok {
			return fmt.Errorf("%w: %q has invalid equation content", ErrInvalidState, command.ObjectID)
		}
		result, err := e.transformer.Apply(content.Equation, *command.Operation)
		if err != nil {
			return err
		}
		content.Equation = result
		object.Content = content
		return nil

	case CommandAnnotate:
		if _, found := objectIndex(*state, command.ObjectID); found {
			return fmt.Errorf("%w: %q", ErrObjectExists, command.ObjectID)
		}
		state.Objects = append(state.Objects, Object{
			ObjectID: command.ObjectID,
			Type:     ObjectTypeAnnotation,
			Position: *command.Position,
			Visible:  true,
			Content: AnnotationContent{
				Kind: ContentKindAnnotation,
				Text: command.Content.Text,
			},
		})
		return nil

	case CommandRemove:
		index, found := objectIndex(*state, command.ObjectID)
		if !found {
			return fmt.Errorf("%w: %q", ErrObjectNotFound, command.ObjectID)
		}
		state.Objects = append(state.Objects[:index], state.Objects[index+1:]...)
		return nil

	case CommandClear:
		state.Objects = []Object{}
		return nil

	default:
		return fmt.Errorf("%w: unknown command type %q", ErrInvalidCommand, command.Type)
	}
}

func objectIndex(state State, objectID string) (int, bool) {
	for i, object := range state.Objects {
		if object.ObjectID == objectID {
			return i, true
		}
	}
	return 0, false
}
