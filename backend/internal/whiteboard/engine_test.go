package whiteboard

import (
	"errors"
	"testing"

	"pathshala/backend/internal/equation"
)

func testEquation(t *testing.T) equation.Equation {
	t.Helper()
	value, err := equation.NewEquation(
		equation.Term{Variable: equation.Variable, Coefficient: 1, Constant: 5},
		equation.Term{Variable: equation.Variable, Coefficient: 0, Constant: 12},
	)
	if err != nil {
		t.Fatalf("NewEquation: %v", err)
	}
	return value
}

func testState(t *testing.T) State {
	t.Helper()
	state, err := NewState("board-lesson-01", "lesson-linear-equations-01", testEquation(t))
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}
	return state
}

type fakeTransformer struct {
	result equation.Equation
	err    error
	calls  int
}

func (f *fakeTransformer) Apply(value equation.Equation, operation equation.Operation) (equation.Equation, error) {
	f.calls++
	if f.err != nil {
		return equation.Equation{}, f.err
	}
	return f.result, nil
}

func TestNewState(t *testing.T) {
	state := testState(t)
	if err := state.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if state.Version != 0 || len(state.Objects) != 1 {
		t.Fatalf("unexpected initial state: %+v", state)
	}
	object := state.Objects[0]
	if object.ObjectID != "equation-1" || object.Type != ObjectTypeEquation || !object.Visible {
		t.Fatalf("unexpected initial object: %+v", object)
	}
	content, ok := object.Content.(EquationContent)
	if !ok {
		t.Fatalf("expected EquationContent, got %T", object.Content)
	}
	if !content.Equation.Equal(testEquation(t)) || len(content.Highlights) != 0 {
		t.Fatalf("unexpected equation content: %+v", content)
	}
}

func TestNewStateRejectsInvalidInput(t *testing.T) {
	if _, err := NewState("", "lesson-1", testEquation(t)); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("expected ErrInvalidState for empty board id, got %v", err)
	}
	invalid := equation.Equation{
		Left:  equation.Term{Variable: "y", Coefficient: 1, Constant: 5},
		Right: equation.Term{Variable: equation.Variable, Coefficient: 0, Constant: 12},
	}
	if _, err := NewState("board-1", "lesson-1", invalid); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("expected ErrInvalidState for invalid equation, got %v", err)
	}
}

func TestCloneStateDoesNotShareHighlights(t *testing.T) {
	state := testState(t)
	clone := cloneState(state)
	content := clone.Objects[0].Content.(EquationContent)
	content.Highlights = append(content.Highlights, HighlightTarget{Side: SideLeft, Term: TermConstant})
	clone.Objects[0].Content = content

	original := state.Objects[0].Content.(EquationContent)
	if len(original.Highlights) != 0 {
		t.Fatal("clone modified the original highlights")
	}
}

func TestEngineAppliesDemoCommands(t *testing.T) {
	engine, err := NewEngine(testState(t), equation.Transformer{})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	operation, err := equation.NewOperation(equation.OperationSubtract, 5, equation.ScopeBoth)
	if err != nil {
		t.Fatalf("NewOperation: %v", err)
	}
	solved := equation.Equation{
		Left:  equation.Term{Variable: equation.Variable, Coefficient: 1, Constant: 0},
		Right: equation.Term{Variable: equation.Variable, Coefficient: 0, Constant: 7},
	}

	state, err := engine.Apply(0, []Command{
		{Type: CommandHighlight, ObjectID: "equation-1", Target: &HighlightTarget{Side: SideLeft, Term: TermConstant}},
		{Type: CommandHighlight, ObjectID: "equation-1", Target: &HighlightTarget{Side: SideRight, Term: TermAll}},
		{Type: CommandAnnotate, ObjectID: "annotation-1", Position: &Position{X: 24, Y: 120}, Content: &AnnotationPayload{Kind: ContentKindAnnotation, Text: "Subtract 5 from both sides"}},
		{Type: CommandTransformEquation, ObjectID: "equation-1", Operation: &operation},
	})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if state.Version != 1 {
		t.Fatalf("got version %d, want 1", state.Version)
	}
	if len(state.Objects) != 2 {
		t.Fatalf("got %d objects, want 2", len(state.Objects))
	}

	content, ok := state.Objects[0].Content.(EquationContent)
	if !ok {
		t.Fatalf("expected EquationContent, got %T", state.Objects[0].Content)
	}
	if !content.Equation.Equal(solved) {
		t.Fatalf("got equation %+v, want %+v", content.Equation, solved)
	}
	if len(content.Highlights) != 2 {
		t.Fatalf("highlights should persist after transformation, got %+v", content.Highlights)
	}
	annotation, ok := state.Objects[1].Content.(AnnotationContent)
	if !ok || annotation.Text != "Subtract 5 from both sides" {
		t.Fatalf("unexpected annotation: %+v", state.Objects[1].Content)
	}
	if engine.Snapshot().Version != state.Version {
		t.Fatal("snapshot does not match applied state")
	}
}

func TestEngineRejectsStaleVersion(t *testing.T) {
	engine, err := NewEngine(testState(t), equation.Transformer{})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	if _, err := engine.Apply(1, []Command{{Type: CommandClear}}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}
	if engine.Snapshot().Version != 0 || len(engine.Snapshot().Objects) != 1 {
		t.Fatal("stale apply changed the board")
	}
}

func TestEngineApplyIsAtomic(t *testing.T) {
	engine, err := NewEngine(testState(t), equation.Transformer{})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	_, err = engine.Apply(0, []Command{
		{Type: CommandClear},
		{Type: CommandRemove, ObjectID: "missing"},
	})
	if !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("expected ErrObjectNotFound, got %v", err)
	}
	state := engine.Snapshot()
	if state.Version != 0 || len(state.Objects) != 1 {
		t.Fatalf("failed apply left partial changes: %+v", state)
	}
}

func TestEngineDelegatesTransformation(t *testing.T) {
	solved := equation.Equation{
		Left:  equation.Term{Variable: equation.Variable, Coefficient: 9, Constant: 9},
		Right: equation.Term{Variable: equation.Variable, Coefficient: 9, Constant: 99},
	}
	transformer := &fakeTransformer{result: solved}
	engine, err := NewEngine(testState(t), transformer)
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	operation, err := equation.NewOperation(equation.OperationSubtract, 5, equation.ScopeBoth)
	if err != nil {
		t.Fatalf("NewOperation: %v", err)
	}
	state, err := engine.Apply(0, []Command{{Type: CommandTransformEquation, ObjectID: "equation-1", Operation: &operation}})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if transformer.calls != 1 {
		t.Fatalf("transformer called %d times, want 1", transformer.calls)
	}
	content := state.Objects[0].Content.(EquationContent)
	if !content.Equation.Equal(solved) {
		t.Fatalf("whiteboard did not use transformer result: %+v", content.Equation)
	}
}

func TestEnginePropagatesTransformerError(t *testing.T) {
	transformer := &fakeTransformer{err: equation.ErrInvalidOperation}
	engine, err := NewEngine(testState(t), transformer)
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	operation, err := equation.NewOperation(equation.OperationSubtract, 5, equation.ScopeBoth)
	if err != nil {
		t.Fatalf("NewOperation: %v", err)
	}

	_, err = engine.Apply(0, []Command{{Type: CommandTransformEquation, ObjectID: "equation-1", Operation: &operation}})
	if !errors.Is(err, equation.ErrInvalidOperation) {
		t.Fatalf("expected ErrInvalidOperation, got %v", err)
	}
	if engine.Snapshot().Version != 0 {
		t.Fatal("failed transformation changed the board version")
	}
}

func TestEngineDisplayRemoveClear(t *testing.T) {
	engine, err := NewEngine(testState(t), equation.Transformer{})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	state, err := engine.Apply(0, []Command{{Type: CommandDisplayEquation, ObjectID: "equation-2", Equation: &equation.Equation{
		Left:  equation.Term{Variable: equation.Variable, Coefficient: 1, Constant: 1},
		Right: equation.Term{Variable: equation.Variable, Coefficient: 0, Constant: 2},
	}}})
	if err != nil {
		t.Fatalf("Apply display_equation: %v", err)
	}
	if len(state.Objects) != 2 {
		t.Fatalf("got %d objects, want 2", len(state.Objects))
	}

	state, err = engine.Apply(1, []Command{{Type: CommandRemove, ObjectID: "equation-2"}})
	if err != nil {
		t.Fatalf("Apply remove: %v", err)
	}
	if len(state.Objects) != 1 {
		t.Fatalf("got %d objects after remove, want 1", len(state.Objects))
	}

	state, err = engine.Apply(2, []Command{{Type: CommandClear}})
	if err != nil {
		t.Fatalf("Apply clear: %v", err)
	}
	if len(state.Objects) != 0 || state.Version != 3 {
		t.Fatalf("unexpected state after clear: %+v", state)
	}
}

func TestEngineRejectsInvalidCommandsAndReferences(t *testing.T) {
	engine, err := NewEngine(testState(t), equation.Transformer{})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	tests := []struct {
		name    string
		command Command
		want    error
	}{
		{"unknown type", Command{Type: "teleport"}, ErrInvalidCommand},
		{"missing highlight target", Command{Type: CommandHighlight, ObjectID: "equation-1"}, ErrInvalidCommand},
		{"missing object", Command{Type: CommandHighlight, ObjectID: "missing", Target: &HighlightTarget{Side: SideLeft, Term: TermConstant}}, ErrObjectNotFound},
		{"duplicate annotation", Command{Type: CommandAnnotate, ObjectID: "equation-1", Position: &Position{}, Content: &AnnotationPayload{Kind: ContentKindAnnotation, Text: "note"}}, ErrObjectExists},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := engine.Apply(0, []Command{tc.command})
			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
		})
	}
}

func TestNewEngineRejectsMissingTransformer(t *testing.T) {
	if _, err := NewEngine(testState(t), nil); !errors.Is(err, ErrInvalidEngine) {
		t.Fatalf("expected ErrInvalidEngine, got %v", err)
	}
}

func TestEngineReset(t *testing.T) {
	engine, err := NewEngine(testState(t), equation.Transformer{})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	if _, err := engine.Apply(0, []Command{{Type: CommandClear}}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if err := engine.Reset(testState(t)); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	state := engine.Snapshot()
	if state.Version != 0 || len(state.Objects) != 1 {
		t.Fatalf("reset did not restore initial state: %+v", state)
	}
}
