package whiteboard_test

import (
	"encoding/json"
	"testing"

	"pathshala/backend/internal/api"
	"pathshala/backend/internal/equation"
	"pathshala/backend/internal/whiteboard"
)

func TestStateJSONConformsToContract(t *testing.T) {
	validator, err := api.LoadSchemas("../../../contracts")
	if err != nil {
		t.Fatalf("LoadSchemas: %v", err)
	}

	value, err := equation.NewEquation(
		equation.Term{Variable: equation.Variable, Coefficient: 1, Constant: 5},
		equation.Term{Variable: equation.Variable, Coefficient: 0, Constant: 12},
	)
	if err != nil {
		t.Fatalf("NewEquation: %v", err)
	}
	state, err := whiteboard.NewState("board-lesson-01", "lesson-linear-equations-01", value)
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}

	initialJSON, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal initial state: %v", err)
	}
	if err := validator.ValidateWhiteboardState(initialJSON); err != nil {
		t.Fatalf("initial state violates contract: %v", err)
	}

	operation, err := equation.NewOperation(equation.OperationSubtract, 5, equation.ScopeBoth)
	if err != nil {
		t.Fatalf("NewOperation: %v", err)
	}
	engine, err := whiteboard.NewEngine(state, equation.Transformer{})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	updated, err := engine.Apply(0, []whiteboard.Command{
		{Type: whiteboard.CommandHighlight, ObjectID: "equation-1", Target: &whiteboard.HighlightTarget{Side: whiteboard.SideLeft, Term: whiteboard.TermConstant}},
		{Type: whiteboard.CommandAnnotate, ObjectID: "annotation-1", Position: &whiteboard.Position{X: 24, Y: 120}, Content: &whiteboard.AnnotationPayload{Kind: whiteboard.ContentKindAnnotation, Text: "Subtract 5 from both sides"}},
		{Type: whiteboard.CommandTransformEquation, ObjectID: "equation-1", Operation: &operation},
	})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	updatedJSON, err := json.Marshal(updated)
	if err != nil {
		t.Fatalf("marshal updated state: %v", err)
	}
	if err := validator.ValidateWhiteboardState(updatedJSON); err != nil {
		t.Fatalf("updated state violates contract: %v", err)
	}
}
