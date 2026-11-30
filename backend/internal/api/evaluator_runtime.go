package api

import (
	"context"
	"fmt"
	"os"
	"strings"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/gemini"
	"pathshala/backend/internal/lessonv2"
	"pathshala/backend/internal/progress"
)

const (
	EvaluatorModeDeterministic = "deterministic"
	EvaluatorModeAI            = "ai"
	EvaluatorModeEnvVar        = "PATHSHALA_EVALUATOR"
)

type EvaluationRequest struct {
	ActionID           string
	Question           string
	LearnerResponse    string
	ObjectiveIDs       []progress.ObjectiveID
	ObjectivesOptional bool
}

type RuntimeEvaluator interface {
	Evaluate(ctx context.Context, req EvaluationRequest) (evaluation.Result, error)
}

type deterministicRuntimeEvaluator struct {
	evaluator evaluation.Evaluator
}

func (d deterministicRuntimeEvaluator) Evaluate(_ context.Context, req EvaluationRequest) (evaluation.Result, error) {
	return d.evaluator.Evaluate(req.ActionID, req.Question, req.LearnerResponse), nil
}

type aiRuntimeEvaluator struct {
	evaluator  *evaluation.AIEvaluator
	lesson     evaluation.LessonContext
	objectives map[string]evaluation.ObjectiveContext
}

func (a aiRuntimeEvaluator) Evaluate(ctx context.Context, req EvaluationRequest) (evaluation.Result, error) {
	objectiveIDs := uniqueObjectiveIDs(req.ObjectiveIDs)
	objectives := make([]evaluation.ObjectiveContext, 0, len(objectiveIDs))
	for _, objectiveID := range objectiveIDs {
		id := string(objectiveID)
		objective, ok := a.objectives[id]
		if !ok {
			return evaluation.Result{}, fmt.Errorf("%w: unknown objective %q for action %q", evaluation.ErrInvalidAIInput, id, req.ActionID)
		}
		objectives = append(objectives, objective)
	}

	return a.evaluator.EvaluateResponse(ctx, evaluation.AIInput{
		ActionID:           req.ActionID,
		Lesson:             a.lesson,
		Question:           req.Question,
		LearnerResponse:    req.LearnerResponse,
		Objectives:         objectives,
		ObjectivesOptional: req.ObjectivesOptional || len(objectives) == 0,
	})
}

func resolveEvaluatorMode(mode string) (string, error) {
	resolved := strings.TrimSpace(mode)
	if resolved == "" {
		resolved = strings.TrimSpace(os.Getenv(EvaluatorModeEnvVar))
	}
	if resolved == "" {
		resolved = EvaluatorModeDeterministic
	}
	switch resolved {
	case EvaluatorModeDeterministic, EvaluatorModeAI:
		return resolved, nil
	default:
		return "", fmt.Errorf("unknown %s %q: supported values are %q and %q", EvaluatorModeEnvVar, resolved, EvaluatorModeDeterministic, EvaluatorModeAI)
	}
}

func newRuntimeEvaluator(cfg ServerConfig, lesson *lessonv2.LoadedLesson, mode string) (RuntimeEvaluator, error) {
	switch mode {
	case EvaluatorModeDeterministic:
		if lesson.EvaluationPolicy == nil {
			return nil, fmt.Errorf("%w: evaluation policy is required", ErrInvalidLessonV2)
		}
		evaluator, err := evaluation.NewEvaluator(lesson.EvaluationPolicy.EvaluatorID())
		if err != nil {
			return nil, err
		}
		return deterministicRuntimeEvaluator{evaluator: evaluator}, nil
	case EvaluatorModeAI:
		client := cfg.GeminiClient
		if client == nil {
			geminiCfg, err := gemini.ConfigFromEnv()
			if err != nil {
				return nil, err
			}
			if err := geminiCfg.Validate(); err != nil {
				return nil, err
			}
			client, err = gemini.NewGenAIClient(context.Background(), geminiCfg)
			if err != nil {
				return nil, err
			}
		}
		evaluator, err := evaluation.NewAIEvaluator(client)
		if err != nil {
			return nil, err
		}
		objectives := make(map[string]evaluation.ObjectiveContext, len(lesson.Lesson.LearningObjectives))
		for _, objective := range lesson.Lesson.LearningObjectives {
			objectives[objective.ID] = evaluation.ObjectiveContext{
				ID:                 objective.ID,
				Description:        objective.Description,
				ExpectedCapability: objective.ExpectedCapability,
				Mastery: evaluation.MasteryContext{
					Rule:                string(objective.Mastery.Rule),
					EvidenceRequirement: string(objective.Mastery.EvidenceRequirement),
				},
			}
		}
		return aiRuntimeEvaluator{
			evaluator: evaluator,
			lesson: evaluation.LessonContext{
				LessonID: lesson.Lesson.LessonID,
				Subject:  lesson.Lesson.Subject,
				Grade:    lesson.Lesson.Grade,
				Topic:    lesson.Lesson.Topic,
				Title:    lesson.Lesson.Title,
			},
			objectives: objectives,
		}, nil
	default:
		return nil, fmt.Errorf("unknown evaluator mode %q", mode)
	}
}
