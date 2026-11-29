package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"pathshala/backend/internal/lessonv2"
	"pathshala/backend/internal/progress"
	"pathshala/backend/internal/teaching"
)

func TestProgressFollowsActionSetObjectiveAssociations(t *testing.T) {
	contracts := copyV2ContractsForTest(t)
	writeMutatedV2Fixture(t, contracts, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
		normal := v2ArrayField(t, doc, "normal_actions")
		first := normal[0].(map[string]interface{})
		first["objectives"] = []interface{}{"obj-equality"}
	})

	server, err := NewServer(DefaultServerConfig(contracts))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	handler := server.Handler()
	if objectiveIDs := server.progress.ObjectivesForAction("lesson-01-step-01"); len(objectiveIDs) != 1 || objectiveIDs[0] != progress.ObjectiveEquality {
		t.Fatalf("step 1 objectives = %v, want equality only", objectiveIDs)
	}
	if applied := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); applied.Code != http.StatusOK {
		t.Fatalf("apply step 1: %d %s", applied.Code, applied.Body.String())
	}
	response := "Subtracting 5 from both sides keeps the equation balanced because both sides change by the same amount."
	if submitted := eventRequest(t, handler, "event-contract-association", "lesson-01-step-01", teaching.EventStudentResponse, response); submitted.Code != http.StatusOK {
		t.Fatalf("submit response: %d %s", submitted.Code, submitted.Body.String())
	}

	snapshot := progressSnapshot(t, handler)
	if got := objectiveStatus(t, snapshot, progress.ObjectiveEquality); got != progress.StatusInProgress {
		t.Fatalf("equality status = %s, want in_progress", got)
	}
	if got := objectiveStatus(t, snapshot, progress.ObjectiveBalance); got != progress.StatusNotStarted {
		t.Fatalf("balance status = %s, want not_started", got)
	}
	if got := len(evidenceForObjective(t, snapshot, progress.ObjectiveBalance)); got != 0 {
		t.Fatalf("balance evidence count = %d, want 0", got)
	}
}

func TestEvaluationContextIsScopedToAdaptiveActionAndResponse(t *testing.T) {
	server := newTestServer(t)
	server.setPendingEvaluationContext("source-1", "event-source-1", "follow-up-1", []progress.ObjectiveID{progress.ObjectiveBalance})

	if got := server.bindEvaluationContext("other-action", "event-1"); len(got) != 0 {
		t.Fatalf("wrong action inherited objectives = %v", got)
	}
	first := server.bindEvaluationContext("follow-up-1", "event-1")
	if len(first) != 1 || first[0] != progress.ObjectiveBalance {
		t.Fatalf("bound objectives = %v, want balance", first)
	}
	if _, ok := server.pendingContextsByAction["follow-up-1"]; ok {
		t.Fatal("pending context was not consumed by response binding")
	}
	second := server.bindEvaluationContext("follow-up-1", "event-1")
	if len(second) != 1 || second[0] != progress.ObjectiveBalance {
		t.Fatalf("duplicate bound objectives = %v, want balance", second)
	}

	server.setPendingEvaluationContext("source-2", "event-source-2", "follow-up-2", []progress.ObjectiveID{progress.ObjectiveSolve})
	if _, ok := server.pendingContextsByAction["follow-up-1"]; ok {
		t.Fatal("old pending context survived adaptive branch replacement")
	}
	if len(server.evaluationContexts) != 2 {
		t.Fatalf("evaluation context count = %d, want 2 including bound response", len(server.evaluationContexts))
	}
	if got := server.bindEvaluationContext("follow-up-1", "event-2"); len(got) != 0 {
		t.Fatalf("old action inherited objectives after replacement = %v", got)
	}
	if got := server.bindEvaluationContext("follow-up-1", "event-1"); len(got) != 1 || got[0] != progress.ObjectiveBalance {
		t.Fatalf("bound response lost its original context = %v", got)
	}

	server.resetEvaluationContexts()
	if got := server.bindEvaluationContext("follow-up-1", "event-1"); len(got) != 0 {
		t.Fatalf("bound context survived reset = %v", got)
	}
}

func TestAskFollowUpUsesInheritedContextWithoutChangingAssociation(t *testing.T) {
	server := newTestServer(t)
	handler := server.Handler()
	if applied := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); applied.Code != http.StatusOK {
		t.Fatalf("apply step 1: %d %s", applied.Code, applied.Body.String())
	}
	if submitted := eventRequest(t, handler, "event-source-follow-up", "lesson-01-step-01", teaching.EventStudentResponse, "Because that's the rule."); submitted.Code != http.StatusOK {
		t.Fatalf("submit source response: %d %s", submitted.Code, submitted.Body.String())
	}
	evaluated := request(t, handler, http.MethodPost, evaluationPath("lesson-01-step-01"), "")
	if evaluated.Code != http.StatusOK {
		t.Fatalf("evaluate source response: %d %s", evaluated.Code, evaluated.Body.String())
	}
	adaptiveRaw := request(t, handler, http.MethodPost, adaptivePath("lesson-01-step-01"), "")
	if adaptiveRaw.Code != http.StatusOK {
		t.Fatalf("apply adaptive action: %d %s", adaptiveRaw.Code, adaptiveRaw.Body.String())
	}
	var adaptive adaptiveResponse
	if err := json.Unmarshal(adaptiveRaw.Body.Bytes(), &adaptive); err != nil {
		t.Fatalf("decode adaptive response: %v", err)
	}
	actionID := adaptive.Action.ActionID
	if actionID != "lesson-01-adaptive-ask-follow-up" {
		t.Fatalf("adaptive action = %q, want ask_follow_up", actionID)
	}
	if objectiveIDs := server.progress.ObjectivesForAction(actionID); len(objectiveIDs) != 0 {
		t.Fatalf("ask_follow_up objectives = %v, want empty", objectiveIDs)
	}

	response := "Both sides stay equal when we do the same thing."
	first := eventRequest(t, handler, "event-inherited-context", actionID, teaching.EventStudentResponse, response)
	if first.Code != http.StatusOK {
		t.Fatalf("submit follow-up response: %d %s", first.Code, first.Body.String())
	}
	duplicate := eventRequest(t, handler, "event-inherited-context", actionID, teaching.EventStudentResponse, response)
	if duplicate.Code != http.StatusOK {
		t.Fatalf("duplicate follow-up response: %d %s", duplicate.Code, duplicate.Body.String())
	}

	snapshot := progressSnapshot(t, handler)
	if got := objectiveStatus(t, snapshot, progress.ObjectiveBalance); got != progress.StatusDemonstrated {
		t.Fatalf("balance status = %s, want demonstrated", got)
	}
	if got := objectiveStatus(t, snapshot, progress.ObjectiveEquality); got != progress.StatusInProgress {
		t.Fatalf("equality status = %s, want in_progress", got)
	}
	if got := len(evidenceForObjective(t, snapshot, progress.ObjectiveBalance)); got != 1 {
		t.Fatalf("balance evidence count = %d, want 1", got)
	}
}

func evidenceForObjective(t *testing.T, snapshot progress.Progress, objectiveID progress.ObjectiveID) []progress.Evidence {
	t.Helper()
	for _, objective := range snapshot.Objectives {
		if objective.ID == objectiveID {
			return objective.Evidence
		}
	}
	t.Fatalf("objective %q not found", objectiveID)
	return nil
}
