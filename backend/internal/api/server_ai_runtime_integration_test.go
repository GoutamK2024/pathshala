package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/gemini"
	"pathshala/backend/internal/progress"
	"pathshala/backend/internal/teaching"
)

func TestAIRuntimeRejectsInvalidResponseBeforeProgressMutation(t *testing.T) {
	mock := &runtimeMockGeminiClient{resp: gemini.GenerateContentResponse{Text: `{"outcome":"understood","explanation":"ok","decision":"proceed"}`}}
	server := aiModeServer(t, mock)
	handler := server.Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}

	resp := eventRequest(t, handler, "event-invalid-ai", "lesson-01-step-01", teaching.EventStudentResponse, "Because both sides are equal.")
	if resp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", resp.Code, resp.Body.String())
	}

	snapshot := progressSnapshot(t, handler)
	for _, obj := range snapshot.Objectives {
		if obj.Status == progress.StatusDemonstrated {
			t.Fatalf("unexpected demonstrated objective %s", obj.ID)
		}
		if len(obj.Evidence) != 0 {
			t.Fatalf("unexpected evidence for %s: %+v", obj.ID, obj.Evidence)
		}
	}
}

func TestAIRuntimeUsesInheritedContextOnEvaluateEndpoint(t *testing.T) {
	mock := &runtimeMockGeminiClient{resp: gemini.GenerateContentResponse{Text: mustJSONText(t, evaluation.OutcomeInconclusive, "Need follow-up.")}}
	server := aiModeServer(t, mock)
	handler := server.Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-src-eval", "lesson-01-step-01", teaching.EventStudentResponse, "Not sure"); response.Code != http.StatusOK {
		t.Fatalf("submit: %d %s", response.Code, response.Body.String())
	}
	adaptiveRaw := request(t, handler, http.MethodPost, adaptivePath("lesson-01-step-01"), "")
	if adaptiveRaw.Code != http.StatusOK {
		t.Fatalf("adaptive: %d %s", adaptiveRaw.Code, adaptiveRaw.Body.String())
	}
	var adaptive adaptiveResponse
	if err := json.Unmarshal(adaptiveRaw.Body.Bytes(), &adaptive); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if adaptive.Action.ActionID != "lesson-01-adaptive-ask-follow-up" {
		t.Fatalf("action = %q", adaptive.Action.ActionID)
	}

	mock.mu.Lock()
	mock.resp = gemini.GenerateContentResponse{Text: mustJSONText(t, evaluation.OutcomeUnderstood, "Understood.")}
	mock.mu.Unlock()
	if response := eventRequest(t, handler, "event-followup-eval", adaptive.Action.ActionID, teaching.EventStudentResponse, "Same operation on both sides."); response.Code != http.StatusOK {
		t.Fatalf("submit follow-up: %d %s", response.Code, response.Body.String())
	}
	evalRaw := request(t, handler, http.MethodPost, evaluationPath(adaptive.Action.ActionID), "")
	if evalRaw.Code != http.StatusOK {
		t.Fatalf("evaluate: %d %s", evalRaw.Code, evalRaw.Body.String())
	}
	prompt := mock.LastReq().Contents[0].Parts[0].Text
	if !strings.Contains(prompt, "obj-balance") {
		t.Fatalf("missing inherited objective in prompt: %s", prompt)
	}
	if strings.Contains(prompt, "obj-solve") {
		t.Fatalf("unrelated objective leaked: %s", prompt)
	}
}

func TestAIRuntimeExplicitlyNeutralWhenNoObjectives(t *testing.T) {
	mock := &runtimeMockGeminiClient{resp: gemini.GenerateContentResponse{Text: mustJSONText(t, evaluation.OutcomeInconclusive, "No objective context.")}}
	cfg := DefaultServerConfig(contractsDir)
	cfg.EvaluatorMode = EvaluatorModeAI
	cfg.GeminiClient = mock
	server, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	_, err = server.runtimeEvaluator.Evaluate(t.Context(), EvaluationRequest{
		ActionID:           "neutral",
		Question:           "What do you think?",
		LearnerResponse:    "Hmm",
		ObjectiveIDs:       nil,
		ObjectivesOptional: true,
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	prompt := mock.LastReq().Contents[0].Parts[0].Text
	if !strings.Contains(prompt, "objective_neutral_intentional") {
		t.Fatalf("missing neutral mode: %s", prompt)
	}
}
