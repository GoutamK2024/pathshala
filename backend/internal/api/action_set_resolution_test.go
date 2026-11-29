package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/lessonv2"
	"pathshala/backend/internal/resolution"
	"pathshala/backend/internal/teaching"
)

func decodeTeachingAction(t *testing.T, raw []byte) teaching.TeachingAction {
	t.Helper()
	var action teaching.TeachingAction
	if err := json.Unmarshal(raw, &action); err != nil {
		t.Fatalf("decode teaching action: %v", err)
	}
	return action
}

func TestDemoEndpointUsesFirstActionSetNormalAction(t *testing.T) {
	server := newTestServer(t)
	response := request(t, server.Handler(), http.MethodGet, pathDemoAction, "")
	if response.Code != http.StatusOK {
		t.Fatalf("GET demo action: %d %s", response.Code, response.Body.String())
	}
	got := decodeTeachingAction(t, response.Body.Bytes())
	want, err := server.normalActions.First()
	if err != nil {
		t.Fatalf("first normal action: %v", err)
	}
	if !sameTeachingAction(got, want) {
		t.Fatalf("demo action %+v does not match first Action Set action %+v", got, want)
	}
	if got.ActionID != "lesson-01-step-01" {
		t.Fatalf("demo action_id = %q, want %q", got.ActionID, "lesson-01-step-01")
	}
}

func TestNormalResolutionExcludesAdaptiveActions(t *testing.T) {
	server := newTestServer(t)
	if _, found, err := server.normalActions.Next(2); !errors.Is(err, resolution.ErrActionNotFound) || found {
		t.Fatalf("sequence 2 resolution = found %v, err %v, want ErrActionNotFound", found, err)
	}
}

func TestActionSetDrivenResolutionEndToEnd(t *testing.T) {
	server := newTestServer(t)
	handler := server.Handler()

	firstResponse := request(t, handler, http.MethodGet, pathNextAction, "")
	if firstResponse.Code != http.StatusOK {
		t.Fatalf("GET first action: %d %s", firstResponse.Code, firstResponse.Body.String())
	}
	first := decodeTeachingAction(t, firstResponse.Body.Bytes())
	if first.ActionID != "lesson-01-step-01" {
		t.Fatalf("first action_id = %q, want %q", first.ActionID, "lesson-01-step-01")
	}
	if applied := request(t, handler, http.MethodPost, pathActions, string(firstResponse.Body.Bytes())); applied.Code != http.StatusOK {
		t.Fatalf("apply first action: %d %s", applied.Code, applied.Body.String())
	}
	if response := eventRequest(t, handler, "resolution-event-step-1", first.ActionID, teaching.EventStudentResponse, "Subtracting 5 from both sides keeps the equation balanced because both sides change by the same amount."); response.Code != http.StatusOK {
		t.Fatalf("submit step 1 response: %d %s", response.Code, response.Body.String())
	}

	evaluationRaw := request(t, handler, http.MethodPost, evaluationPath(first.ActionID), "")
	if evaluationRaw.Code != http.StatusOK {
		t.Fatalf("evaluate step 1: %d %s", evaluationRaw.Code, evaluationRaw.Body.String())
	}
	var evaluated evaluationResponse
	if err := json.Unmarshal(evaluationRaw.Body.Bytes(), &evaluated); err != nil {
		t.Fatalf("decode evaluation response: %v", err)
	}
	if evaluated.Decision != evaluation.DecisionProceed {
		t.Fatalf("decision = %q, want %q", evaluated.Decision, evaluation.DecisionProceed)
	}

	adaptiveRaw := request(t, handler, http.MethodPost, adaptivePath(first.ActionID), "")
	if adaptiveRaw.Code != http.StatusOK {
		t.Fatalf("apply adaptive action: %d %s", adaptiveRaw.Code, adaptiveRaw.Body.String())
	}
	var adaptive adaptiveResponse
	if err := json.Unmarshal(adaptiveRaw.Body.Bytes(), &adaptive); err != nil {
		t.Fatalf("decode adaptive response: %v", err)
	}
	if adaptive.Decision != evaluation.DecisionProceed {
		t.Fatalf("adaptive decision = %q, want %q", adaptive.Decision, evaluation.DecisionProceed)
	}
	if adaptive.Action.ActionID != "lesson-01-adaptive-proceed" {
		t.Fatalf("adaptive action_id = %q, want %q", adaptive.Action.ActionID, "lesson-01-adaptive-proceed")
	}
	if response := eventRequest(t, handler, "resolution-event-adaptive", adaptive.Action.ActionID, teaching.EventStudentResponse, "Both sides have the same value."); response.Code != http.StatusOK {
		t.Fatalf("submit adaptive response: %d %s", response.Code, response.Body.String())
	}

	nextResponse := request(t, handler, http.MethodGet, pathNextAction, "")
	if nextResponse.Code != http.StatusOK {
		t.Fatalf("GET next normal action: %d %s", nextResponse.Code, nextResponse.Body.String())
	}
	next := decodeTeachingAction(t, nextResponse.Body.Bytes())
	if next.ActionID != "lesson-01-step-03" {
		t.Fatalf("next action_id = %q, want %q", next.ActionID, "lesson-01-step-03")
	}
	if applied := request(t, handler, http.MethodPost, pathActions, string(nextResponse.Body.Bytes())); applied.Code != http.StatusOK {
		t.Fatalf("apply next normal action: %d %s", applied.Code, applied.Body.String())
	}
	if response := eventRequest(t, handler, "resolution-event-step-3", next.ActionID, teaching.EventStudentResponse, "7"); response.Code != http.StatusOK {
		t.Fatalf("submit step 3 response: %d %s", response.Code, response.Body.String())
	}

	justifyResponse := request(t, handler, http.MethodGet, pathNextAction, "")
	if justifyResponse.Code != http.StatusOK {
		t.Fatalf("GET justify action: %d %s", justifyResponse.Code, justifyResponse.Body.String())
	}
	justify := decodeTeachingAction(t, justifyResponse.Body.Bytes())
	if justify.ActionID != "lesson-01-step-04" {
		t.Fatalf("justify action_id = %q, want %q", justify.ActionID, "lesson-01-step-04")
	}
	if applied := request(t, handler, http.MethodPost, pathActions, string(justifyResponse.Body.Bytes())); applied.Code != http.StatusOK {
		t.Fatalf("apply justify action: %d %s", applied.Code, applied.Body.String())
	}
	if response := eventRequest(t, handler, "resolution-event-step-4", justify.ActionID, teaching.EventStudentResponse, "Substituting x = 7 gives 7 plus 5 equals 12, so the solution is correct."); response.Code != http.StatusOK {
		t.Fatalf("submit step 4 response: %d %s", response.Code, response.Body.String())
	}

	completed := request(t, handler, http.MethodGet, pathNextAction, "")
	if completed.Code != http.StatusNotFound {
		t.Fatalf("GET next after completion: %d %s", completed.Code, completed.Body.String())
	}
}

func TestAdaptiveMappingsMatchActionSetAndAllowEmptyObjectives(t *testing.T) {
	server := newTestServer(t)

	foundAskFollowUp := false
	for _, association := range server.lessonV2.ActionSet.AdaptiveActions {
		if association.Decision == lessonv2.DecisionAskFollowUp {
			foundAskFollowUp = true
			if len(association.Objectives) != 0 {
				t.Fatalf("ask_follow_up objectives = %v, want empty", association.Objectives)
			}
		}
	}
	if !foundAskFollowUp {
		t.Fatal("Action Set has no ask_follow_up association")
	}

	for decision, want := range server.lessonV2.AdaptiveActions {
		got, err := server.selector.Select(evaluation.Decision(decision))
		if err != nil {
			t.Fatalf("Select(%q): %v", decision, err)
		}
		if !sameTeachingAction(got, want) {
			t.Fatalf("selector action %+v does not match Action Set action %+v", got, want)
		}
	}
}

func TestActionApplicationRejectsStaleVersionAfterAdvance(t *testing.T) {
	handler := newTestServer(t).Handler()
	first := request(t, handler, http.MethodGet, pathNextAction, "")
	if first.Code != http.StatusOK {
		t.Fatalf("GET first action: %d %s", first.Code, first.Body.String())
	}
	if applied := request(t, handler, http.MethodPost, pathActions, first.Body.String()); applied.Code != http.StatusOK {
		t.Fatalf("apply first action: %d %s", applied.Code, applied.Body.String())
	}
	if submitted := eventRequest(t, handler, "event-stale-api", "lesson-01-step-01", teaching.EventStudentResponse, "Subtracting 5 from both sides keeps the equation balanced because both sides change by the same amount."); submitted.Code != http.StatusOK {
		t.Fatalf("submit first response: %d %s", submitted.Code, submitted.Body.String())
	}
	adaptive := request(t, handler, http.MethodPost, adaptivePath("lesson-01-step-01"), "")
	if adaptive.Code != http.StatusOK {
		t.Fatalf("apply adaptive action: %d %s", adaptive.Code, adaptive.Body.String())
	}
	var adaptiveResult adaptiveResponse
	if err := json.Unmarshal(adaptive.Body.Bytes(), &adaptiveResult); err != nil {
		t.Fatalf("decode adaptive response: %v", err)
	}
	if submitted := eventRequest(t, handler, "event-stale-api-adaptive", adaptiveResult.Action.ActionID, teaching.EventStudentResponse, "Both sides have the same value."); submitted.Code != http.StatusOK {
		t.Fatalf("submit adaptive response: %d %s", submitted.Code, submitted.Body.String())
	}

	next := request(t, handler, http.MethodGet, pathNextAction, "")
	if next.Code != http.StatusOK {
		t.Fatalf("GET next action: %d %s", next.Code, next.Body.String())
	}
	stale := mutateV2Document(t, next.Body.Bytes(), func(doc map[string]interface{}) {
		doc["expected_presentation_version"] = float64(1)
	})
	if rejected := request(t, handler, http.MethodPost, pathActions, string(stale)); rejected.Code != http.StatusConflict {
		t.Fatalf("apply stale action: %d %s", rejected.Code, rejected.Body.String())
	}
	if applied := request(t, handler, http.MethodPost, pathActions, next.Body.String()); applied.Code != http.StatusOK {
		t.Fatalf("apply current action after stale rejection: %d %s", applied.Code, applied.Body.String())
	}
}

func TestIdempotentReplaysDoNotChangeProgress(t *testing.T) {
	handler := newTestServer(t).Handler()
	first := request(t, handler, http.MethodGet, pathNextAction, "")
	if first.Code != http.StatusOK {
		t.Fatalf("GET first action: %d %s", first.Code, first.Body.String())
	}
	if applied := request(t, handler, http.MethodPost, pathActions, first.Body.String()); applied.Code != http.StatusOK {
		t.Fatalf("apply first action: %d %s", applied.Code, applied.Body.String())
	}
	afterApply := progressSnapshot(t, handler)

	replay := request(t, handler, http.MethodPost, pathActions, first.Body.String())
	if replay.Code != http.StatusOK {
		t.Fatalf("replay first action: %d %s", replay.Code, replay.Body.String())
	}
	var replayed actionResponse
	if err := json.Unmarshal(replay.Body.Bytes(), &replayed); err != nil {
		t.Fatalf("decode replay response: %v", err)
	}
	if !replayed.Execution.Idempotent || replayed.Execution.Applied {
		t.Fatalf("unexpected replay result: %+v", replayed.Execution)
	}
	afterApplyReplay := progressSnapshot(t, handler)
	if !reflect.DeepEqual(afterApply, afterApplyReplay) {
		t.Fatalf("action replay changed progress: %+v != %+v", afterApply, afterApplyReplay)
	}

	eventBody := eventRequest(t, handler, "event-progress-replay", "lesson-01-step-01", teaching.EventStudentResponse, "Both sides changed equally.")
	if eventBody.Code != http.StatusOK {
		t.Fatalf("submit event: %d %s", eventBody.Code, eventBody.Body.String())
	}
	afterEvent := progressSnapshot(t, handler)

	eventReplay := eventRequest(t, handler, "event-progress-replay", "lesson-01-step-01", teaching.EventStudentResponse, "Both sides changed equally.")
	if eventReplay.Code != http.StatusOK {
		t.Fatalf("replay event: %d %s", eventReplay.Code, eventReplay.Body.String())
	}
	var eventResult teaching.EventResult
	if err := json.Unmarshal(eventReplay.Body.Bytes(), &eventResult); err != nil {
		t.Fatalf("decode event replay: %v", err)
	}
	if !eventResult.Idempotent || eventResult.Applied {
		t.Fatalf("unexpected event replay result: %+v", eventResult)
	}
	afterEventReplay := progressSnapshot(t, handler)
	if !reflect.DeepEqual(afterEvent, afterEventReplay) {
		t.Fatalf("event replay changed progress: %+v != %+v", afterEvent, afterEventReplay)
	}
}
