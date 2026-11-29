package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"pathshala/backend/internal/adaptation"
	"pathshala/backend/internal/equation"
	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/lessonv2"
	"pathshala/backend/internal/progress"
	"pathshala/backend/internal/resolution"
	"pathshala/backend/internal/teaching"
	"pathshala/backend/internal/whiteboard"
)

const (
	boardID = "board-lesson-01"

	pathHealth        = "/api/health"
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

type ServerConfig struct {
	ContractsDir       string
	LessonV2Fixture    string
	ActionSetV2Fixture string
}

type Server struct {
	schemas       *SchemaValidator
	processor     *teaching.Processor
	engine        *whiteboard.Engine
	evaluator     evaluation.Evaluator
	selector      *adaptation.Selector
	progress      *progress.Tracker
	lesson        teaching.LessonSpec
	lessonV2      *lessonv2.LoadedLesson
	normalActions *resolution.NormalResolver
	initialState  whiteboard.State
	demoAction    json.RawMessage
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
	actionIDs := append(normalActions.ActionIDs(), selector.ActionIDs()...)
	if err := progress.ValidateMappings(lesson, actionIDs); err != nil {
		return nil, err
	}
	tracker, err := progress.NewTracker(lesson)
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

	return &Server{
		schemas:       schemas,
		processor:     processor,
		engine:        engine,
		evaluator:     evaluation.DeterministicBalanceEvaluator{},
		selector:      selector,
		progress:      tracker,
		lesson:        lesson,
		lessonV2:      lessonV2,
		normalActions: normalActions,
		initialState:  initialState,
		demoAction:    demoAction,
	}, nil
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
	case r.Method == http.MethodGet && r.URL.Path == pathLesson:
		writeJSON(w, http.StatusOK, s.lesson)
	case r.Method == http.MethodGet && r.URL.Path == pathBoard:
		writeJSON(w, http.StatusOK, s.engine.Snapshot())
	case r.Method == http.MethodPost && r.URL.Path == pathBoardReset:
		s.resetBoard(w)
	case r.Method == http.MethodGet && r.URL.Path == pathDemoAction:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(s.demoAction)
	case r.Method == http.MethodGet && r.URL.Path == pathNextAction:
		s.nextAction(w)
	case r.Method == http.MethodGet && r.URL.Path == pathProgress:
		writeJSON(w, http.StatusOK, s.progress.Snapshot())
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
	if err := s.engine.Reset(s.initialState); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.processor.Reset()
	s.progress.Reset()
	writeJSON(w, http.StatusOK, s.engine.Snapshot())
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
	if !s.processor.HasAppliedAction(action.ActionID) {
		sequence := s.processor.Sequence() + 1
		expected, ok, err := s.normalActions.Next(sequence)
		if err != nil {
			if errors.Is(err, resolution.ErrActionNotFound) {
				writeError(w, http.StatusConflict, fmt.Errorf("adaptive action is required at sequence %d", sequence))
				return
			}
			writeError(w, statusForError(err), err)
			return
		}
		if !ok {
			writeError(w, http.StatusConflict, fmt.Errorf("adaptive action is required at sequence %d", sequence))
			return
		}
		if !sameTeachingAction(action, expected) {
			writeError(w, http.StatusConflict, fmt.Errorf("expected authored action %q for sequence %d", expected.ActionID, sequence))
			return
		}
	}

	execution, state, err := s.processor.Process(action)
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	s.progress.MarkActionApplied(action.ActionID)
	writeJSON(w, http.StatusOK, actionResponse{Execution: execution, State: state})
}

func (s *Server) nextAction(w http.ResponseWriter) {
	if s.processor.HasPending() {
		writeError(w, http.StatusConflict, errors.New("current action is awaiting completion"))
		return
	}
	sequence := s.processor.Sequence() + 1
	action, ok, err := s.normalActions.Next(sequence)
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

	result, err := s.processor.SubmitEvent(event)
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	if event.Type == teaching.EventStudentResponse {
		question, _ := s.processor.InteractionPrompt(event.ActionID)
		evaluated := s.evaluator.Evaluate(event.ActionID, question, event.Response)
		s.progress.RecordResponse(event.ActionID, event.EventID, event.Response, evaluated)
	}
	writeJSON(w, http.StatusOK, eventResponse{
		EventID:         result.EventID,
		ActionID:        result.ActionID,
		Applied:         result.Applied,
		Idempotent:      result.Idempotent,
		ActionCompleted: result.ActionCompleted,
	})
}

func (s *Server) evaluateStoredResponse(actionID string) (evaluatedDecision, error) {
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

	result := s.evaluator.Evaluate(actionID, question, event.Response)
	return evaluatedDecision{
		Result:   result,
		Decision: evaluation.DecisionFor(result.Outcome),
	}, nil
}

func (s *Server) evaluateAction(w http.ResponseWriter, _ *http.Request, actionID string) {
	evaluated, err := s.evaluateStoredResponse(actionID)
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, evaluationResponse{
		Evaluation:      evaluated.Result,
		Decision:        evaluated.Decision,
		DecisionMessage: evaluation.DecisionMessage(evaluated.Decision),
	})
}

func (s *Server) adaptiveAction(w http.ResponseWriter, _ *http.Request, actionID string) {
	evaluated, err := s.evaluateStoredResponse(actionID)
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	action, err := s.selector.Select(evaluated.Decision)
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	execution, state, err := s.processor.Process(action)
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	s.progress.MarkActionApplied(action.ActionID)
	writeJSON(w, http.StatusOK, adaptiveResponse{
		Evaluation:      evaluated.Result,
		Decision:        evaluated.Decision,
		DecisionMessage: evaluation.DecisionMessage(evaluated.Decision),
		Action:          action,
		Execution:       execution,
		State:           state,
	})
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

	content, ok := equationContent(s.engine.Snapshot(), request.ObjectID)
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
	case errors.Is(err, teaching.ErrActionConflict),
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
		errors.Is(err, equation.ErrNoUniqueSolution):
		return http.StatusUnprocessableEntity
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
