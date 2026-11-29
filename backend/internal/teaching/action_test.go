package teaching

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pathshala/backend/internal/whiteboard"
)

const contractsDir = "../../../contracts"

func TestLoadLessonFixture(t *testing.T) {
	lesson, err := LoadLesson(contractsDir)
	if err != nil {
		t.Fatalf("LoadLesson: %v", err)
	}
	if lesson.LessonID != "lesson-linear-equations-01" || lesson.Grade != 7 {
		t.Fatalf("unexpected lesson identity: %+v", lesson)
	}
	if len(lesson.LearningObjectives) != 4 || len(lesson.Prerequisites) != 3 {
		t.Fatalf("unexpected lesson content: %+v", lesson)
	}
	if !lesson.Assessment.RequireReasoning {
		t.Fatal("assessment must require reasoning")
	}
	if lesson.InitialEquation.Left.Constant != 5 || lesson.InitialEquation.Right.Constant != 12 {
		t.Fatalf("unexpected initial equation: %+v", lesson.InitialEquation)
	}
}

func TestParseActionFixture(t *testing.T) {
	action, err := LoadAction(contractsDir, DemoActionFixture)
	if err != nil {
		t.Fatalf("LoadAction: %v", err)
	}
	if action.ActionID != "lesson-01-step-01" || action.Sequence != 1 || action.ExpectedPresentationVersion != 0 {
		t.Fatalf("unexpected action identity: %+v", action)
	}
	if len(action.Presentation.Commands) != 4 {
		t.Fatalf("got %d commands, want 4", len(action.Presentation.Commands))
	}
	if action.Interaction == nil || action.Interaction.Type != InteractionFreeText {
		t.Fatalf("unexpected interaction: %+v", action.Interaction)
	}
	if action.Completion.WaitFor != CompletionStudentResponse {
		t.Fatalf("unexpected completion: %+v", action.Completion)
	}
}

func TestParseActionRejectsInvalidData(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(contractsDir, "examples", DemoActionFixture))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	base := string(raw)

	tests := []struct {
		name string
		raw  string
	}{
		{"malformed JSON", `{`},
		{"missing action_id", strings.Replace(base, `"action_id": "lesson-01-step-01",`, "", 1)},
		{"unsupported interaction", strings.Replace(base, `"type": "free_text"`, `"type": "voice"`, 1)},
		{"unknown command", strings.Replace(base, `"type": "highlight"`, `"type": "teleport"`, 1)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseAction([]byte(tc.raw)); !errors.Is(err, ErrInvalidAction) {
				t.Fatalf("expected ErrInvalidAction, got %v", err)
			}
		})
	}
}

func TestMultipleChoiceNeedsOptions(t *testing.T) {
	action := TeachingAction{
		SchemaVersion:               SchemaVersion,
		ActionID:                    "action-1",
		Sequence:                    1,
		ExpectedPresentationVersion: 0,
		Teacher:                     Teacher{Message: "Pick one"},
		Presentation:                Presentation{Commands: []whiteboard.Command{{Type: whiteboard.CommandClear}}},
		Interaction:                 &Interaction{Type: InteractionMultipleChoice, Prompt: "Which value?"},
		Completion:                  Completion{WaitFor: CompletionStudentResponse},
	}
	if err := action.Validate(); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("expected ErrInvalidAction, got %v", err)
	}
	action.Interaction.Options = []ChoiceOption{
		{ID: "a", Label: "7"},
		{ID: "b", Label: "8"},
	}
	if err := action.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}
