package progress

import (
	"testing"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/lessonv2"
)

const (
	step1ActionID   = "lesson-01-step-01"
	solveActionID   = "lesson-01-step-03"
	justifyActionID = "lesson-01-step-04"
	neutralActionID = "lesson-01-neutral"
)

func testConfig() Config {
	return Config{
		LessonID: "lesson-linear-equations-01",
		Solution: 7,
		Objectives: []ObjectiveDefinition{
			{
				ID:                  ObjectiveEquality,
				Text:                "Equality means both sides have the same value.",
				MasteryRule:         lessonv2.MasteryRuleEqualitySameValue,
				EvidenceRequirement: lessonv2.EvidenceSameValueExplanation,
			},
			{
				ID:                  ObjectiveBalance,
				Text:                "The same operation preserves equality.",
				MasteryRule:         lessonv2.MasteryRuleSameOperationBalance,
				EvidenceRequirement: lessonv2.EvidenceSameOperationExplanation,
			},
			{
				ID:                  ObjectiveSolve,
				Text:                "Solve x + 5 = 12.",
				MasteryRule:         lessonv2.MasteryRuleNumericSolution,
				EvidenceRequirement: lessonv2.EvidenceNumericSolution,
			},
			{
				ID:                  ObjectiveJustify,
				Text:                "Explain the solution.",
				MasteryRule:         lessonv2.MasteryRuleSubstitutionCheck,
				EvidenceRequirement: lessonv2.EvidenceSubstitutionVerification,
			},
		},
		ObjectivesByAction: map[string][]ObjectiveID{
			step1ActionID:   {ObjectiveEquality, ObjectiveBalance},
			solveActionID:   {ObjectiveSolve},
			justifyActionID: {ObjectiveJustify},
			neutralActionID: {},
		},
	}
}

func newTestTracker(t *testing.T) *Tracker {
	t.Helper()
	tracker, err := NewTracker(testConfig())
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}
	return tracker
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
	tracker := newTestTracker(t)
	snapshot := tracker.Snapshot()
	if snapshot.Completed {
		t.Fatal("new lesson should not be complete")
	}
	for _, objective := range snapshot.Objectives {
		if objective.Status != StatusNotStarted {
			t.Fatalf("objective %s started as %s", objective.ID, objective.Status)
		}
	}

	tracker.MarkActionApplied(step1ActionID)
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
	tracker := newTestTracker(t)
	result := evaluation.Result{
		ActionID:  step1ActionID,
		Outcome:   evaluation.OutcomeUnderstood,
		Evaluator: evaluation.EvaluatorID,
	}

	tracker.MarkActionApplied(step1ActionID)
	tracker.RecordResponse(step1ActionID, "event-1", "Both sides have the same value, and subtracting 5 from both sides keeps them equal.", result)
	tracker.RecordResponse(solveActionID, "event-2", "7", evaluation.Result{})
	tracker.RecordResponse(justifyActionID, "event-3", "Substituting x = 7 gives 7 plus 5 equals 12, so the solution is correct.", evaluation.Result{})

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

	tracker.RecordResponse(step1ActionID, "event-1", "Both sides have the same value, and subtracting 5 from both sides keeps them equal.", result)
	if got := len(tracker.Snapshot().Objectives[0].Evidence); got != 1 {
		t.Fatalf("duplicate evidence count = %d", got)
	}
}

func TestInsufficientResponseOnlySetsInProgress(t *testing.T) {
	tracker := newTestTracker(t)
	tracker.RecordResponse(step1ActionID, "event-1", "I guessed.", evaluation.Result{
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
	tracker := newTestTracker(t)
	tracker.RecordResponse(solveActionID, "event-1", "7", evaluation.Result{})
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

func TestNewTrackerRejectsInvalidConfig(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{
			name: "unknown objective reference",
			mutate: func(cfg *Config) {
				cfg.ObjectivesByAction[step1ActionID] = []ObjectiveID{ObjectiveEquality, "obj-unknown"}
			},
		},
		{
			name: "unsupported mastery rule",
			mutate: func(cfg *Config) {
				cfg.Objectives[0].MasteryRule = lessonv2.MasteryRule("unsupported_rule")
			},
		},
		{
			name: "wrong evidence requirement",
			mutate: func(cfg *Config) {
				cfg.Objectives[0].EvidenceRequirement = lessonv2.EvidenceNumericSolution
			},
		},
		{
			name: "duplicate objective",
			mutate: func(cfg *Config) {
				cfg.Objectives = append(cfg.Objectives, cfg.Objectives[0])
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig()
			tc.mutate(&cfg)
			if _, err := NewTracker(cfg); err == nil {
				t.Fatal("expected config error")
			}
		})
	}
}

func TestAssociationsControlWhichObjectiveReceivesEvidence(t *testing.T) {
	cfg := testConfig()
	cfg.ObjectivesByAction = map[string][]ObjectiveID{
		neutralActionID: {ObjectiveSolve},
	}
	tracker, err := NewTracker(cfg)
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}

	tracker.RecordResponse(step1ActionID, "event-ignored", "7", evaluation.Result{})
	snapshot := tracker.Snapshot()
	if statusFor(t, snapshot, ObjectiveSolve) != StatusNotStarted {
		t.Fatalf("solve status = %s", statusFor(t, snapshot, ObjectiveSolve))
	}
	if len(evidenceFor(t, snapshot, ObjectiveSolve)) != 0 {
		t.Fatal("unassociated action created evidence")
	}

	tracker.RecordResponse(neutralActionID, "event-associated", "7", evaluation.Result{})
	snapshot = tracker.Snapshot()
	if statusFor(t, snapshot, ObjectiveSolve) != StatusDemonstrated {
		t.Fatalf("solve status = %s", statusFor(t, snapshot, ObjectiveSolve))
	}
	if len(evidenceFor(t, snapshot, ObjectiveSolve)) != 1 {
		t.Fatalf("solve evidence count = %d", len(evidenceFor(t, snapshot, ObjectiveSolve)))
	}
}

func TestObjectiveNeutralActionWithoutContextCreatesNoEvidence(t *testing.T) {
	tracker := newTestTracker(t)
	tracker.MarkActionApplied(neutralActionID)
	tracker.RecordResponse(neutralActionID, "event-neutral", "Both sides have the same value.", evaluation.Result{
		Outcome:   evaluation.OutcomeUnderstood,
		Evaluator: evaluation.EvaluatorID,
	})

	snapshot := tracker.Snapshot()
	for _, objective := range snapshot.Objectives {
		if objective.Status != StatusNotStarted {
			t.Fatalf("objective %s status = %s", objective.ID, objective.Status)
		}
		if len(objective.Evidence) != 0 {
			t.Fatalf("objective %s got evidence from neutral action", objective.ID)
		}
	}
}

func TestExplicitObjectiveContextUsesSameDetectorsAndDedupes(t *testing.T) {
	tracker := newTestTracker(t)
	tracker.MarkActionApplied(neutralActionID)
	result := evaluation.Result{Outcome: evaluation.OutcomeInconclusive, Evaluator: evaluation.EvaluatorID}
	response := "Both sides have the same value, and subtracting 5 from both sides keeps them equal."

	tracker.RecordResponseForObjectives(neutralActionID, "event-context", response, result, []ObjectiveID{ObjectiveEquality, ObjectiveBalance})
	tracker.RecordResponseForObjectives(neutralActionID, "event-context", response, result, []ObjectiveID{ObjectiveEquality, ObjectiveBalance})

	snapshot := tracker.Snapshot()
	for _, objectiveID := range []ObjectiveID{ObjectiveEquality, ObjectiveBalance} {
		if statusFor(t, snapshot, objectiveID) != StatusDemonstrated {
			t.Fatalf("%s status = %s", objectiveID, statusFor(t, snapshot, objectiveID))
		}
		if got := len(evidenceFor(t, snapshot, objectiveID)); got != 1 {
			t.Fatalf("%s evidence count = %d", objectiveID, got)
		}
		if got := evidenceFor(t, snapshot, objectiveID)[0].ActionID; got != neutralActionID {
			t.Fatalf("%s evidence action = %q", objectiveID, got)
		}
	}
	if statusFor(t, snapshot, ObjectiveSolve) != StatusNotStarted {
		t.Fatalf("solve status = %s", statusFor(t, snapshot, ObjectiveSolve))
	}
}

func TestDemonstratedStatusDoesNotRegressOnWeakEvidence(t *testing.T) {
	tracker := newTestTracker(t)
	tracker.RecordResponse(solveActionID, "event-1", "7", evaluation.Result{})
	tracker.RecordResponse(solveActionID, "event-2", "I guessed.", evaluation.Result{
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
	tracker := newTestTracker(t)
	result := evaluation.Result{
		Outcome:   evaluation.OutcomeUnderstood,
		Evaluator: evaluation.EvaluatorID,
	}
	tracker.RecordResponse(step1ActionID, "event-metadata", "Both sides have the same value, and subtracting 5 from both sides keeps them equal.", result)

	snapshot := tracker.Snapshot()
	for _, objectiveID := range []ObjectiveID{ObjectiveEquality, ObjectiveBalance} {
		evidence := evidenceFor(t, snapshot, objectiveID)
		if len(evidence) != 1 {
			t.Fatalf("%s evidence count = %d", objectiveID, len(evidence))
		}
		if evidence[0].ActionID != step1ActionID || evidence[0].EventID != "event-metadata" {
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

func TestEvidenceUsesTypedKeyWithoutDelimiterCollisions(t *testing.T) {
	cfg := testConfig()
	cfg.Objectives[0].ID = ObjectiveID("obj|a")
	cfg.Objectives[1].ID = ObjectiveID("obj")
	cfg.ObjectivesByAction = map[string][]ObjectiveID{
		"act":   {ObjectiveID("obj|a")},
		"a|act": {ObjectiveID("obj")},
	}
	tracker, err := NewTracker(cfg)
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}

	result := evaluation.Result{Outcome: evaluation.OutcomeUnderstood, Evaluator: evaluation.EvaluatorID}
	tracker.RecordResponseForObjectives("act", "event-1", "Both sides have the same value.", result, []ObjectiveID{ObjectiveID("obj|a")})
	tracker.RecordResponseForObjectives("a|act", "event-1", "Subtracting 5 from both sides keeps them equal.", result, []ObjectiveID{ObjectiveID("obj")})

	snapshot := tracker.Snapshot()
	for _, objectiveID := range []ObjectiveID{ObjectiveID("obj|a"), ObjectiveID("obj")} {
		if statusFor(t, snapshot, objectiveID) != StatusDemonstrated {
			t.Fatalf("%s status = %s", objectiveID, statusFor(t, snapshot, objectiveID))
		}
		if got := len(evidenceFor(t, snapshot, objectiveID)); got != 1 {
			t.Fatalf("%s evidence count = %d", objectiveID, got)
		}
	}
}
