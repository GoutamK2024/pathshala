package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/lessonv2"
	"pathshala/backend/internal/progress"
	"pathshala/backend/internal/teaching"
	"pathshala/backend/internal/whiteboard"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	server, err := NewServer(DefaultServerConfig(contractsDir))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return server
}

func request(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func fixtureBody(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(contractsDir, "examples", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return string(raw)
}

func eventRequest(t *testing.T, handler http.Handler, eventID, actionID, eventType, response string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(teaching.RuntimeEvent{
		SchemaVersion: teaching.SchemaVersion,
		EventID:       eventID,
		ActionID:      actionID,
		Type:          eventType,
		Response:      response,
	})
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	return request(t, handler, http.MethodPost, pathEvents, string(body))
}

func evaluationPath(actionID string) string {
	return pathActions + "/" + actionID + "/evaluate"
}

func adaptivePath(actionID string) string {
	return pathActions + "/" + actionID + "/adaptive"
}

func progressSnapshot(t *testing.T, handler http.Handler) progress.Progress {
	t.Helper()
	response := request(t, handler, http.MethodGet, pathProgress, "")
	if response.Code != http.StatusOK {
		t.Fatalf("GET progress: %d %s", response.Code, response.Body.String())
	}
	var snapshot progress.Progress
	if err := json.Unmarshal(response.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode progress: %v", err)
	}
	return snapshot
}

func objectiveStatus(t *testing.T, snapshot progress.Progress, objectiveID progress.ObjectiveID) progress.ObjectiveStatus {
	t.Helper()
	for _, objective := range snapshot.Objectives {
		if objective.ID == objectiveID {
			return objective.Status
		}
	}
	t.Fatalf("objective %q not found", objectiveID)
	return ""
}

func TestHealthLessonBoardAndDemoEndpoints(t *testing.T) {
	handler := newTestServer(t).Handler()

	health := request(t, handler, http.MethodGet, pathHealth, "")
	if health.Code != http.StatusOK || !strings.Contains(health.Body.String(), `"status":"ok"`) {
		t.Fatalf("unexpected health response: %d %s", health.Code, health.Body.String())
	}

	lessonResponse := request(t, handler, http.MethodGet, pathLesson, "")
	if lessonResponse.Code != http.StatusOK {
		t.Fatalf("GET lesson: %d %s", lessonResponse.Code, lessonResponse.Body.String())
	}
	var lesson teaching.LessonSpec
	if err := json.Unmarshal(lessonResponse.Body.Bytes(), &lesson); err != nil {
		t.Fatalf("decode lesson: %v", err)
	}
	if lesson.Grade != 7 || lesson.LessonID != "lesson-linear-equations-01" {
		t.Fatalf("unexpected lesson: %+v", lesson)
	}

	boardResponse := request(t, handler, http.MethodGet, pathBoard, "")
	var state whiteboard.State
	if err := json.Unmarshal(boardResponse.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode board: %v", err)
	}
	if boardResponse.Code != http.StatusOK || state.Version != 0 || len(state.Objects) != 1 {
		t.Fatalf("unexpected board response: %d %+v", boardResponse.Code, state)
	}

	demoResponse := request(t, handler, http.MethodGet, pathDemoAction, "")
	var action teaching.TeachingAction
	if err := json.Unmarshal(demoResponse.Body.Bytes(), &action); err != nil {
		t.Fatalf("decode demo action: %v", err)
	}
	if demoResponse.Code != http.StatusOK || action.ActionID != "lesson-01-step-01" {
		t.Fatalf("unexpected demo response: %d %s", demoResponse.Code, demoResponse.Body.String())
	}
}

func TestApplyActionAndIdempotentReplay(t *testing.T) {
	handler := newTestServer(t).Handler()
	fixture, err := os.ReadFile(filepath.Join(contractsDir, "examples", "step-1.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	first := request(t, handler, http.MethodPost, pathActions, string(fixture))
	if first.Code != http.StatusOK {
		t.Fatalf("POST action: %d %s", first.Code, first.Body.String())
	}
	var result actionResponse
	if err := json.Unmarshal(first.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode action response: %v", err)
	}
	if !result.Execution.Applied || result.Execution.Idempotent || result.State.Version != 1 {
		t.Fatalf("unexpected execution: %+v", result.Execution)
	}
	content, ok := equationContent(result.State, "equation-1")
	if !ok || content.Equation.Right.Constant != 7 {
		t.Fatalf("unexpected state after action: %+v", result.State)
	}

	replay := request(t, handler, http.MethodPost, pathActions, string(fixture))
	if replay.Code != http.StatusOK {
		t.Fatalf("replay action: %d %s", replay.Code, replay.Body.String())
	}
	var replayResult actionResponse
	if err := json.Unmarshal(replay.Body.Bytes(), &replayResult); err != nil {
		t.Fatalf("decode replay response: %v", err)
	}
	if !replayResult.Execution.Idempotent || replayResult.Execution.Applied || replayResult.State.Version != 1 {
		t.Fatalf("unexpected replay: %+v", replayResult)
	}
}

func TestSubmitRuntimeEventValidStudentResponse(t *testing.T) {
	handler := newTestServer(t).Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}

	response := eventRequest(t, handler, "event-valid", "lesson-01-step-01", teaching.EventStudentResponse, "Both sides changed equally.")
	if response.Code != http.StatusOK {
		t.Fatalf("submit event: %d %s", response.Code, response.Body.String())
	}
	var result eventResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode event response: %v", err)
	}
	if !result.Applied || result.Idempotent || !result.ActionCompleted {
		t.Fatalf("unexpected event result: %+v", result)
	}

	board := request(t, handler, http.MethodGet, pathBoard, "")
	if strings.Contains(board.Body.String(), "Both sides changed equally.") {
		t.Fatal("student response leaked into whiteboard state")
	}
}

func TestSubmitRuntimeEventRejectsUnknownAction(t *testing.T) {
	handler := newTestServer(t).Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}

	response := eventRequest(t, handler, "event-unknown", "missing-action", teaching.EventStudentResponse, "Both sides changed equally.")
	if response.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown action, got %d: %s", response.Code, response.Body.String())
	}
}

func TestSubmitRuntimeEventRejectsAlreadyCompletedAction(t *testing.T) {
	handler := newTestServer(t).Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-complete", "lesson-01-step-01", teaching.EventStudentResponse, "Both sides changed equally."); response.Code != http.StatusOK {
		t.Fatalf("submit first event: %d %s", response.Code, response.Body.String())
	}

	response := eventRequest(t, handler, "event-complete-again", "lesson-01-step-01", teaching.EventStudentResponse, "Both sides changed equally.")
	if response.Code != http.StatusConflict {
		t.Fatalf("expected 409 for completed action, got %d: %s", response.Code, response.Body.String())
	}
}

func TestSubmitRuntimeEventIdempotentRetryAfterCompletion(t *testing.T) {
	handler := newTestServer(t).Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	event := func() *httptest.ResponseRecorder {
		return eventRequest(t, handler, "event-retry", "lesson-01-step-01", teaching.EventStudentResponse, "Both sides changed equally.")
	}
	if response := event(); response.Code != http.StatusOK {
		t.Fatalf("submit first event: %d %s", response.Code, response.Body.String())
	}

	response := event()
	if response.Code != http.StatusOK {
		t.Fatalf("retry event: %d %s", response.Code, response.Body.String())
	}
	var result eventResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode retry response: %v", err)
	}
	if result.Applied || !result.Idempotent || !result.ActionCompleted {
		t.Fatalf("unexpected retry result: %+v", result)
	}
}

func TestSubmitRuntimeEventRejectsConflictingDuplicateID(t *testing.T) {
	handler := newTestServer(t).Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-conflict", "lesson-01-step-01", teaching.EventStudentResponse, "Both sides changed equally."); response.Code != http.StatusOK {
		t.Fatalf("submit first event: %d %s", response.Code, response.Body.String())
	}

	response := eventRequest(t, handler, "event-conflict", "lesson-01-step-01", teaching.EventStudentResponse, "A different explanation.")
	if response.Code != http.StatusConflict {
		t.Fatalf("expected 409 for conflicting event ID, got %d: %s", response.Code, response.Body.String())
	}
}

func TestSubmitRuntimeEventRejectsWrongEventType(t *testing.T) {
	handler := newTestServer(t).Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}

	response := eventRequest(t, handler, "event-wrong-type", "lesson-01-step-01", teaching.EventPresentationComplete, "")
	if response.Code != http.StatusConflict {
		t.Fatalf("expected 409 for wrong event type, got %d: %s", response.Code, response.Body.String())
	}
}

func TestActionCompletionUnlocksAdaptiveProgression(t *testing.T) {
	handler := newTestServer(t).Handler()
	first := fixtureBody(t, "step-1.json")
	unauthoredNext := fixtureBody(t, "step-2.json")
	if response := request(t, handler, http.MethodPost, pathActions, first); response.Code != http.StatusOK {
		t.Fatalf("apply first action: %d %s", response.Code, response.Body.String())
	}

	if response := request(t, handler, http.MethodPost, pathActions, unauthoredNext); response.Code != http.StatusConflict {
		t.Fatalf("expected 409 before completion, got %d: %s", response.Code, response.Body.String())
	}
	pendingNext := request(t, handler, http.MethodGet, pathNextAction, "")
	if pendingNext.Code != http.StatusConflict {
		t.Fatalf("expected 409 for pending next action, got %d: %s", pendingNext.Code, pendingNext.Body.String())
	}
	if response := eventRequest(t, handler, "event-unlock", "lesson-01-step-01", teaching.EventStudentResponse, "Both sides have the same value, and subtracting 5 from both sides keeps them equal."); response.Code != http.StatusOK {
		t.Fatalf("submit event: %d %s", response.Code, response.Body.String())
	}
	if response := request(t, handler, http.MethodPost, pathActions, unauthoredNext); response.Code != http.StatusConflict {
		t.Fatalf("expected 409 for unauthored sequence 2 action, got %d: %s", response.Code, response.Body.String())
	}

	adaptive := request(t, handler, http.MethodPost, adaptivePath("lesson-01-step-01"), "")
	if adaptive.Code != http.StatusOK {
		t.Fatalf("apply adaptive action: %d %s", adaptive.Code, adaptive.Body.String())
	}
	var adaptiveResult adaptiveResponse
	if err := json.Unmarshal(adaptive.Body.Bytes(), &adaptiveResult); err != nil {
		t.Fatalf("decode adaptive response: %v", err)
	}
	if response := eventRequest(t, handler, "event-adaptive-unlock", adaptiveResult.Action.ActionID, teaching.EventStudentResponse, "Both sides stay equal when we do the same thing."); response.Code != http.StatusOK {
		t.Fatalf("submit adaptive event: %d %s", response.Code, response.Body.String())
	}

	nextResponse := request(t, handler, http.MethodGet, pathNextAction, "")
	if nextResponse.Code != http.StatusOK || !strings.Contains(nextResponse.Body.String(), `"lesson-01-step-03"`) {
		t.Fatalf("GET next action: %d %s", nextResponse.Code, nextResponse.Body.String())
	}
	response := request(t, handler, http.MethodPost, pathActions, nextResponse.Body.String())
	if response.Code != http.StatusOK {
		t.Fatalf("apply next authored action: %d %s", response.Code, response.Body.String())
	}
	var result actionResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode next action response: %v", err)
	}
	if result.State.Version != 3 {
		t.Fatalf("expected board version 3, got %d", result.State.Version)
	}
}

func TestResetClearsPendingInteractionState(t *testing.T) {
	handler := newTestServer(t).Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	if response := request(t, handler, http.MethodPost, pathBoardReset, ""); response.Code != http.StatusOK {
		t.Fatalf("reset board: %d %s", response.Code, response.Body.String())
	}

	response := eventRequest(t, handler, "event-after-reset", "lesson-01-step-01", teaching.EventStudentResponse, "Both sides changed equally.")
	if response.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for event after reset, got %d: %s", response.Code, response.Body.String())
	}
	if reapplied := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); reapplied.Code != http.StatusOK {
		t.Fatalf("reapply action after reset: %d %s", reapplied.Code, reapplied.Body.String())
	}
}

func TestSubmitRuntimeEventRejectsMalformedPayloads(t *testing.T) {
	handler := newTestServer(t).Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}

	if response := request(t, handler, http.MethodPost, pathEvents, `{`); response.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed JSON, got %d", response.Code)
	}
	missingResponse := `{"schema_version":"1.0","event_id":"event-bad","action_id":"lesson-01-step-01","type":"student_response"}`
	if response := request(t, handler, http.MethodPost, pathEvents, missingResponse); response.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for schema violation, got %d: %s", response.Code, response.Body.String())
	}
}

func TestApplyActionRejectsInvalidPayloads(t *testing.T) {
	handler := newTestServer(t).Handler()

	malformed := request(t, handler, http.MethodPost, pathActions, `{`)
	if malformed.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed JSON, got %d", malformed.Code)
	}

	fixture, err := os.ReadFile(filepath.Join(contractsDir, "examples", "step-1.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	changed := strings.Replace(string(fixture), `"type": "transform_equation"`, `"type": "teleport"`, 1)
	unknownCommand := request(t, handler, http.MethodPost, pathActions, changed)
	if unknownCommand.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for schema violation, got %d: %s", unknownCommand.Code, unknownCommand.Body.String())
	}

	wrongVersion := strings.Replace(string(fixture), `"expected_presentation_version": 0`, `"expected_presentation_version": 5`, 1)
	conflict := request(t, handler, http.MethodPost, pathActions, wrongVersion)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("expected 409 for version conflict, got %d: %s", conflict.Code, conflict.Body.String())
	}
}

func TestSolutionChecksReflectCurrentBoard(t *testing.T) {
	handler := newTestServer(t).Handler()
	fixture, err := os.ReadFile(filepath.Join(contractsDir, "examples", "step-1.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if response := request(t, handler, http.MethodPost, pathActions, string(fixture)); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}

	tests := []struct {
		value int
		valid bool
	}{
		{7, true},
		{8, false},
	}
	for _, tc := range tests {
		body, err := json.Marshal(solutionRequest{ObjectID: "equation-1", Value: tc.value})
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		response := request(t, handler, http.MethodPost, pathSolutionCheck, string(body))
		if response.Code != http.StatusOK {
			t.Fatalf("check %d: %d %s", tc.value, response.Code, response.Body.String())
		}
		var result solutionResponse
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatalf("decode solution response: %v", err)
		}
		if result.Valid != tc.valid {
			t.Fatalf("x = %d: got valid=%v, want %v", tc.value, result.Valid, tc.valid)
		}
		if result.Solution == nil || *result.Solution != 7 {
			t.Fatalf("unexpected solution: %+v", result.Solution)
		}
	}

	missing := request(t, handler, http.MethodPost, pathSolutionCheck, `{"object_id":"missing","value":7}`)
	if missing.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for missing object, got %d", missing.Code)
	}
}

func TestResetBoardRestoresInitialState(t *testing.T) {
	handler := newTestServer(t).Handler()
	fixture, err := os.ReadFile(filepath.Join(contractsDir, "examples", "step-1.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if response := request(t, handler, http.MethodPost, pathActions, string(fixture)); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}

	reset := request(t, handler, http.MethodPost, pathBoardReset, "")
	if reset.Code != http.StatusOK {
		t.Fatalf("reset board: %d %s", reset.Code, reset.Body.String())
	}
	var state whiteboard.State
	if err := json.Unmarshal(reset.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode reset state: %v", err)
	}
	if state.Version != 0 || len(state.Objects) != 1 {
		t.Fatalf("unexpected reset state: %+v", state)
	}

	reapplied := request(t, handler, http.MethodPost, pathActions, string(fixture))
	var result actionResponse
	if err := json.Unmarshal(reapplied.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode reapplied action: %v", err)
	}
	if reapplied.Code != http.StatusOK || result.Execution.Idempotent || result.State.Version != 1 {
		t.Fatalf("action after reset should apply: %d %+v", reapplied.Code, result.Execution)
	}
}

func TestEvaluateAcceptedResponse(t *testing.T) {
	server := newTestServer(t)
	handler := server.Handler()
	actionID := "lesson-01-step-01"
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-evaluate", actionID, teaching.EventStudentResponse, "We subtract the same amount from both sides."); response.Code != http.StatusOK {
		t.Fatalf("submit event: %d %s", response.Code, response.Body.String())
	}

	beforeBoard := request(t, handler, http.MethodGet, pathBoard, "")
	beforeEvent, ok := server.processor.AcceptedResponse(actionID)
	if !ok {
		t.Fatal("expected accepted response to be stored")
	}

	response := request(t, handler, http.MethodPost, evaluationPath(actionID), "")
	if response.Code != http.StatusOK {
		t.Fatalf("evaluate response: %d %s", response.Code, response.Body.String())
	}
	var result evaluationResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode evaluation response: %v", err)
	}
	if result.Evaluation.ActionID != actionID {
		t.Fatalf("unexpected action_id: %q", result.Evaluation.ActionID)
	}
	if result.Evaluation.Outcome != evaluation.OutcomeUnderstood {
		t.Fatalf("outcome = %q, want understood", result.Evaluation.Outcome)
	}
	if result.Decision != evaluation.DecisionProceed {
		t.Fatalf("decision = %q, want proceed", result.Decision)
	}
	if result.Evaluation.Explanation == "" || result.DecisionMessage == "" || result.Evaluation.Evaluator == "" {
		t.Fatalf("missing explanation or decision detail: %+v", result)
	}

	afterBoard := request(t, handler, http.MethodGet, pathBoard, "")
	if beforeBoard.Body.String() != afterBoard.Body.String() {
		t.Fatalf("evaluation changed whiteboard state: before %s, after %s", beforeBoard.Body.String(), afterBoard.Body.String())
	}
	afterEvent, ok := server.processor.AcceptedResponse(actionID)
	if !ok || afterEvent != beforeEvent {
		t.Fatalf("evaluation changed stored event: %+v != %+v", afterEvent, beforeEvent)
	}
}

func TestEvaluateRejectsUnknownAction(t *testing.T) {
	handler := newTestServer(t).Handler()
	response := request(t, handler, http.MethodPost, evaluationPath("missing-action"), "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown action, got %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "unknown teaching action") {
		t.Fatalf("unexpected error body: %s", response.Body.String())
	}
}

func TestEvaluateRejectsMissingResponse(t *testing.T) {
	handler := newTestServer(t).Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}

	response := request(t, handler, http.MethodPost, evaluationPath("lesson-01-step-01"), "")
	if response.Code != http.StatusConflict {
		t.Fatalf("expected 409 for missing response, got %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "no accepted student response") {
		t.Fatalf("unexpected error body: %s", response.Body.String())
	}
}

func TestEvaluateIsRepeatableAndIgnoresRequestBody(t *testing.T) {
	server := newTestServer(t)
	handler := server.Handler()
	actionID := "lesson-01-step-01"
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-evaluate-repeat", actionID, teaching.EventStudentResponse, "Because 12 minus 5 is 7."); response.Code != http.StatusOK {
		t.Fatalf("submit event: %d %s", response.Code, response.Body.String())
	}

	first := request(t, handler, http.MethodPost, evaluationPath(actionID), `{"response":"We subtract the same amount from both sides."}`)
	if first.Code != http.StatusOK {
		t.Fatalf("first evaluation: %d %s", first.Code, first.Body.String())
	}
	var result evaluationResponse
	if err := json.Unmarshal(first.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode evaluation response: %v", err)
	}
	if result.Evaluation.Outcome != evaluation.OutcomePartiallyUnderstood {
		t.Fatalf("request body changed evaluation: %+v", result.Evaluation)
	}
	if result.Decision != evaluation.DecisionClarify {
		t.Fatalf("decision = %q, want clarify", result.Decision)
	}

	second := request(t, handler, http.MethodPost, evaluationPath(actionID), "")
	if second.Code != http.StatusOK {
		t.Fatalf("second evaluation: %d %s", second.Code, second.Body.String())
	}
	if first.Body.String() != second.Body.String() {
		t.Fatalf("repeated evaluation differs: %s != %s", first.Body.String(), second.Body.String())
	}
}

func TestEvaluateRejectsMalformedEvaluationPath(t *testing.T) {
	handler := newTestServer(t).Handler()
	response := request(t, handler, http.MethodPost, pathActions+"/lesson-01-step-01/extra/evaluate", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for malformed path, got %d: %s", response.Code, response.Body.String())
	}
}

func TestAdaptivePathsForAllDecisions(t *testing.T) {
	tests := []struct {
		name                  string
		response              string
		followUpResponse      string
		decision              evaluation.Decision
		actionID              string
		teacherCue            string
		equalityAfterInitial  progress.ObjectiveStatus
		balanceAfterInitial   progress.ObjectiveStatus
		solveAfterAdaptive    progress.ObjectiveStatus
		equalityAfterFollowUp progress.ObjectiveStatus
		balanceAfterFollowUp  progress.ObjectiveStatus
		solveAfterFollowUp    progress.ObjectiveStatus
	}{
		{
			name:                  "understood proceeds",
			response:              "Subtracting 5 from both sides keeps the equation balanced because both sides change by the same amount.",
			followUpResponse:      "Both sides have the same value.",
			decision:              evaluation.DecisionProceed,
			actionID:              "lesson-01-adaptive-proceed",
			teacherCue:            "Try a closely related equation",
			equalityAfterInitial:  progress.StatusInProgress,
			balanceAfterInitial:   progress.StatusDemonstrated,
			solveAfterAdaptive:    progress.StatusInProgress,
			equalityAfterFollowUp: progress.StatusDemonstrated,
			balanceAfterFollowUp:  progress.StatusDemonstrated,
			solveAfterFollowUp:    progress.StatusInProgress,
		},
		{
			name:                  "partial clarifies",
			response:              "Because 12 minus 5 is 7.",
			followUpResponse:      "Both sides have the same value, and subtracting 5 from both sides keeps them equal.",
			decision:              evaluation.DecisionClarify,
			actionID:              "lesson-01-adaptive-clarify",
			teacherCue:            "Think of the equals sign as a balance",
			equalityAfterInitial:  progress.StatusInProgress,
			balanceAfterInitial:   progress.StatusInProgress,
			solveAfterAdaptive:    progress.StatusNotStarted,
			equalityAfterFollowUp: progress.StatusDemonstrated,
			balanceAfterFollowUp:  progress.StatusDemonstrated,
			solveAfterFollowUp:    progress.StatusNotStarted,
		},
		{
			name:                  "misconception remediates",
			response:              "We only subtract 5 from the left side.",
			followUpResponse:      "Only the left side was changed, so the two sides do not have the same value.",
			decision:              evaluation.DecisionRemediate,
			actionID:              "lesson-01-adaptive-remediate",
			teacherCue:            "balance scale",
			equalityAfterInitial:  progress.StatusInProgress,
			balanceAfterInitial:   progress.StatusInProgress,
			solveAfterAdaptive:    progress.StatusNotStarted,
			equalityAfterFollowUp: progress.StatusDemonstrated,
			balanceAfterFollowUp:  progress.StatusInProgress,
			solveAfterFollowUp:    progress.StatusNotStarted,
		},
		{
			name:                  "inconclusive asks follow up",
			response:              "Because that's the rule.",
			followUpResponse:      "Both sides stay equal when we do the same thing.",
			decision:              evaluation.DecisionAskFollowUp,
			actionID:              "lesson-01-adaptive-ask-follow-up",
			teacherCue:            "restate your thinking",
			equalityAfterInitial:  progress.StatusInProgress,
			balanceAfterInitial:   progress.StatusInProgress,
			solveAfterAdaptive:    progress.StatusNotStarted,
			equalityAfterFollowUp: progress.StatusInProgress,
			balanceAfterFollowUp:  progress.StatusDemonstrated,
			solveAfterFollowUp:    progress.StatusNotStarted,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestServer(t)
			handler := server.Handler()
			initialActionID := "lesson-01-step-01"
			if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
				t.Fatalf("apply initial action: %d %s", response.Code, response.Body.String())
			}
			if response := eventRequest(t, handler, "event-adaptive-"+strings.ReplaceAll(tc.name, " ", "-"), initialActionID, teaching.EventStudentResponse, tc.response); response.Code != http.StatusOK {
				t.Fatalf("submit response: %d %s", response.Code, response.Body.String())
			}
			initialProgress := progressSnapshot(t, handler)
			if got := objectiveStatus(t, initialProgress, progress.ObjectiveEquality); got != tc.equalityAfterInitial {
				t.Fatalf("equality status after initial response = %s, want %s", got, tc.equalityAfterInitial)
			}
			if got := objectiveStatus(t, initialProgress, progress.ObjectiveBalance); got != tc.balanceAfterInitial {
				t.Fatalf("balance status after initial response = %s, want %s", got, tc.balanceAfterInitial)
			}

			beforeEvent, ok := server.processor.AcceptedResponse(initialActionID)
			if !ok {
				t.Fatal("expected accepted response before adaptive flow")
			}
			evaluationResponseRaw := request(t, handler, http.MethodPost, evaluationPath(initialActionID), "")
			if evaluationResponseRaw.Code != http.StatusOK {
				t.Fatalf("evaluate response: %d %s", evaluationResponseRaw.Code, evaluationResponseRaw.Body.String())
			}
			var evaluated evaluationResponse
			if err := json.Unmarshal(evaluationResponseRaw.Body.Bytes(), &evaluated); err != nil {
				t.Fatalf("decode evaluation response: %v", err)
			}
			if evaluated.Decision != tc.decision {
				t.Fatalf("decision = %q, want %q", evaluated.Decision, tc.decision)
			}

			adaptiveRaw := request(t, handler, http.MethodPost, adaptivePath(initialActionID), "")
			if adaptiveRaw.Code != http.StatusOK {
				t.Fatalf("apply adaptive action: %d %s", adaptiveRaw.Code, adaptiveRaw.Body.String())
			}
			var adaptive adaptiveResponse
			if err := json.Unmarshal(adaptiveRaw.Body.Bytes(), &adaptive); err != nil {
				t.Fatalf("decode adaptive response: %v", err)
			}
			if adaptive.Decision != tc.decision || adaptive.Evaluation != evaluated.Evaluation {
				t.Fatalf("adaptive result does not match evaluation: %+v", adaptive)
			}
			if adaptive.Action.ActionID != tc.actionID {
				t.Fatalf("action_id = %q, want %q", adaptive.Action.ActionID, tc.actionID)
			}
			wantAction, ok := server.lessonV2.AdaptiveActions[lessonv2.Decision(tc.decision)]
			if !ok {
				t.Fatalf("missing Action Set action for decision %q", tc.decision)
			}
			if !sameTeachingAction(adaptive.Action, wantAction) {
				t.Fatalf("adaptive action %+v does not match Action Set action %+v", adaptive.Action, wantAction)
			}
			if !adaptive.Execution.Applied || adaptive.Execution.Idempotent {
				t.Fatalf("adaptive action was not applied: %+v", adaptive.Execution)
			}
			if adaptive.State.Version != 2 || adaptive.Execution.Version != 2 {
				t.Fatalf("unexpected version after adaptive action: state=%d execution=%d", adaptive.State.Version, adaptive.Execution.Version)
			}
			if !strings.Contains(adaptive.Execution.TeacherMessage, tc.teacherCue) {
				t.Fatalf("teacher message %q missing cue %q", adaptive.Execution.TeacherMessage, tc.teacherCue)
			}
			adaptiveProgress := progressSnapshot(t, handler)
			if got := objectiveStatus(t, adaptiveProgress, progress.ObjectiveSolve); got != tc.solveAfterAdaptive {
				t.Fatalf("solve status after adaptive action = %s, want %s", got, tc.solveAfterAdaptive)
			}

			afterEvent, ok := server.processor.AcceptedResponse(initialActionID)
			if !ok || afterEvent != beforeEvent {
				t.Fatalf("adaptive flow changed stored event: %+v != %+v", afterEvent, beforeEvent)
			}
			reEvaluated := request(t, handler, http.MethodPost, evaluationPath(initialActionID), "")
			if reEvaluated.Body.String() != evaluationResponseRaw.Body.String() {
				t.Fatalf("evaluation changed after adaptive flow: %s != %s", reEvaluated.Body.String(), evaluationResponseRaw.Body.String())
			}

			followUp := eventRequest(t, handler, "event-follow-up-"+strings.ReplaceAll(tc.name, " ", "-"), tc.actionID, teaching.EventStudentResponse, tc.followUpResponse)
			if followUp.Code != http.StatusOK {
				t.Fatalf("complete adaptive action: %d %s", followUp.Code, followUp.Body.String())
			}
			var followUpResult eventResponse
			if err := json.Unmarshal(followUp.Body.Bytes(), &followUpResult); err != nil {
				t.Fatalf("decode follow-up response: %v", err)
			}
			if !followUpResult.ActionCompleted {
				t.Fatalf("adaptive action did not complete: %+v", followUpResult)
			}
			followUpProgress := progressSnapshot(t, handler)
			if got := objectiveStatus(t, followUpProgress, progress.ObjectiveEquality); got != tc.equalityAfterFollowUp {
				t.Fatalf("equality status after follow-up = %s, want %s", got, tc.equalityAfterFollowUp)
			}
			if got := objectiveStatus(t, followUpProgress, progress.ObjectiveBalance); got != tc.balanceAfterFollowUp {
				t.Fatalf("balance status after follow-up = %s, want %s", got, tc.balanceAfterFollowUp)
			}
			if got := objectiveStatus(t, followUpProgress, progress.ObjectiveSolve); got != tc.solveAfterFollowUp {
				t.Fatalf("solve status after follow-up = %s, want %s", got, tc.solveAfterFollowUp)
			}
			if got := objectiveStatus(t, followUpProgress, progress.ObjectiveJustify); got != progress.StatusNotStarted {
				t.Fatalf("justify status after follow-up = %s", got)
			}
		})
	}
}

func TestAdaptiveRequestIsIdempotent(t *testing.T) {
	server := newTestServer(t)
	handler := server.Handler()
	actionID := "lesson-01-step-01"
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply initial action: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-adaptive-idempotent", actionID, teaching.EventStudentResponse, "Subtracting 5 from both sides keeps the equation balanced because both sides change by the same amount."); response.Code != http.StatusOK {
		t.Fatalf("submit response: %d %s", response.Code, response.Body.String())
	}

	firstRaw := request(t, handler, http.MethodPost, adaptivePath(actionID), "")
	if firstRaw.Code != http.StatusOK {
		t.Fatalf("first adaptive request: %d %s", firstRaw.Code, firstRaw.Body.String())
	}
	var first adaptiveResponse
	if err := json.Unmarshal(firstRaw.Body.Bytes(), &first); err != nil {
		t.Fatalf("decode first adaptive response: %v", err)
	}
	secondRaw := request(t, handler, http.MethodPost, adaptivePath(actionID), "")
	if secondRaw.Code != http.StatusOK {
		t.Fatalf("second adaptive request: %d %s", secondRaw.Code, secondRaw.Body.String())
	}
	var second adaptiveResponse
	if err := json.Unmarshal(secondRaw.Body.Bytes(), &second); err != nil {
		t.Fatalf("decode second adaptive response: %v", err)
	}

	if first.Action.ActionID != second.Action.ActionID || first.Decision != second.Decision || first.Evaluation != second.Evaluation {
		t.Fatalf("repeated adaptive request selected a different action: %+v != %+v", first, second)
	}
	if !first.Execution.Applied || first.Execution.Idempotent {
		t.Fatalf("first adaptive execution should apply: %+v", first.Execution)
	}
	if second.Execution.Applied || !second.Execution.Idempotent {
		t.Fatalf("second adaptive execution should be idempotent: %+v", second.Execution)
	}
	if first.State.Version != 2 || second.State.Version != 2 {
		t.Fatalf("versions = %d/%d, want 2/2", first.State.Version, second.State.Version)
	}
}

func TestRepeatedEvaluationDoesNotApplyAction(t *testing.T) {
	server := newTestServer(t)
	handler := server.Handler()
	actionID := "lesson-01-step-01"
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply initial action: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-evaluate-only", actionID, teaching.EventStudentResponse, "We subtract the same amount from both sides."); response.Code != http.StatusOK {
		t.Fatalf("submit response: %d %s", response.Code, response.Body.String())
	}

	first := request(t, handler, http.MethodPost, evaluationPath(actionID), "")
	second := request(t, handler, http.MethodPost, evaluationPath(actionID), "")
	if first.Code != http.StatusOK || second.Code != http.StatusOK || first.Body.String() != second.Body.String() {
		t.Fatalf("repeated evaluation changed: %d %s / %d %s", first.Code, first.Body.String(), second.Code, second.Body.String())
	}
	if server.processor.Sequence() != 1 {
		t.Fatalf("evaluation advanced processor sequence to %d", server.processor.Sequence())
	}
	board := request(t, handler, http.MethodGet, pathBoard, "")
	var state whiteboard.State
	if err := json.Unmarshal(board.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode board: %v", err)
	}
	if state.Version != 1 {
		t.Fatalf("evaluation changed board version to %d", state.Version)
	}
}

func TestAdaptiveRequestRejectsMissingResponseAndUnknownAction(t *testing.T) {
	handler := newTestServer(t).Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply initial action: %d %s", response.Code, response.Body.String())
	}
	missing := request(t, handler, http.MethodPost, adaptivePath("lesson-01-step-01"), "")
	if missing.Code != http.StatusConflict {
		t.Fatalf("expected 409 for missing response, got %d: %s", missing.Code, missing.Body.String())
	}

	unknown := request(t, handler, http.MethodPost, adaptivePath("missing-action"), "")
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown action, got %d: %s", unknown.Code, unknown.Body.String())
	}
}

func TestAdaptiveRequestRejectsMalformedPath(t *testing.T) {
	handler := newTestServer(t).Handler()
	response := request(t, handler, http.MethodPost, pathActions+"/lesson-01-step-01/extra/adaptive", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for malformed path, got %d: %s", response.Code, response.Body.String())
	}
}

func TestCORSPreflight(t *testing.T) {
	handler := newTestServer(t).Handler()
	response := request(t, handler, http.MethodOptions, pathActions, "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for preflight, got %d", response.Code)
	}
	if response.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("missing CORS origin header")
	}
}

func TestCompleteLessonProgressFlow(t *testing.T) {
	handler := newTestServer(t).Handler()

	initial := progressSnapshot(t, handler)
	if initial.Completed {
		t.Fatal("lesson should start incomplete")
	}
	if objectiveStatus(t, initial, progress.ObjectiveEquality) != progress.StatusNotStarted {
		t.Fatalf("initial equality status = %s", objectiveStatus(t, initial, progress.ObjectiveEquality))
	}

	firstAction := request(t, handler, http.MethodGet, pathNextAction, "")
	if firstAction.Code != http.StatusOK || !strings.Contains(firstAction.Body.String(), `"lesson-01-step-01"`) {
		t.Fatalf("GET next action: %d %s", firstAction.Code, firstAction.Body.String())
	}
	if response := request(t, handler, http.MethodPost, pathActions, firstAction.Body.String()); response.Code != http.StatusOK {
		t.Fatalf("apply step 1: %d %s", response.Code, response.Body.String())
	}
	afterApply := progressSnapshot(t, handler)
	if objectiveStatus(t, afterApply, progress.ObjectiveEquality) != progress.StatusInProgress {
		t.Fatalf("equality status after apply = %s", objectiveStatus(t, afterApply, progress.ObjectiveEquality))
	}

	blockedNext := request(t, handler, http.MethodGet, pathNextAction, "")
	if blockedNext.Code != http.StatusConflict {
		t.Fatalf("expected conflict for pending next action, got %d: %s", blockedNext.Code, blockedNext.Body.String())
	}

	step1Response := "Both sides have the same value, and subtracting 5 from both sides keeps them equal."
	if response := eventRequest(t, handler, "event-step-1", "lesson-01-step-01", teaching.EventStudentResponse, step1Response); response.Code != http.StatusOK {
		t.Fatalf("submit step 1 response: %d %s", response.Code, response.Body.String())
	}
	afterReasoning := progressSnapshot(t, handler)
	if objectiveStatus(t, afterReasoning, progress.ObjectiveEquality) != progress.StatusDemonstrated {
		t.Fatalf("equality status after response = %s", objectiveStatus(t, afterReasoning, progress.ObjectiveEquality))
	}
	if objectiveStatus(t, afterReasoning, progress.ObjectiveBalance) != progress.StatusDemonstrated {
		t.Fatalf("balance status after response = %s", objectiveStatus(t, afterReasoning, progress.ObjectiveBalance))
	}

	adaptive := request(t, handler, http.MethodPost, adaptivePath("lesson-01-step-01"), "")
	if adaptive.Code != http.StatusOK {
		t.Fatalf("apply adaptive action: %d %s", adaptive.Code, adaptive.Body.String())
	}
	var adaptiveResult adaptiveResponse
	if err := json.Unmarshal(adaptive.Body.Bytes(), &adaptiveResult); err != nil {
		t.Fatalf("decode adaptive response: %v", err)
	}
	pendingAdaptive := request(t, handler, http.MethodGet, pathNextAction, "")
	if pendingAdaptive.Code != http.StatusConflict {
		t.Fatalf("expected conflict for pending adaptive action, got %d: %s", pendingAdaptive.Code, pendingAdaptive.Body.String())
	}
	if response := eventRequest(t, handler, "event-adaptive", adaptiveResult.Action.ActionID, teaching.EventStudentResponse, "Both sides stay equal when we do the same thing."); response.Code != http.StatusOK {
		t.Fatalf("submit adaptive response: %d %s", response.Code, response.Body.String())
	}

	solveAction := request(t, handler, http.MethodGet, pathNextAction, "")
	if solveAction.Code != http.StatusOK || !strings.Contains(solveAction.Body.String(), `"lesson-01-step-03"`) {
		t.Fatalf("GET solve action: %d %s", solveAction.Code, solveAction.Body.String())
	}
	if response := request(t, handler, http.MethodPost, pathActions, solveAction.Body.String()); response.Code != http.StatusOK {
		t.Fatalf("apply solve action: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-solve", "lesson-01-step-03", teaching.EventStudentResponse, "7"); response.Code != http.StatusOK {
		t.Fatalf("submit solve response: %d %s", response.Code, response.Body.String())
	}
	afterSolve := progressSnapshot(t, handler)
	if objectiveStatus(t, afterSolve, progress.ObjectiveSolve) != progress.StatusDemonstrated {
		t.Fatalf("solve status after response = %s", objectiveStatus(t, afterSolve, progress.ObjectiveSolve))
	}

	justifyAction := request(t, handler, http.MethodGet, pathNextAction, "")
	if justifyAction.Code != http.StatusOK || !strings.Contains(justifyAction.Body.String(), `"lesson-01-step-04"`) {
		t.Fatalf("GET justify action: %d %s", justifyAction.Code, justifyAction.Body.String())
	}
	if response := request(t, handler, http.MethodPost, pathActions, justifyAction.Body.String()); response.Code != http.StatusOK {
		t.Fatalf("apply justify action: %d %s", response.Code, response.Body.String())
	}
	justification := "Substituting x = 7 gives 7 plus 5 equals 12, so the solution is correct."
	if response := eventRequest(t, handler, "event-justify", "lesson-01-step-04", teaching.EventStudentResponse, justification); response.Code != http.StatusOK {
		t.Fatalf("submit justify response: %d %s", response.Code, response.Body.String())
	}
	completed := progressSnapshot(t, handler)
	if !completed.Completed {
		t.Fatalf("lesson not complete: %+v", completed)
	}
	if objectiveStatus(t, completed, progress.ObjectiveJustify) != progress.StatusDemonstrated {
		t.Fatalf("justify status after response = %s", objectiveStatus(t, completed, progress.ObjectiveJustify))
	}

	if response := request(t, handler, http.MethodPost, pathBoardReset, ""); response.Code != http.StatusOK {
		t.Fatalf("reset board: %d %s", response.Code, response.Body.String())
	}
	reset := progressSnapshot(t, handler)
	if reset.Completed || objectiveStatus(t, reset, progress.ObjectiveEquality) != progress.StatusNotStarted {
		t.Fatalf("reset did not clear progress: %+v", reset)
	}
}

func TestApplyActionRejectsUnexpectedAuthoredActions(t *testing.T) {
	handler := newTestServer(t).Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply step 1: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-expected-action", "lesson-01-step-01", teaching.EventStudentResponse, "Both sides have the same value, and subtracting 5 from both sides keeps them equal."); response.Code != http.StatusOK {
		t.Fatalf("complete step 1: %d %s", response.Code, response.Body.String())
	}

	unexpected := []struct {
		name    string
		fixture string
	}{
		{"unauthored sequence 2", "step-2.json"},
		{"later authored action", "solve-original.json"},
		{"adaptive action outside adaptive endpoint", "adaptive-proceed.json"},
	}
	for _, tc := range unexpected {
		t.Run(tc.name, func(t *testing.T) {
			response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, tc.fixture))
			if response.Code != http.StatusConflict {
				t.Fatalf("expected 409, got %d: %s", response.Code, response.Body.String())
			}
		})
	}

	adaptive := request(t, handler, http.MethodPost, adaptivePath("lesson-01-step-01"), "")
	if adaptive.Code != http.StatusOK {
		t.Fatalf("apply adaptive action: %d %s", adaptive.Code, adaptive.Body.String())
	}
	var adaptiveResult adaptiveResponse
	if err := json.Unmarshal(adaptive.Body.Bytes(), &adaptiveResult); err != nil {
		t.Fatalf("decode adaptive response: %v", err)
	}
	if response := eventRequest(t, handler, "event-after-adaptive", adaptiveResult.Action.ActionID, teaching.EventStudentResponse, "Both sides stay equal when we do the same thing."); response.Code != http.StatusOK {
		t.Fatalf("complete adaptive action: %d %s", response.Code, response.Body.String())
	}

	next := request(t, handler, http.MethodGet, pathNextAction, "")
	if next.Code != http.StatusOK || !strings.Contains(next.Body.String(), `"lesson-01-step-03"`) {
		t.Fatalf("GET next action: %d %s", next.Code, next.Body.String())
	}
	if response := request(t, handler, http.MethodPost, pathActions, next.Body.String()); response.Code != http.StatusOK {
		t.Fatalf("apply expected solve action: %d %s", response.Code, response.Body.String())
	}
}
