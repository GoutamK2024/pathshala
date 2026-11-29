package teaching

import (
	"errors"
	"testing"

	"pathshala/backend/internal/equation"
	"pathshala/backend/internal/whiteboard"
)

func newTestProcessor(t *testing.T) *Processor {
	t.Helper()
	lesson, err := LoadLesson(contractsDir)
	if err != nil {
		t.Fatalf("LoadLesson: %v", err)
	}
	state, err := whiteboard.NewState("board-lesson-01", lesson.LessonID, lesson.InitialEquation)
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}
	engine, err := whiteboard.NewEngine(state, equation.Transformer{})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	processor, err := NewProcessor(engine)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}
	return processor
}

func demoAction(t *testing.T) TeachingAction {
	t.Helper()
	action, err := LoadAction(contractsDir, "step-1.json")
	if err != nil {
		t.Fatalf("LoadAction: %v", err)
	}
	return action
}

func nextAction(action TeachingAction, id string, sequence, version int, commands ...whiteboard.Command) TeachingAction {
	action.ActionID = id
	action.Sequence = sequence
	action.ExpectedPresentationVersion = version
	action.Presentation.Commands = commands
	return action
}

func testEvent(eventID, actionID, eventType, response string) RuntimeEvent {
	return RuntimeEvent{
		SchemaVersion: SchemaVersion,
		EventID:       eventID,
		ActionID:      actionID,
		Type:          eventType,
		Response:      response,
	}
}

func TestProcessAppliesDemoAction(t *testing.T) {
	processor := newTestProcessor(t)

	result, state, err := processor.Process(demoAction(t))
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if !result.Applied || result.Idempotent || result.Version != 1 || result.CommandsApplied != 4 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.TeacherMessage == "" {
		t.Fatal("teacher message missing from execution result")
	}
	if state.Version != 1 || len(state.Objects) != 2 {
		t.Fatalf("unexpected board state: %+v", state)
	}
	content, ok := state.Objects[0].Content.(whiteboard.EquationContent)
	if !ok || content.Equation.Right.Constant != 7 {
		t.Fatalf("unexpected transformed equation: %+v", state.Objects[0].Content)
	}
}

func TestProcessRejectsInvalidAction(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	action.ActionID = ""

	if _, _, err := processor.Process(action); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("expected ErrInvalidAction, got %v", err)
	}
}

func TestProcessRejectsSequenceMismatch(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	action.Sequence = 2

	if _, _, err := processor.Process(action); !errors.Is(err, ErrSequenceMismatch) {
		t.Fatalf("expected ErrSequenceMismatch, got %v", err)
	}
}

func TestProcessRejectsStaleVersion(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	action.ExpectedPresentationVersion = 1

	if _, _, err := processor.Process(action); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}
}

func TestProcessRejectsNextActionBeforeCompletion(t *testing.T) {
	processor := newTestProcessor(t)
	first := demoAction(t)
	if _, _, err := processor.Process(first); err != nil {
		t.Fatalf("Process first action: %v", err)
	}

	second := nextAction(first, "lesson-01-step-02", 2, 1, whiteboard.Command{Type: whiteboard.CommandClear})
	if _, _, err := processor.Process(second); !errors.Is(err, ErrCompletionRequired) {
		t.Fatalf("expected ErrCompletionRequired, got %v", err)
	}
}

func TestProcessAppliesNextActionAfterCompletion(t *testing.T) {
	processor := newTestProcessor(t)
	first := demoAction(t)
	if _, _, err := processor.Process(first); err != nil {
		t.Fatalf("Process first action: %v", err)
	}
	event := testEvent("event-apply-1", first.ActionID, EventStudentResponse, "Both sides changed equally.")
	if _, err := processor.SubmitEvent(event); err != nil {
		t.Fatalf("SubmitEvent: %v", err)
	}

	second := nextAction(first, "lesson-01-step-02", 2, 1, whiteboard.Command{Type: whiteboard.CommandClear})
	_, state, err := processor.Process(second)
	if err != nil {
		t.Fatalf("Process second action: %v", err)
	}
	if state.Version != 2 {
		t.Fatalf("expected version 2 after second action, got %d", state.Version)
	}
}

func TestProcessRejectsStaleVersionAfterAdvance(t *testing.T) {
	processor := newTestProcessor(t)
	first := demoAction(t)
	if _, _, err := processor.Process(first); err != nil {
		t.Fatalf("Process first action: %v", err)
	}
	event := testEvent("event-stale-version", first.ActionID, EventStudentResponse, "Both sides changed equally.")
	if _, err := processor.SubmitEvent(event); err != nil {
		t.Fatalf("SubmitEvent: %v", err)
	}

	stale := nextAction(first, "lesson-01-step-02", 2, 0, whiteboard.Command{Type: whiteboard.CommandClear})
	if _, _, err := processor.Process(stale); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict after advance, got %v", err)
	}
}

func TestSubmitEventValidStudentResponse(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	if _, _, err := processor.Process(action); err != nil {
		t.Fatalf("Process: %v", err)
	}

	event := testEvent("event-valid", action.ActionID, EventStudentResponse, "Both sides changed equally.")
	result, err := processor.SubmitEvent(event)
	if err != nil {
		t.Fatalf("SubmitEvent: %v", err)
	}
	if !result.Applied || result.Idempotent || !result.ActionCompleted {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestAcceptedResponseIsStoredByActionID(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	if _, _, err := processor.Process(action); err != nil {
		t.Fatalf("Process: %v", err)
	}
	event := testEvent("event-stored", action.ActionID, EventStudentResponse, "Both sides changed equally.")
	if _, err := processor.SubmitEvent(event); err != nil {
		t.Fatalf("SubmitEvent: %v", err)
	}

	stored, ok := processor.AcceptedResponse(action.ActionID)
	if !ok {
		t.Fatal("expected accepted response to be available")
	}
	if stored != event {
		t.Fatalf("stored response %+v does not match event %+v", stored, event)
	}

	stored.Response = "A mutated response."
	again, ok := processor.AcceptedResponse(action.ActionID)
	if !ok || again.Response != event.Response {
		t.Fatalf("caller mutation changed stored response: %+v", again)
	}
}

func TestAcceptedResponseUnknownActionReturnsFalse(t *testing.T) {
	processor := newTestProcessor(t)
	if _, ok := processor.AcceptedResponse("missing-action"); ok {
		t.Fatal("expected no accepted response for unknown action")
	}
}

func TestAcceptedResponseClearedOnReset(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	if _, _, err := processor.Process(action); err != nil {
		t.Fatalf("Process: %v", err)
	}
	event := testEvent("event-reset-response", action.ActionID, EventStudentResponse, "Both sides changed equally.")
	if _, err := processor.SubmitEvent(event); err != nil {
		t.Fatalf("SubmitEvent: %v", err)
	}

	processor.Reset()
	if _, ok := processor.AcceptedResponse(action.ActionID); ok {
		t.Fatal("expected accepted response to be cleared by reset")
	}
}

func TestInteractionPromptIsStoredByActionID(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	if _, _, err := processor.Process(action); err != nil {
		t.Fatalf("Process: %v", err)
	}
	if !processor.HasAction(action.ActionID) {
		t.Fatal("expected processed action to be known")
	}
	prompt, ok := processor.InteractionPrompt(action.ActionID)
	if !ok || prompt != action.Interaction.Prompt {
		t.Fatalf("prompt = %q, ok = %v, want %q", prompt, ok, action.Interaction.Prompt)
	}
}

func TestInteractionPromptUnknownAndMissing(t *testing.T) {
	processor := newTestProcessor(t)
	if processor.HasAction("missing-action") {
		t.Fatal("unknown action should not be known")
	}
	if _, ok := processor.InteractionPrompt("missing-action"); ok {
		t.Fatal("unknown action should not have a prompt")
	}

	action := demoAction(t)
	action.Interaction = nil
	if _, _, err := processor.Process(action); err != nil {
		t.Fatalf("Process: %v", err)
	}
	if _, ok := processor.InteractionPrompt(action.ActionID); ok {
		t.Fatal("action without interaction should not have a prompt")
	}
}

func TestHasActionClearedOnReset(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	if _, _, err := processor.Process(action); err != nil {
		t.Fatalf("Process: %v", err)
	}
	processor.Reset()
	if processor.HasAction(action.ActionID) {
		t.Fatal("expected action to be cleared by reset")
	}
}

func TestSubmitEventRejectsWrongType(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	if _, _, err := processor.Process(action); err != nil {
		t.Fatalf("Process: %v", err)
	}

	event := testEvent("event-wrong", action.ActionID, EventPresentationComplete, "")
	if _, err := processor.SubmitEvent(event); !errors.Is(err, ErrEventTypeMismatch) {
		t.Fatalf("expected ErrEventTypeMismatch, got %v", err)
	}
}

func TestSubmitEventRejectsUnknownAction(t *testing.T) {
	processor := newTestProcessor(t)
	if _, _, err := processor.Process(demoAction(t)); err != nil {
		t.Fatalf("Process: %v", err)
	}

	event := testEvent("event-unknown", "missing-action", EventStudentResponse, "Both sides changed equally.")
	if _, err := processor.SubmitEvent(event); !errors.Is(err, ErrUnknownAction) {
		t.Fatalf("expected ErrUnknownAction, got %v", err)
	}
}

func TestSubmitEventRejectsAlreadyCompletedAction(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	if _, _, err := processor.Process(action); err != nil {
		t.Fatalf("Process: %v", err)
	}
	first := testEvent("event-complete", action.ActionID, EventStudentResponse, "Both sides changed equally.")
	if _, err := processor.SubmitEvent(first); err != nil {
		t.Fatalf("SubmitEvent: %v", err)
	}

	second := testEvent("event-complete-again", action.ActionID, EventStudentResponse, "Both sides changed equally.")
	if _, err := processor.SubmitEvent(second); !errors.Is(err, ErrActionCompleted) {
		t.Fatalf("expected ErrActionCompleted, got %v", err)
	}
}

func TestSubmitEventIdempotentRetryAfterCompletion(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	if _, _, err := processor.Process(action); err != nil {
		t.Fatalf("Process: %v", err)
	}
	event := testEvent("event-idempotent", action.ActionID, EventStudentResponse, "Both sides changed equally.")
	if _, err := processor.SubmitEvent(event); err != nil {
		t.Fatalf("SubmitEvent: %v", err)
	}

	result, err := processor.SubmitEvent(event)
	if err != nil {
		t.Fatalf("idempotent SubmitEvent: %v", err)
	}
	if result.Applied || !result.Idempotent || !result.ActionCompleted || result.EventID != event.EventID {
		t.Fatalf("unexpected idempotent result: %+v", result)
	}
	stored, ok := processor.AcceptedResponse(action.ActionID)
	if !ok || stored != event {
		t.Fatalf("idempotent retry changed stored response: %+v, ok=%v", stored, ok)
	}
}

func TestSubmitEventRejectsConflictingDuplicateID(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	if _, _, err := processor.Process(action); err != nil {
		t.Fatalf("Process: %v", err)
	}
	first := testEvent("event-duplicate", action.ActionID, EventStudentResponse, "Both sides changed equally.")
	if _, err := processor.SubmitEvent(first); err != nil {
		t.Fatalf("SubmitEvent: %v", err)
	}

	changed := first
	changed.Response = "A different explanation."
	if _, err := processor.SubmitEvent(changed); !errors.Is(err, ErrEventConflict) {
		t.Fatalf("expected ErrEventConflict, got %v", err)
	}
	stored, ok := processor.AcceptedResponse(action.ActionID)
	if !ok || stored != first {
		t.Fatalf("conflicting retry changed stored response: %+v, ok=%v", stored, ok)
	}
}

func TestProcessorResetClearsPendingInteractionState(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	if _, _, err := processor.Process(action); err != nil {
		t.Fatalf("Process: %v", err)
	}

	processor.Reset()
	event := testEvent("event-after-reset", action.ActionID, EventStudentResponse, "Both sides changed equally.")
	if _, err := processor.SubmitEvent(event); !errors.Is(err, ErrUnknownAction) {
		t.Fatalf("expected ErrUnknownAction after reset, got %v", err)
	}

	fresh := nextAction(action, "lesson-01-reset-step", 1, 1, whiteboard.Command{Type: whiteboard.CommandClear})
	if _, _, err := processor.Process(fresh); err != nil {
		t.Fatalf("new action after reset should apply: %v", err)
	}
}

func TestProcessPropagatesCommandErrors(t *testing.T) {
	processor := newTestProcessor(t)
	action := nextAction(demoAction(t), "action-2", 1, 0, whiteboard.Command{
		Type:     whiteboard.CommandRemove,
		ObjectID: "missing",
	})

	if _, _, err := processor.Process(action); !errors.Is(err, whiteboard.ErrObjectNotFound) {
		t.Fatalf("expected ErrObjectNotFound, got %v", err)
	}
	if processor.Sequence() != 0 {
		t.Fatal("failed action advanced the sequence")
	}
}

func TestProcessIdempotentReplayReturnsCurrentState(t *testing.T) {
	processor := newTestProcessor(t)
	first := demoAction(t)

	if _, _, err := processor.Process(first); err != nil {
		t.Fatalf("Process first action: %v", err)
	}
	event := testEvent("event-replay-1", first.ActionID, EventStudentResponse, "Both sides changed equally.")
	if _, err := processor.SubmitEvent(event); err != nil {
		t.Fatalf("SubmitEvent first action: %v", err)
	}
	second := nextAction(first, "lesson-01-step-02", 2, 1, whiteboard.Command{Type: whiteboard.CommandClear})
	second.Teacher.Message = "Clear the board."
	second.Completion.WaitFor = EventPresentationComplete
	if _, state, err := processor.Process(second); err != nil {
		t.Fatalf("Process second action: %v", err)
	} else if state.Version != 2 {
		t.Fatalf("expected version 2 after second action, got %d", state.Version)
	}
	secondEvent := testEvent("event-replay-2", second.ActionID, EventPresentationComplete, "")
	if _, err := processor.SubmitEvent(secondEvent); err != nil {
		t.Fatalf("SubmitEvent second action: %v", err)
	}

	result, state, err := processor.Process(first)
	if err != nil {
		t.Fatalf("Process replay: %v", err)
	}
	if !result.Idempotent || result.Applied {
		t.Fatalf("expected idempotent replay result, got %+v", result)
	}
	if result.Version != 2 || state.Version != 2 {
		t.Fatalf("replay returned stale state: result %+v, state version %d", result, state.Version)
	}
	if result.CommandsApplied != 0 {
		t.Fatalf("replay should not report applied commands, got %d", result.CommandsApplied)
	}
	if result.TeacherMessage != first.Teacher.Message {
		t.Fatalf("expected original teacher message, got %q", result.TeacherMessage)
	}
	if len(state.Objects) != 0 {
		t.Fatalf("expected current (cleared) board, got %d objects", len(state.Objects))
	}
	if processor.Sequence() != 2 {
		t.Fatalf("replay changed sequence to %d", processor.Sequence())
	}

	third := nextAction(first, "lesson-01-step-03", 3, 2, whiteboard.Command{Type: whiteboard.CommandClear})
	if _, _, err := processor.Process(third); err != nil {
		t.Fatalf("action after replay should still apply: %v", err)
	}
}

func TestProcessRejectsReusedActionIDWithDifferentPayload(t *testing.T) {
	processor := newTestProcessor(t)
	action := demoAction(t)
	if _, _, err := processor.Process(action); err != nil {
		t.Fatalf("Process: %v", err)
	}

	changed := action
	changed.Teacher.Message = "A different message."
	if _, _, err := processor.Process(changed); !errors.Is(err, ErrActionConflict) {
		t.Fatalf("expected ErrActionConflict, got %v", err)
	}
}

func TestProcessorReset(t *testing.T) {
	processor := newTestProcessor(t)
	if _, _, err := processor.Process(demoAction(t)); err != nil {
		t.Fatalf("Process: %v", err)
	}

	processor.Reset()
	if processor.Sequence() != 0 {
		t.Fatalf("expected sequence 0 after reset, got %d", processor.Sequence())
	}
	fresh := nextAction(demoAction(t), "lesson-01-reset-step", 1, 1, whiteboard.Command{Type: whiteboard.CommandClear})
	if _, _, err := processor.Process(fresh); err != nil {
		t.Fatalf("new action after processor reset should apply: %v", err)
	}
}

func TestNewProcessorRequiresEngine(t *testing.T) {
	if _, err := NewProcessor(nil); !errors.Is(err, ErrInvalidProcessor) {
		t.Fatalf("expected ErrInvalidProcessor, got %v", err)
	}
}
