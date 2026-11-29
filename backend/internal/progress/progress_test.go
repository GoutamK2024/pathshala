package progress

import (
	"testing"

	"pathshala/backend/internal/equation"
	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/teaching"
)

func testLesson() teaching.LessonSpec {
	return teaching.LessonSpec{
		SchemaVersion: teaching.LessonSchemaVersion,
		LessonID:      "lesson-linear-equations-01",
		LearningObjectives: []teaching.LearningObjective{
			{ID: "obj-equality", Text: "Equality means both sides have the same value."},
			{ID: "obj-balance", Text: "The same operation preserves equality."},
			{ID: "obj-solve", Text: "Solve x + 5 = 12."},
			{ID: "obj-justify", Text: "Explain the solution."},
		},
		InitialEquation: equation.Equation{
			Left:  equation.Term{Variable: "x", Coefficient: 1, Constant: 5},
			Right: equation.Term{Variable: "x", Coefficient: 0, Constant: 12},
		},
	}
}

func statusFor(t *testing.T, snapshot Progress, objectiveID ObjectiveID) ObjectiveStatus {
	t.Helper()
	for _, objective := range snapshot.Objectives {
		if objective.ID == objectiveID {
			return objective.Status
		}
	}
	t.Fatalf("objective %q not found", objectiveID)
	return ""
}

func evidenceFor(t *testing.T, snapshot Progress, objectiveID ObjectiveID) []Evidence {
	t.Helper()
	for _, objective := range snapshot.Objectives {
		if objective.ID == objectiveID {
			return objective.Evidence
		}
	}
	t.Fatalf("objective %q not found", objectiveID)
	return nil
}

func TestInitialProgressAndActionAppliedOnlySetsInProgress(t *testing.T) {
	tracker, err := NewTracker(testLesson())
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}

	snapshot := tracker.Snapshot()
	if snapshot.Completed {
		t.Fatal("new lesson should not be complete")
	}
	for _, objective := range snapshot.Objectives {
		if objective.Status != StatusNotStarted {
			t.Fatalf("objective %s started as %s", objective.ID, objective.Status)
		}
	}

	tracker.MarkActionApplied(Step1ActionID)
	snapshot = tracker.Snapshot()
	if statusFor(t, snapshot, ObjectiveEquality) != StatusInProgress {
		t.Fatalf("equality status = %s", statusFor(t, snapshot, ObjectiveEquality))
	}
	if statusFor(t, snapshot, ObjectiveBalance) != StatusInProgress {
		t.Fatalf("balance status = %s", statusFor(t, snapshot, ObjectiveBalance))
	}
	for _, objective := range snapshot.Objectives {
		if len(objective.Evidence) != 0 {
			t.Fatalf("action completion created evidence for %s", objective.ID)
		}
	}
}

func TestResponseEvidenceDemonstratesObjectives(t *testing.T) {
	tracker, err := NewTracker(testLesson())
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}
	result := evaluation.Result{
		ActionID:  Step1ActionID,
		Outcome:   evaluation.OutcomeUnderstood,
		Evaluator: evaluation.EvaluatorID,
	}

	tracker.MarkActionApplied(Step1ActionID)
	tracker.RecordResponse(Step1ActionID, "event-1", "Both sides have the same value, and subtracting 5 from both sides keeps them equal.", result)
	tracker.RecordResponse(SolveActionID, "event-2", "7", evaluation.Result{})
	tracker.RecordResponse(JustifyActionID, "event-3", "Substituting x = 7 gives 7 plus 5 equals 12, so the solution is correct.", evaluation.Result{})

	snapshot := tracker.Snapshot()
	if !snapshot.Completed {
		t.Fatalf("lesson not complete: %+v", snapshot)
	}
	for _, objective := range snapshot.Objectives {
		if objective.Status != StatusDemonstrated {
			t.Fatalf("objective %s status = %s", objective.ID, objective.Status)
		}
		if len(objective.Evidence) == 0 {
			t.Fatalf("objective %s has no evidence", objective.ID)
		}
	}

	tracker.RecordResponse(Step1ActionID, "event-1", "Both sides have the same value, and subtracting 5 from both sides keeps them equal.", result)
	if got := len(tracker.Snapshot().Objectives[0].Evidence); got != 1 {
		t.Fatalf("duplicate evidence count = %d", got)
	}
}

func TestInsufficientResponseOnlySetsInProgress(t *testing.T) {
	tracker, err := NewTracker(testLesson())
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}

	tracker.RecordResponse(Step1ActionID, "event-1", "I guessed.", evaluation.Result{
		Outcome:   evaluation.OutcomeInconclusive,
		Evaluator: evaluation.EvaluatorID,
	})
	snapshot := tracker.Snapshot()
	if statusFor(t, snapshot, ObjectiveEquality) != StatusInProgress {
		t.Fatalf("equality status = %s", statusFor(t, snapshot, ObjectiveEquality))
	}
	if len(snapshot.Objectives[0].Evidence) != 0 {
		t.Fatal("insufficient response created evidence")
	}
}

func TestResetClearsProgress(t *testing.T) {
	tracker, err := NewTracker(testLesson())
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}
	tracker.RecordResponse(SolveActionID, "event-1", "7", evaluation.Result{})
	tracker.Reset()

	snapshot := tracker.Snapshot()
	if snapshot.Completed {
		t.Fatal("reset lesson should not be complete")
	}
	for _, objective := range snapshot.Objectives {
		if objective.Status != StatusNotStarted || len(objective.Evidence) != 0 {
			t.Fatalf("objective %s not reset: %+v", objective.ID, objective)
		}
	}
}

func TestValidateMappingsRejectsUnknownObjectiveAndAction(t *testing.T) {
	lesson := testLesson()
	actionIDs := MappedActionIDs()

	if err := ValidateMappings(lesson, actionIDs); err != nil {
		t.Fatalf("valid mappings: %v", err)
	}

	lesson.LearningObjectives = append(lesson.LearningObjectives, teaching.LearningObjective{
		ID:   "obj-unmapped",
		Text: "Unmapped objective.",
	})
	if err := ValidateMappings(lesson, actionIDs); err == nil {
		t.Fatal("expected error for lesson objective without mapping")
	}

	lesson = testLesson()
	lesson.LearningObjectives = lesson.LearningObjectives[1:]
	if err := ValidateMappings(lesson, actionIDs); err == nil {
		t.Fatal("expected error for missing mapped objective")
	}

	if err := ValidateMappings(testLesson(), []string{Step1ActionID}); err == nil {
		t.Fatal("expected error for missing mapped action")
	}
}

func TestDemonstratedStatusDoesNotRegressOnWeakEvidence(t *testing.T) {
	tracker, err := NewTracker(testLesson())
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}
	tracker.RecordResponse(SolveActionID, "event-1", "7", evaluation.Result{})
	tracker.RecordResponse(SolveActionID, "event-2", "I guessed.", evaluation.Result{
		Outcome: evaluation.OutcomeInconclusive,
	})

	snapshot := tracker.Snapshot()
	if statusFor(t, snapshot, ObjectiveSolve) != StatusDemonstrated {
		t.Fatalf("solve status regressed to %s", statusFor(t, snapshot, ObjectiveSolve))
	}
	if got := len(evidenceFor(t, snapshot, ObjectiveSolve)); got != 1 {
		t.Fatalf("weak response changed evidence count to %d", got)
	}
}

func TestEvidenceCarriesActionEventEvaluatorAndOutcome(t *testing.T) {
	tracker, err := NewTracker(testLesson())
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}
	result := evaluation.Result{
		Outcome:   evaluation.OutcomeUnderstood,
		Evaluator: evaluation.EvaluatorID,
	}
	tracker.RecordResponse(Step1ActionID, "event-metadata", "Both sides have the same value, and subtracting 5 from both sides keeps them equal.", result)

	snapshot := tracker.Snapshot()
	for _, objectiveID := range []ObjectiveID{ObjectiveEquality, ObjectiveBalance} {
		evidence := evidenceFor(t, snapshot, objectiveID)
		if len(evidence) != 1 {
			t.Fatalf("%s evidence count = %d", objectiveID, len(evidence))
		}
		if evidence[0].ActionID != Step1ActionID || evidence[0].EventID != "event-metadata" {
			t.Fatalf("%s evidence identifiers = %+v", objectiveID, evidence[0])
		}
		if evidence[0].Evaluator != evaluation.EvaluatorID || evidence[0].Outcome != evaluation.OutcomeUnderstood {
			t.Fatalf("%s evidence evaluation = %+v", objectiveID, evidence[0])
		}
		if evidence[0].Detail == "" {
			t.Fatalf("%s evidence has no detail", objectiveID)
		}
	}
}
