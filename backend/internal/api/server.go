package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"pathshala/backend/internal/adaptation"
	"pathshala/backend/internal/equation"
	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/gemini"
	"pathshala/backend/internal/lessonv2"
	"pathshala/backend/internal/progress"
	"pathshala/backend/internal/resolution"
	"pathshala/backend/internal/teaching"
	"pathshala/backend/internal/whiteboard"
)

const (
	boardID = "board-lesson-01"

	pathHealth        = "/api/health"
	pathRuntime       = "/api/runtime"
	pathLesson        = "/api/lesson"
	pathBoard         = "/api/board"
	pathBoardReset    = "/api/board/reset"
	pathDemoAction    = "/api/actions/demo"
	pathNextAction    = "/api/actions/next"
	pathActions       = "/api/actions"
	pathEvents        = "/api/events"
	pathProgress      = "/api/progress"
	pathSolutionCheck = "/api/solutions/check"

	evaluationSuffix = "/evaluate"
	adaptiveSuffix   = "/adaptive"
)

var (
	errAdaptiveActionRequired = errors.New("adaptive action is required")
	errUnexpectedAction       = errors.New("expected authored action")
)

type ServerConfig struct {
	ContractsDir       string
	LessonV2Fixture    string
	ActionSetV2Fixture string
	EvaluatorMode      string
	GeminiClient       gemini.Client
}

type evaluationContext struct {
	SourceActionID   string
	SourceEventID    string
	SelectedActionID string
	ObjectiveIDs     []progress.ObjectiveID
}

type evaluationResponseKey struct {
	actionID string
	eventID  string
}

type Server struct {
	cfg                     ServerConfig
	schemas                 *SchemaValidator
	processor               *teaching.Processor
	engine                  *whiteboard.Engine
	runtimeEvaluator        RuntimeEvaluator
	policy                  evaluation.DecisionPolicy
	selector                *adaptation.Selector
	progress                *progress.Tracker
	lesson                  teaching.LessonSpec
	lessonV2                *lessonv2.LoadedLesson
	normalActions           *resolution.NormalResolver
	initialState            whiteboard.State
	demoAction              json.RawMessage
	lifecycleMu             sync.RWMutex
	pendingContextsByAction map[string]string
	evaluationContexts      map[string]evaluationContext
	contextByResponse       map[evaluationResponseKey]string
	nextContextID           uint64
	// checkpoint is unexported and nil in production; it exists only for deterministic tests.
	// Hooks may run while lifecycleMu is held, so they must not re-enter lifecycle-locked
	// server methods or mutate production state.
	checkpoint func(string)
}

func DefaultServerConfig(contractsDir string) ServerConfig {
	return ServerConfig{
		ContractsDir:       contractsDir,
		LessonV2Fixture:    lessonv2.LessonFixture,
		ActionSetV2Fixture: lessonv2.ActionSetFixture,
	}
}

type actionResponse struct {
	Execution teaching.ExecutionResult `json:"execution"`
	State     whiteboard.State         `json:"state"`
}

type eventResponse struct {
	EventID         string `json:"event_id"`
	ActionID        string `json:"action_id"`
	Applied         bool   `json:"applied"`
	Idempotent      bool   `json:"idempotent"`
	ActionCompleted bool   `json:"action_completed"`
}

type evaluationResponse struct {
	Evaluation      evaluation.Result   `json:"evaluation"`
	Decision        evaluation.Decision `json:"decision"`
	DecisionMessage string              `json:"decision_message"`
}

type adaptiveResponse struct {
	Evaluation      evaluation.Result        `json:"evaluation"`
	Decision        evaluation.Decision      `json:"decision"`
	DecisionMessage string                   `json:"decision_message"`
	Action          teaching.TeachingAction  `json:"action"`
	Execution       teaching.ExecutionResult `json:"execution"`
	State           whiteboard.State         `json:"state"`
}

type evaluatedDecision struct {
	Result   evaluation.Result
	Decision evaluation.Decision
}

type solutionRequest struct {
	ObjectID string `json:"object_id"`
	Value    int    `json:"value"`
}

type solutionResponse struct {
	Valid    bool   `json:"valid"`
	Solution *int   `json:"solution,omitempty"`
	Message  string `json:"message"`
}

func NewServer(cfg ServerConfig) (*Server, error) {
	lessonFixture := cfg.LessonV2Fixture
	if lessonFixture == "" {
		lessonFixture = lessonv2.LessonFixture
	}
	actionSetFixture := cfg.ActionSetV2Fixture
	if actionSetFixture == "" {
		actionSetFixture = lessonv2.ActionSetFixture
	}

	schemas, err := LoadSchemas(cfg.ContractsDir)
	if err != nil {
		return nil, err
	}

	lesson, err := teaching.LoadLesson(cfg.ContractsDir)
	if err != nil {
		return nil, err
	}
	lessonRaw, err := os.ReadFile(filepath.Join(cfg.ContractsDir, "examples", teaching.LessonFixture))
	if err != nil {
		return nil, fmt.Errorf("read lesson fixture: %w", err)
	}
	if err := schemas.ValidateLessonSpec(lessonRaw); err != nil {
		return nil, err
	}
	initialState, err := whiteboard.NewState(boardID, lesson.LessonID, lesson.InitialEquation)
	if err != nil {
		return nil, err
	}
	engine, err := whiteboard.NewEngine(initialState, equation.Transformer{})
	if err != nil {
		return nil, err
	}
	processor, err := teaching.NewProcessor(engine)
	if err != nil {
		return nil, err
	}

	lessonV2, err := LoadLessonV2(lessonv2.Config{
		ContractsDir:     cfg.ContractsDir,
		LessonFixture:    lessonFixture,
		ActionSetFixture: actionSetFixture,
	}, schemas)
	if err != nil {
		return nil, err
	}
	normalActions, err := resolution.NewNormalResolver(lessonV2.NormalActions)
	if err != nil {
		return nil, err
	}
	selector, err := adaptation.NewSelector(lessonV2.AdaptiveActions)
	if err != nil {
		return nil, err
	}
	if lessonV2.EvaluationPolicy == nil {
		return nil, fmt.Errorf("%w: evaluation policy is required", ErrInvalidLessonV2)
	}
	evaluatorMode, err := resolveEvaluatorMode(cfg.EvaluatorMode)
	if err != nil {
		return nil, err
	}
	policy, err := evaluationPolicyForMode(lessonV2.EvaluationPolicyContract, evaluatorMode)
	if err != nil {
		return nil, err
	}
	lessonV2.EvaluationPolicy = policy
	runtimeEvaluator, err := newRuntimeEvaluator(cfg, lessonV2, evaluatorMode)
	if err != nil {
		return nil, err
	}
	trackerConfig, err := newProgressConfig(lessonV2)
	if err != nil {
		return nil, err
	}
	tracker, err := progress.NewTracker(trackerConfig)
	if err != nil {
		return nil, err
	}
	firstNormalAction, err := normalActions.First()
	if err != nil {
		return nil, err
	}
	demoAction, err := json.Marshal(firstNormalAction)
	if err != nil {
		return nil, fmt.Errorf("marshal demo action: %w", err)
	}

	cfg.EvaluatorMode = evaluatorMode
	return &Server{
		cfg:                     cfg,
		schemas:                 schemas,
		processor:               processor,
		engine:                  engine,
		runtimeEvaluator:        runtimeEvaluator,
		policy:                  policy,
		selector:                selector,
		progress:                tracker,
		lesson:                  lesson,
		lessonV2:                lessonV2,
		normalActions:           normalActions,
		initialState:            initialState,
		demoAction:              demoAction,
		pendingContextsByAction: make(map[string]string),
		evaluationContexts:      make(map[string]evaluationContext),
		contextByResponse:       make(map[evaluationResponseKey]string),
	}, nil
}

func (s *Server) checkpointNow(phase string) {
	if s.checkpoint != nil {
		s.checkpoint(phase)
	}
}

func (s *Server) Handler() http.Handler {
	return withCORS(http.HandlerFunc(s.serveHTTP))
}

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	evaluationActionID, isEvaluationPath := parseEvaluationPath(r.URL.Path)
	adaptiveActionID, isAdaptivePath := parseAdaptivePath(r.URL.Path)
	switch {
	case r.Method == http.MethodGet && r.URL.Path == pathHealth:
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	case r.Method == http.MethodGet && r.URL.Path == pathRuntime:
		s.lifecycleMu.RLock()
		mode := s.cfg.EvaluatorMode
		evaluatorID := ""
		if s.lessonV2 != nil && s.lessonV2.EvaluationPolicy != nil {
			evaluatorID = s.lessonV2.EvaluationPolicy.EvaluatorID()
		}
		s.lifecycleMu.RUnlock()
		writeJSON(w, http.StatusOK, map[string]string{"evaluator_mode": mode, "evaluator_id": evaluatorID})
	case r.Method == http.MethodGet && r.URL.Path == pathLesson:
		writeJSON(w, http.StatusOK, s.lesson)
	case r.Method == http.MethodGet && r.URL.Path == pathBoard:
		s.lifecycleMu.RLock()
		state := s.engine.Snapshot()
		s.lifecycleMu.RUnlock()
		writeJSON(w, http.StatusOK, state)
	case r.Method == http.MethodPost && r.URL.Path == pathBoardReset:
		s.resetBoard(w)
	case r.Method == http.MethodGet && r.URL.Path == pathDemoAction:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(s.demoAction)
	case r.Method == http.MethodGet && r.URL.Path == pathNextAction:
		s.nextAction(w)
	case r.Method == http.MethodGet && r.URL.Path == pathProgress:
		s.lifecycleMu.RLock()
		snapshot := s.progress.Snapshot()
		s.lifecycleMu.RUnlock()
		writeJSON(w, http.StatusOK, snapshot)
	case r.Method == http.MethodPost && r.URL.Path == pathActions:
		s.applyAction(w, r)
	case r.Method == http.MethodPost && r.URL.Path == pathEvents:
		s.submitEvent(w, r)
	case r.Method == http.MethodPost && isEvaluationPath:
		s.evaluateAction(w, r, evaluationActionID)
	case r.Method == http.MethodPost && isAdaptivePath:
		s.adaptiveAction(w, r, adaptiveActionID)
	case r.Method == http.MethodPost && r.URL.Path == pathSolutionCheck:
		s.checkSolution(w, r)
	default:
		writeError(w, http.StatusNotFound, fmt.Errorf("unknown endpoint %s %s", r.Method, r.URL.Path))
	}
}

func (s *Server) resetBoard(w http.ResponseWriter) {
	s.checkpointNow("reset-before-lock")
	s.lifecycleMu.Lock()
	state, err := s.resetBoardLocked()
	s.lifecycleMu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) resetBoardLocked() (whiteboard.State, error) {
	s.checkpointNow("reset-start")
	if err := s.engine.Reset(s.initialState); err != nil {
		return whiteboard.State{}, err
	}
	s.processor.Reset()
	s.progress.Reset()
	s.resetEvaluationContexts()
	return s.engine.Snapshot(), nil
}

func sameTeachingAction(left, right teaching.TeachingAction) bool {
	leftRaw, err := json.Marshal(left)
	if err != nil {
		return false
	}
	rightRaw, err := json.Marshal(right)
	if err != nil {
		return false
	}
	return string(leftRaw) == string(rightRaw)
}

func (s *Server) applyAction(w http.ResponseWriter, r *http.Request) {
	raw, err := readBody(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.schemas.ValidateTeachingAction(raw); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	action, err := teaching.ParseAction(raw)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}

	s.lifecycleMu.Lock()
	execution, state, err := s.applyActionLocked(action)
	s.lifecycleMu.Unlock()
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, actionResponse{Execution: execution, State: state})
}

func (s *Server) applyActionLocked(action teaching.TeachingAction) (teaching.ExecutionResult, whiteboard.State, error) {
	if !s.processor.HasAppliedAction(action.ActionID) {
		sequence := s.processor.Sequence() + 1
		expected, ok, err := s.normalActions.Next(sequence)
		if err != nil {
			if errors.Is(err, resolution.ErrActionNotFound) {
				return teaching.ExecutionResult{}, whiteboard.State{}, fmt.Errorf("%w at sequence %d", errAdaptiveActionRequired, sequence)
			}
			return teaching.ExecutionResult{}, whiteboard.State{}, err
		}
		if !ok {
			return teaching.ExecutionResult{}, whiteboard.State{}, fmt.Errorf("%w at sequence %d", errAdaptiveActionRequired, sequence)
		}
		if !sameTeachingAction(action, expected) {
			return teaching.ExecutionResult{}, whiteboard.State{}, fmt.Errorf("%w %q for sequence %d", errUnexpectedAction, expected.ActionID, sequence)
		}
	}

	execution, state, err := s.processor.Process(action)
	if err != nil {
		return teaching.ExecutionResult{}, whiteboard.State{}, err
	}
	s.progress.MarkActionApplied(action.ActionID)
	return execution, state, nil
}

func (s *Server) nextAction(w http.ResponseWriter) {
	s.lifecycleMu.RLock()
	if s.processor.HasPending() {
		s.lifecycleMu.RUnlock()
		writeError(w, http.StatusConflict, errors.New("current action is awaiting completion"))
		return
	}
	sequence := s.processor.Sequence() + 1
	action, ok, err := s.normalActions.Next(sequence)
	s.lifecycleMu.RUnlock()
	if err != nil {
		if errors.Is(err, resolution.ErrActionNotFound) {
			writeError(w, http.StatusNotFound, fmt.Errorf("no authored action for sequence %d", sequence))
			return
		}
		writeError(w, statusForError(err), err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("no authored action for sequence %d", sequence))
		return
	}
	writeJSON(w, http.StatusOK, action)
}

func (s *Server) submitEvent(w http.ResponseWriter, r *http.Request) {
	raw, err := readBody(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.schemas.ValidateRuntimeEvent(raw); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	event, err := teaching.ParseEvent(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	s.checkpointNow("event-before-lock")
	s.lifecycleMu.Lock()
	result, err := s.submitEventLocked(event)
	s.lifecycleMu.Unlock()
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, eventResponse{
		EventID:         result.EventID,
		ActionID:        result.ActionID,
		Applied:         result.Applied,
		Idempotent:      result.Idempotent,
		ActionCompleted: result.ActionCompleted,
	})
}

func (s *Server) submitEventLocked(event teaching.RuntimeEvent) (teaching.EventResult, error) {
	var (
		preEvaluated    evaluation.Result
		preObjectiveIDs []progress.ObjectiveID
		hasPreEval      bool
	)
	if event.Type == teaching.EventStudentResponse {
		question, ok := s.processor.InteractionPrompt(event.ActionID)
		if !ok {
			// Let processor return the canonical error.
		} else if s.processor.HasPendingAction(event.ActionID) && !s.processor.HasCompletedAction(event.ActionID) {
			if _, seen := s.processor.EventResult(event.EventID); !seen {
				preObjectiveIDs = mergeObjectiveIDs(s.progress.ObjectivesForAction(event.ActionID), s.peekEvaluationContext(event.ActionID, event.EventID))
				evaluated, err := s.runtimeEvaluator.Evaluate(context.Background(), EvaluationRequest{
					ActionID:           event.ActionID,
					Question:           question,
					LearnerResponse:    event.Response,
					ObjectiveIDs:       preObjectiveIDs,
					ObjectivesOptional: len(preObjectiveIDs) == 0,
				})
				if err != nil {
					return teaching.EventResult{}, err
				}
				preEvaluated = evaluated
				hasPreEval = true
			}
		}
	}

	result, err := s.processor.SubmitEvent(event)
	if err != nil {
		return teaching.EventResult{}, err
	}
	s.checkpointNow("event-accepted")
	if event.Type == teaching.EventStudentResponse {
		objectiveIDs := preObjectiveIDs
		evaluated := preEvaluated
		if !hasPreEval {
			question, _ := s.processor.InteractionPrompt(event.ActionID)
			objectiveIDs = mergeObjectiveIDs(s.progress.ObjectivesForAction(event.ActionID), s.bindEvaluationContext(event.ActionID, event.EventID))
			evaluated, err = s.runtimeEvaluator.Evaluate(context.Background(), EvaluationRequest{
				ActionID:           event.ActionID,
				Question:           question,
				LearnerResponse:    event.Response,
				ObjectiveIDs:       objectiveIDs,
				ObjectivesOptional: len(objectiveIDs) == 0,
			})
			if err != nil {
				return teaching.EventResult{}, err
			}
		} else {
			// Bind context now that event is accepted; keep objective IDs used for evaluation.
			bound := s.bindEvaluationContext(event.ActionID, event.EventID)
			objectiveIDs = mergeObjectiveIDs(objectiveIDs, bound)
		}
		s.progress.RecordResponseForObjectives(event.ActionID, event.EventID, event.Response, evaluated, objectiveIDs)
	}
	return result, nil
}

func (s *Server) evaluateStoredResponse(ctx context.Context, actionID string) (evaluatedDecision, error) {
	if !s.processor.HasAction(actionID) {
		return evaluatedDecision{}, fmt.Errorf("%w: %q", teaching.ErrUnknownAction, actionID)
	}
	event, ok := s.processor.AcceptedResponse(actionID)
	if !ok {
		return evaluatedDecision{}, fmt.Errorf("%w: %q", teaching.ErrResponseNotAvailable, actionID)
	}
	question, ok := s.processor.InteractionPrompt(actionID)
	if !ok {
		return evaluatedDecision{}, fmt.Errorf("%w: %q", teaching.ErrNoInteractionPrompt, actionID)
	}

	objectiveIDs := s.objectiveIDsForStoredResponse(actionID, event.EventID)
	result, err := s.runtimeEvaluator.Evaluate(ctx, EvaluationRequest{
		ActionID:           actionID,
		Question:           question,
		LearnerResponse:    event.Response,
		ObjectiveIDs:       objectiveIDs,
		ObjectivesOptional: len(objectiveIDs) == 0,
	})
	if err != nil {
		return evaluatedDecision{}, err
	}
	decision, _, err := evaluation.ResolvePolicyResult(s.policy, result)
	if err != nil {
		return evaluatedDecision{}, err
	}
	return evaluatedDecision{
		Result:   result,
		Decision: decision,
	}, nil
}

func (s *Server) objectiveIDsForStoredResponse(actionID, eventID string) []progress.ObjectiveID {
	objectiveIDs := s.progress.ObjectivesForAction(actionID)
	responseKey := evaluationResponseKey{actionID: actionID, eventID: eventID}
	if contextID, ok := s.contextByResponse[responseKey]; ok {
		if context, ok := s.evaluationContexts[contextID]; ok && context.SelectedActionID == actionID {
			objectiveIDs = mergeObjectiveIDs(objectiveIDs, context.ObjectiveIDs)
		}
	}
	if pendingContextID, ok := s.pendingContextsByAction[actionID]; ok {
		if context, ok := s.evaluationContexts[pendingContextID]; ok && context.SelectedActionID == actionID {
			objectiveIDs = mergeObjectiveIDs(objectiveIDs, context.ObjectiveIDs)
		}
	}
	return uniqueObjectiveIDs(objectiveIDs)
}

func (s *Server) evaluateAction(w http.ResponseWriter, r *http.Request, actionID string) {
	s.lifecycleMu.RLock()
	evaluated, err := s.evaluateStoredResponse(r.Context(), actionID)
	s.lifecycleMu.RUnlock()
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	message, err := s.policy.Message(evaluated.Decision)
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, evaluationResponse{
		Evaluation:      evaluated.Result,
		Decision:        evaluated.Decision,
		DecisionMessage: message,
	})
}

func (s *Server) adaptiveAction(w http.ResponseWriter, r *http.Request, actionID string) {
	s.lifecycleMu.Lock()
	response, err := s.adaptiveActionLocked(r.Context(), actionID)
	s.lifecycleMu.Unlock()
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) adaptiveActionLocked(ctx context.Context, actionID string) (adaptiveResponse, error) {
	evaluated, err := s.evaluateStoredResponse(ctx, actionID)
	if err != nil {
		return adaptiveResponse{}, err
	}
	message, err := s.policy.Message(evaluated.Decision)
	if err != nil {
		return adaptiveResponse{}, err
	}
	sourceEvent, ok := s.processor.AcceptedResponse(actionID)
	if !ok {
		return adaptiveResponse{}, fmt.Errorf("%w: %q", teaching.ErrResponseNotAvailable, actionID)
	}
	action, err := s.selector.Select(evaluated.Decision)
	if err != nil {
		return adaptiveResponse{}, err
	}
	execution, state, err := s.processor.Process(action)
	if err != nil {
		return adaptiveResponse{}, err
	}
	s.checkpointNow("adaptive-applied")
	if execution.Applied {
		s.setPendingEvaluationContext(actionID, sourceEvent.EventID, action.ActionID, s.progress.ObjectivesForAction(actionID))
		s.progress.MarkActionApplied(action.ActionID)
	}
	return adaptiveResponse{
		Evaluation:      evaluated.Result,
		Decision:        evaluated.Decision,
		DecisionMessage: message,
		Action:          action,
		Execution:       execution,
		State:           state,
	}, nil
}

func mergeObjectiveIDs(groups ...[]progress.ObjectiveID) []progress.ObjectiveID {
	merged := make([]progress.ObjectiveID, 0)
	for _, group := range groups {
		merged = append(merged, group...)
	}
	return uniqueObjectiveIDs(merged)
}

func uniqueObjectiveIDs(objectiveIDs []progress.ObjectiveID) []progress.ObjectiveID {
	seen := make(map[progress.ObjectiveID]struct{}, len(objectiveIDs))
	unique := make([]progress.ObjectiveID, 0, len(objectiveIDs))
	for _, objectiveID := range objectiveIDs {
		if _, ok := seen[objectiveID]; ok {
			continue
		}
		seen[objectiveID] = struct{}{}
		unique = append(unique, objectiveID)
	}
	return unique
}

func (s *Server) setPendingEvaluationContext(sourceActionID, sourceEventID, selectedActionID string, objectiveIDs []progress.ObjectiveID) {
	for _, contextID := range s.pendingContextsByAction {
		delete(s.evaluationContexts, contextID)
	}
	s.pendingContextsByAction = make(map[string]string)

	s.nextContextID++
	contextID := fmt.Sprintf("evaluation-context-%d", s.nextContextID)
	s.evaluationContexts[contextID] = evaluationContext{
		SourceActionID:   sourceActionID,
		SourceEventID:    sourceEventID,
		SelectedActionID: selectedActionID,
		ObjectiveIDs:     append([]progress.ObjectiveID{}, objectiveIDs...),
	}
	s.pendingContextsByAction[selectedActionID] = contextID
}

func (s *Server) peekEvaluationContext(actionID, eventID string) []progress.ObjectiveID {
	responseKey := evaluationResponseKey{actionID: actionID, eventID: eventID}
	if contextID, ok := s.contextByResponse[responseKey]; ok {
		context, ok := s.evaluationContexts[contextID]
		if !ok || context.SelectedActionID != actionID {
			return nil
		}
		return append([]progress.ObjectiveID{}, context.ObjectiveIDs...)
	}
	contextID, ok := s.pendingContextsByAction[actionID]
	if !ok {
		return nil
	}
	context, ok := s.evaluationContexts[contextID]
	if !ok || context.SelectedActionID != actionID {
		return nil
	}
	return append([]progress.ObjectiveID{}, context.ObjectiveIDs...)
}

func (s *Server) bindEvaluationContext(actionID, eventID string) []progress.ObjectiveID {
	responseKey := evaluationResponseKey{actionID: actionID, eventID: eventID}

	if contextID, ok := s.contextByResponse[responseKey]; ok {
		context, ok := s.evaluationContexts[contextID]
		if !ok || context.SelectedActionID != actionID {
			return nil
		}
		return append([]progress.ObjectiveID{}, context.ObjectiveIDs...)
	}

	contextID, ok := s.pendingContextsByAction[actionID]
	if !ok {
		return nil
	}
	context, ok := s.evaluationContexts[contextID]
	if !ok || context.SelectedActionID != actionID {
		delete(s.pendingContextsByAction, actionID)
		return nil
	}
	s.contextByResponse[responseKey] = contextID
	delete(s.pendingContextsByAction, actionID)
	return append([]progress.ObjectiveID{}, context.ObjectiveIDs...)
}

func (s *Server) resetEvaluationContexts() {
	s.pendingContextsByAction = make(map[string]string)
	s.evaluationContexts = make(map[string]evaluationContext)
	s.contextByResponse = make(map[evaluationResponseKey]string)
	s.nextContextID = 0
}

func (s *Server) checkSolution(w http.ResponseWriter, r *http.Request) {
	raw, err := readBody(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var request solutionRequest
	if err := json.Unmarshal(raw, &request); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid solution request: %v", err))
		return
	}
	if request.ObjectID == "" {
		writeError(w, http.StatusUnprocessableEntity, errors.New("object_id is required"))
		return
	}

	s.lifecycleMu.RLock()
	state := s.engine.Snapshot()
	s.lifecycleMu.RUnlock()
	content, ok := equationContent(state, request.ObjectID)
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, fmt.Errorf("object %q is not a visible equation", request.ObjectID))
		return
	}

	solution, err := content.Equation.Solution()
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	valid, err := content.Equation.CheckSolution(request.Value)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}

	message := fmt.Sprintf("x = %d is not correct.", request.Value)
	if valid {
		message = fmt.Sprintf("x = %d is correct.", request.Value)
	}
	writeJSON(w, http.StatusOK, solutionResponse{Valid: valid, Solution: &solution, Message: message})
}

func parseEvaluationPath(path string) (string, bool) {
	return parseActionSubpath(path, evaluationSuffix)
}

func parseAdaptivePath(path string) (string, bool) {
	return parseActionSubpath(path, adaptiveSuffix)
}

func parseActionSubpath(path, suffix string) (string, bool) {
	if !strings.HasPrefix(path, pathActions+"/") || !strings.HasSuffix(path, suffix) {
		return "", false
	}
	actionID := strings.TrimSuffix(strings.TrimPrefix(path, pathActions+"/"), suffix)
	if actionID == "" || strings.Contains(actionID, "/") {
		return "", false
	}
	return actionID, true
}

func equationContent(state whiteboard.State, objectID string) (whiteboard.EquationContent, bool) {
	for _, object := range state.Objects {
		if object.ObjectID != objectID || !object.Visible {
			continue
		}
		content, ok := object.Content.(whiteboard.EquationContent)
		if ok {
			return content, true
		}
		return whiteboard.EquationContent{}, false
	}
	return whiteboard.EquationContent{}, false
}

func statusForError(err error) int {
	switch {
	case errors.Is(err, teaching.ErrUnknownAction):
		return http.StatusNotFound
	case errors.Is(err, teaching.ErrInvalidEvent):
		return http.StatusBadRequest
	case errors.Is(err, errAdaptiveActionRequired),
		errors.Is(err, errUnexpectedAction),
		errors.Is(err, teaching.ErrActionConflict),
		errors.Is(err, teaching.ErrSequenceMismatch),
		errors.Is(err, teaching.ErrVersionConflict),
		errors.Is(err, teaching.ErrActionCompleted),
		errors.Is(err, teaching.ErrActionNotPending),
		errors.Is(err, teaching.ErrEventTypeMismatch),
		errors.Is(err, teaching.ErrEventConflict),
		errors.Is(err, teaching.ErrCompletionRequired),
		errors.Is(err, teaching.ErrResponseNotAvailable),
		errors.Is(err, teaching.ErrNoInteractionPrompt),
		errors.Is(err, whiteboard.ErrVersionConflict):
		return http.StatusConflict
	case errors.Is(err, teaching.ErrInvalidAction),
		errors.Is(err, whiteboard.ErrInvalidState),
		errors.Is(err, whiteboard.ErrObjectNotFound),
		errors.Is(err, whiteboard.ErrObjectExists),
		errors.Is(err, whiteboard.ErrInvalidCommand),
		errors.Is(err, equation.ErrInvalidEquation),
		errors.Is(err, equation.ErrInvalidOperation),
		errors.Is(err, equation.ErrNoUniqueSolution),
		errors.Is(err, evaluation.ErrInvalidAIInput),
		errors.Is(err, evaluation.ErrInvalidAIResponse),
		errors.Is(err, evaluation.ErrUnsupportedOutcome),
		errors.Is(err, evaluation.ErrUnsupportedDecision),
		errors.Is(err, evaluation.ErrMissingPolicyMapping),
		errors.Is(err, evaluation.ErrDuplicatePolicyMapping),
		errors.Is(err, gemini.ErrInvalidResponse),
		errors.Is(err, gemini.ErrMissingConfig),
		errors.Is(err, gemini.ErrInvalidConfig):
		return http.StatusUnprocessableEntity
	case errors.Is(err, gemini.ErrUnauthorized),
		errors.Is(err, gemini.ErrRateLimited),
		errors.Is(err, gemini.ErrTimeout),
		errors.Is(err, gemini.ErrProvider):
		return http.StatusInternalServerError
	case errors.Is(err, adaptation.ErrUnknownDecision),
		errors.Is(err, adaptation.ErrInvalidSelector),
		errors.Is(err, resolution.ErrInvalidResolver):
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

func readBody(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("read request body: %w", err)
	}
	return raw, nil
}

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		next.ServeHTTP(w, r)
	})
}
