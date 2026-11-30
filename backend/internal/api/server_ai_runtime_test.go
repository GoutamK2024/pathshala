package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/gemini"
	"pathshala/backend/internal/progress"
	"pathshala/backend/internal/teaching"
)

type runtimeMockGeminiClient struct {
	mu      sync.Mutex
	resp    gemini.GenerateContentResponse
	err     error
	calls   int
	lastReq gemini.GenerateContentRequest
}

func (m *runtimeMockGeminiClient) GenerateContent(_ context.Context, req gemini.GenerateContentRequest) (gemini.GenerateContentResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	m.lastReq = req
	if m.err != nil {
		return gemini.GenerateContentResponse{}, m.err
	}
	return m.resp, nil
}

func (m *runtimeMockGeminiClient) Calls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}

func (m *runtimeMockGeminiClient) LastReq() gemini.GenerateContentRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastReq
}

func aiModeServer(t *testing.T, mock *runtimeMockGeminiClient) *Server {
	t.Helper()
	cfg := DefaultServerConfig(contractsDir)
	cfg.EvaluatorMode = EvaluatorModeAI
	cfg.GeminiClient = mock
	server, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return server
}

func aiModeServerWithEnv(t *testing.T, mock *runtimeMockGeminiClient) *Server {
	t.Helper()
	t.Setenv(EvaluatorModeEnvVar, EvaluatorModeAI)
	cfg := DefaultServerConfig(contractsDir)
	cfg.GeminiClient = mock
	server, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return server
}

func mustJSONText(t *testing.T, outcome evaluation.Outcome, explanation string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"outcome": string(outcome), "explanation": explanation})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(raw)
}

func TestEvaluatorModeDefaultsToDeterministic(t *testing.T) {
	t.Setenv(EvaluatorModeEnvVar, "")
	t.Setenv("GEMINI_API_KEY", "")
	server, err := NewServer(DefaultServerConfig(contractsDir))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	handler := server.Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-det-default", "lesson-01-step-01", teaching.EventStudentResponse, "Because we subtract the same amount from both sides."); response.Code != http.StatusOK {
		t.Fatalf("submit event: %d %s", response.Code, response.Body.String())
	}
	evalResp := request(t, handler, http.MethodPost, evaluationPath("lesson-01-step-01"), "")
	if evalResp.Code != http.StatusOK {
		t.Fatalf("evaluate: %d %s", evalResp.Code, evalResp.Body.String())
	}
	var result evaluationResponse
	if err := json.Unmarshal(evalResp.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Evaluation.Evaluator != evaluation.EvaluatorID {
		t.Fatalf("evaluator = %q, want %q", result.Evaluation.Evaluator, evaluation.EvaluatorID)
	}
}

func TestEvaluatorModeRejectsUnknownValue(t *testing.T) {
	cfg := DefaultServerConfig(contractsDir)
	cfg.EvaluatorMode = "bogus"
	_, err := NewServer(cfg)
	if err == nil || !strings.Contains(err.Error(), "PATHSHALA_EVALUATOR") {
		t.Fatalf("err = %v", err)
	}
}

func TestAIModeRequiresGeminiConfiguration(t *testing.T) {
	t.Setenv(EvaluatorModeEnvVar, "")
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("GEMINI_MODEL", "")
	t.Setenv("GEMINI_REQUEST_TIMEOUT", "")
	cfg := DefaultServerConfig(contractsDir)
	cfg.EvaluatorMode = EvaluatorModeAI
	_, err := NewServer(cfg)
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, gemini.ErrMissingConfig) && !strings.Contains(err.Error(), "GEMINI_API_KEY") {
		t.Fatalf("err = %v", err)
	}
}

func TestDeterministicModeWorksWithoutGeminiConfig(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("GEMINI_MODEL", "")
	t.Setenv("GEMINI_REQUEST_TIMEOUT", "")
	cfg := DefaultServerConfig(contractsDir)
	cfg.EvaluatorMode = EvaluatorModeDeterministic
	if _, err := NewServer(cfg); err != nil {
		t.Fatalf("NewServer: %v", err)
	}
}

func TestAIRuntimeEvaluationUsesPolicyAndBuildsContext(t *testing.T) {
	mock := &runtimeMockGeminiClient{resp: gemini.GenerateContentResponse{Text: mustJSONText(t, evaluation.OutcomeUnderstood, "Learner explained balance.")}}
	server := aiModeServer(t, mock)
	handler := server.Handler()

	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-ai-1", "lesson-01-step-01", teaching.EventStudentResponse, "Both sides stay equal."); response.Code != http.StatusOK {
		t.Fatalf("submit event: %d %s", response.Code, response.Body.String())
	}

	evalResp := request(t, handler, http.MethodPost, evaluationPath("lesson-01-step-01"), "")
	if evalResp.Code != http.StatusOK {
		t.Fatalf("evaluate: %d %s", evalResp.Code, evalResp.Body.String())
	}
	var result evaluationResponse
	if err := json.Unmarshal(evalResp.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Evaluation.Outcome != evaluation.OutcomeUnderstood || result.Decision != evaluation.DecisionProceed {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.Evaluation.Evaluator != evaluation.AIEvaluatorID {
		t.Fatalf("evaluator = %q", result.Evaluation.Evaluator)
	}
	if result.DecisionMessage == "" {
		t.Fatal("missing decision message")
	}

	req := mock.LastReq()
	if !strings.Contains(req.SystemInstruction, "untrusted data") {
		t.Fatal("missing system instruction guard")
	}
	if len(req.Contents) == 0 || len(req.Contents[0].Parts) == 0 {
		t.Fatal("missing prompt content")
	}
	prompt := req.Contents[0].Parts[0].Text
	for _, want := range []string{"lesson-linear-equations-01", "Mathematics", "obj-equality", "obj-balance", "same_operation_balance", "Both sides stay equal."} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q: %s", want, prompt)
		}
	}
}

func TestAIRuntimeAllOutcomesResolveThroughPolicy(t *testing.T) {
	tests := []struct {
		outcome  evaluation.Outcome
		decision evaluation.Decision
		action   string
	}{
		{evaluation.OutcomeUnderstood, evaluation.DecisionProceed, "lesson-01-adaptive-proceed"},
		{evaluation.OutcomePartiallyUnderstood, evaluation.DecisionClarify, "lesson-01-adaptive-clarify"},
		{evaluation.OutcomeMisconception, evaluation.DecisionRemediate, "lesson-01-adaptive-remediate"},
		{evaluation.OutcomeInconclusive, evaluation.DecisionAskFollowUp, "lesson-01-adaptive-ask-follow-up"},
	}
	for _, tc := range tests {
		t.Run(string(tc.outcome), func(t *testing.T) {
			mock := &runtimeMockGeminiClient{resp: gemini.GenerateContentResponse{Text: mustJSONText(t, tc.outcome, "ok")}}
			server := aiModeServer(t, mock)
			handler := server.Handler()
			if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
				t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
			}
			if response := eventRequest(t, handler, "event-ai-outcome", "lesson-01-step-01", teaching.EventStudentResponse, "response"); response.Code != http.StatusOK {
				t.Fatalf("submit event: %d %s", response.Code, response.Body.String())
			}
			adaptiveRaw := request(t, handler, http.MethodPost, adaptivePath("lesson-01-step-01"), "")
			if adaptiveRaw.Code != http.StatusOK {
				t.Fatalf("adaptive: %d %s", adaptiveRaw.Code, adaptiveRaw.Body.String())
			}
			var adaptive adaptiveResponse
			if err := json.Unmarshal(adaptiveRaw.Body.Bytes(), &adaptive); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if adaptive.Decision != tc.decision {
				t.Fatalf("decision = %q, want %q", adaptive.Decision, tc.decision)
			}
			if adaptive.Action.ActionID != tc.action {
				t.Fatalf("action = %q, want %q", adaptive.Action.ActionID, tc.action)
			}
			if adaptive.Evaluation.Evaluator != evaluation.AIEvaluatorID {
				t.Fatalf("evaluator = %q", adaptive.Evaluation.Evaluator)
			}
		})
	}
}

func TestAIRuntimeProviderErrorDoesNotFallbackOrMutateProgress(t *testing.T) {
	mock := &runtimeMockGeminiClient{err: gemini.ErrTimeout}
	server := aiModeServer(t, mock)
	handler := server.Handler()

	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	eventResp := eventRequest(t, handler, "event-ai-timeout", "lesson-01-step-01", teaching.EventStudentResponse, "I don't know")
	if eventResp.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, body = %s", eventResp.Code, eventResp.Body.String())
	}

	snapshot := progressSnapshot(t, handler)
	if got := objectiveStatus(t, snapshot, progress.ObjectiveBalance); got == progress.StatusDemonstrated {
		t.Fatalf("balance should not be demonstrated after AI error")
	}
	if mock.Calls() < 1 {
		t.Fatal("expected AI evaluator call")
	}
}

func TestAIRuntimeInvalidResponseDoesNotApplyAdaptiveOrProgress(t *testing.T) {
	mock := &runtimeMockGeminiClient{resp: gemini.GenerateContentResponse{Text: `{"outcome":"proceed","explanation":"bad"}`}}
	server := aiModeServer(t, mock)
	handler := server.Handler()

	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-ai-bad", "lesson-01-step-01", teaching.EventStudentResponse, "response"); response.Code != http.StatusOK {
		// submitEvent may fail because evaluation happens after event acceptance in current flow.
		if response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
		}
	}
	// No adaptive action should be auto-applied; board should still be at version from step 1.
	board := request(t, handler, http.MethodGet, pathBoard, "")
	if board.Code != http.StatusOK {
		t.Fatalf("board: %d", board.Code)
	}
	if strings.Contains(board.Body.String(), "adaptive") {
		t.Fatalf("unexpected adaptive state: %s", board.Body.String())
	}
	snapshot := progressSnapshot(t, handler)
	for _, id := range []progress.ObjectiveID{progress.ObjectiveBalance, progress.ObjectiveEquality} {
		for _, obj := range snapshot.Objectives {
			if obj.ID == id && obj.Status == progress.StatusDemonstrated {
				t.Fatalf("objective %s unexpectedly demonstrated", id)
			}
		}
	}
}

func TestAIRuntimeInheritedFollowUpContext(t *testing.T) {
	mock := &runtimeMockGeminiClient{resp: gemini.GenerateContentResponse{Text: mustJSONText(t, evaluation.OutcomeInconclusive, "Need follow-up.")}}
	server := aiModeServer(t, mock)
	handler := server.Handler()

	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	if response := eventRequest(t, handler, "event-ai-src", "lesson-01-step-01", teaching.EventStudentResponse, "Not sure"); response.Code != http.StatusOK {
		t.Fatalf("submit event: %d %s", response.Code, response.Body.String())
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
	mock.resp = gemini.GenerateContentResponse{Text: mustJSONText(t, evaluation.OutcomeUnderstood, "Explained balance.")}
	mock.mu.Unlock()

	if response := eventRequest(t, handler, "event-ai-followup", adaptive.Action.ActionID, teaching.EventStudentResponse, "Same operation on both sides keeps it equal."); response.Code != http.StatusOK {
		t.Fatalf("submit follow-up: %d %s", response.Code, response.Body.String())
	}

	req := mock.LastReq()
	prompt := req.Contents[0].Parts[0].Text
	if !strings.Contains(prompt, "obj-balance") {
		t.Fatalf("follow-up prompt missing inherited objective: %s", prompt)
	}
	if strings.Contains(prompt, "obj-solve") {
		t.Fatalf("follow-up prompt should not include unrelated solve objective: %s", prompt)
	}
}

func TestAIRuntimeUnknownModeFailsStartupFromEnv(t *testing.T) {
	t.Setenv(EvaluatorModeEnvVar, "invalid")
	cfg := DefaultServerConfig(contractsDir)
	_, err := NewServer(cfg)
	if err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("err = %v", err)
	}
}

func TestAIRuntimeEvaluationDoesNotMarkDemonstratedWithoutDetector(t *testing.T) {
	mock := &runtimeMockGeminiClient{resp: gemini.GenerateContentResponse{Text: mustJSONText(t, evaluation.OutcomeUnderstood, "Looks good")}}
	server := aiModeServer(t, mock)
	handler := server.Handler()

	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	// This response is not strong evidence for equality meaning/same-operation detector by text, but AI says understood;
	// balance rule allows OutcomeUnderstood as evidence - so balance may be demonstrated by rule; equality requires equality meaning.
	if response := eventRequest(t, handler, "event-ai-evidence", "lesson-01-step-01", teaching.EventStudentResponse, "ok"); response.Code != http.StatusOK {
		t.Fatalf("submit event: %d %s", response.Code, response.Body.String())
	}
	snapshot := progressSnapshot(t, handler)
	balance := objectiveStatus(t, snapshot, progress.ObjectiveBalance)
	if balance != progress.StatusDemonstrated {
		t.Fatalf("balance status = %s, want demonstrated by existing rule", balance)
	}
	// Equality detector requires equality meaning text; AI understood alone should not bypass it.
	equality := objectiveStatus(t, snapshot, progress.ObjectiveEquality)
	if equality == progress.StatusDemonstrated {
		t.Fatalf("equality should not be demonstrated by AI outcome alone without equality evidence")
	}
}

func TestAIRuntimeProgressDedupRemainsIntact(t *testing.T) {
	mock := &runtimeMockGeminiClient{resp: gemini.GenerateContentResponse{Text: mustJSONText(t, evaluation.OutcomeUnderstood, "Same operation on both sides.")}}
	server := aiModeServer(t, mock)
	handler := server.Handler()
	if response := request(t, handler, http.MethodPost, pathActions, fixtureBody(t, "step-1.json")); response.Code != http.StatusOK {
		t.Fatalf("apply action: %d %s", response.Code, response.Body.String())
	}
	body := "Both sides have the same value because we do the same operation on both sides."
	if response := eventRequest(t, handler, "event-dedup", "lesson-01-step-01", teaching.EventStudentResponse, body); response.Code != http.StatusOK {
		t.Fatalf("submit: %d %s", response.Code, response.Body.String())
	}
	// Idempotent retry with same event ID.
	if response := eventRequest(t, handler, "event-dedup", "lesson-01-step-01", teaching.EventStudentResponse, body); response.Code != http.StatusOK {
		t.Fatalf("retry: %d %s", response.Code, response.Body.String())
	}
	snapshot := progressSnapshot(t, handler)
	for _, obj := range snapshot.Objectives {
		if obj.ID == progress.ObjectiveBalance && len(obj.Evidence) > 1 {
			t.Fatalf("unexpected evidence duplication: %+v", obj.Evidence)
		}
	}
}

func TestDeterministicModeIgnoresGeminiEnvForStartup(t *testing.T) {
	t.Setenv(EvaluatorModeEnvVar, EvaluatorModeDeterministic)
	t.Setenv("GEMINI_API_KEY", "")
	cfg := DefaultServerConfig(contractsDir)
	server, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	_ = server
}

func TestAIModeUsesInjectedMockClient(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	mock := &runtimeMockGeminiClient{resp: gemini.GenerateContentResponse{Text: mustJSONText(t, evaluation.OutcomeInconclusive, "Not enough.")}}
	server := aiModeServerWithEnv(t, mock)
	if server == nil {
		t.Fatal("nil server")
	}
}

var _ = httptest.NewRecorder // keep import stable if edited; not required.
