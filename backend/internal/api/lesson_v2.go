package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/lessonv2"
	"pathshala/backend/internal/progress"
	"pathshala/backend/internal/teaching"
)

var (
	ErrInvalidLessonV2 = errors.New("invalid lesson specification v2")

	v2RuleNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

	supportedV2Decisions = []lessonv2.Decision{
		lessonv2.DecisionClarify,
		lessonv2.DecisionRemediate,
		lessonv2.DecisionAskFollowUp,
		lessonv2.DecisionProceed,
	}
)

func resolveV2Fixture(contractsDir, fixture string) (string, error) {
	examplesDir := filepath.Join(contractsDir, "examples")
	if fixture == "" || !strings.HasSuffix(fixture, ".json") || fixture != filepath.Base(fixture) || filepath.Clean(fixture) != fixture || strings.ContainsAny(fixture, `/\`) {
		return "", fmt.Errorf("unsafe fixture reference %q", fixture)
	}
	path := filepath.Join(examplesDir, fixture)
	rel, err := filepath.Rel(examplesDir, path)
	if err != nil || rel != fixture {
		return "", fmt.Errorf("fixture reference %q escapes examples directory", fixture)
	}
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("fixture %s does not exist: %w", fixture, err)
	}
	return path, nil
}

func validateV2ActionFixture(contractsDir string, schemas *SchemaValidator, fixture, actionID string, sequence int) (teaching.TeachingAction, error) {
	path, err := resolveV2Fixture(contractsDir, fixture)
	if err != nil {
		return teaching.TeachingAction{}, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return teaching.TeachingAction{}, fmt.Errorf("read fixture %s: %w", fixture, err)
	}
	if err := schemas.ValidateTeachingAction(raw); err != nil {
		return teaching.TeachingAction{}, fmt.Errorf("invalid teaching action fixture %s: %w", fixture, err)
	}
	action, err := teaching.ParseAction(raw)
	if err != nil {
		return teaching.TeachingAction{}, fmt.Errorf("parse teaching action fixture %s: %w", fixture, err)
	}
	if action.ActionID != actionID {
		return teaching.TeachingAction{}, fmt.Errorf("fixture %s has action_id %q, want %q", fixture, action.ActionID, actionID)
	}
	if action.Sequence != sequence {
		return teaching.TeachingAction{}, fmt.Errorf("fixture %s has sequence %d, want %d", fixture, action.Sequence, sequence)
	}
	return action, nil
}

func newProgressConfig(loaded *lessonv2.LoadedLesson) (progress.Config, error) {
	solution, err := loaded.Lesson.InitialEquation.Solution()
	if err != nil {
		return progress.Config{}, fmt.Errorf("lesson v2 solution: %w", err)
	}
	cfg := progress.Config{
		LessonID:           loaded.Lesson.LessonID,
		Solution:           solution,
		ObjectivesByAction: make(map[string][]progress.ObjectiveID),
	}
	for _, objective := range loaded.Lesson.LearningObjectives {
		cfg.Objectives = append(cfg.Objectives, progress.ObjectiveDefinition{
			ID:                  progress.ObjectiveID(objective.ID),
			Text:                objective.Description,
			MasteryRule:         objective.Mastery.Rule,
			EvidenceRequirement: objective.Mastery.EvidenceRequirement,
		})
	}
	for _, action := range loaded.ActionSet.NormalActions {
		cfg.ObjectivesByAction[action.ActionID] = contractObjectiveIDs(action.Objectives)
	}
	for _, action := range loaded.ActionSet.AdaptiveActions {
		cfg.ObjectivesByAction[action.ActionID] = contractObjectiveIDs(action.Objectives)
	}
	return cfg, nil
}

func contractObjectiveIDs(objectiveIDs []lessonv2.ObjectiveID) []progress.ObjectiveID {
	converted := make([]progress.ObjectiveID, 0, len(objectiveIDs))
	for _, objectiveID := range objectiveIDs {
		converted = append(converted, progress.ObjectiveID(objectiveID))
	}
	return converted
}

func validateV2Mastery(mastery lessonv2.Mastery) error {
	if mastery.Rule == "" {
		return fmt.Errorf("mastery rule is required")
	}
	if !v2RuleNamePattern.MatchString(string(mastery.Rule)) {
		return fmt.Errorf("mastery rule %q has an invalid name", mastery.Rule)
	}
	expectedEvidence, documented := progress.EvidenceRequirementForRule(mastery.Rule)
	if !documented {
		return fmt.Errorf("mastery rule %q has no detector", mastery.Rule)
	}
	if mastery.EvidenceRequirement == "" {
		return fmt.Errorf("evidence requirement is required")
	}
	if !v2RuleNamePattern.MatchString(string(mastery.EvidenceRequirement)) {
		return fmt.Errorf("evidence requirement %q has an invalid name", mastery.EvidenceRequirement)
	}
	if mastery.EvidenceRequirement != expectedEvidence {
		return fmt.Errorf("rule %q requires evidence %q, got %q", mastery.Rule, expectedEvidence, mastery.EvidenceRequirement)
	}
	return nil
}

func v2IsSupportedDecision(decision lessonv2.Decision) bool {
	for _, supported := range supportedV2Decisions {
		if decision == supported {
			return true
		}
	}
	return false
}

func loadEvaluationPolicyContract(contractsDir string, schemas *SchemaValidator, reference lessonv2.EvaluationPolicyRef) (evaluation.PolicyContract, error) {
	if reference.PolicyID == "" || reference.Version == "" {
		return evaluation.PolicyContract{}, fmt.Errorf("policy_id and version are required")
	}
	fixture, err := evaluation.PolicyFixtureFor(evaluation.PolicyReference{PolicyID: reference.PolicyID, Version: reference.Version})
	if err != nil {
		return evaluation.PolicyContract{}, err
	}
	path, err := resolveV2Fixture(contractsDir, fixture)
	if err != nil {
		return evaluation.PolicyContract{}, fmt.Errorf("evaluation policy fixture: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return evaluation.PolicyContract{}, fmt.Errorf("read evaluation policy fixture %s: %v", fixture, err)
	}
	if err := schemas.ValidateEvaluationPolicy(raw); err != nil {
		return evaluation.PolicyContract{}, err
	}
	var contract evaluation.PolicyContract
	if err := json.Unmarshal(raw, &contract); err != nil {
		return evaluation.PolicyContract{}, fmt.Errorf("unmarshal evaluation policy: %v", err)
	}
	if contract.SchemaVersion != evaluation.PolicySchemaVersion {
		return evaluation.PolicyContract{}, fmt.Errorf("unsupported evaluation policy schema_version %q", contract.SchemaVersion)
	}
	if contract.PolicyID != reference.PolicyID || contract.Version != reference.Version {
		return evaluation.PolicyContract{}, fmt.Errorf("evaluation policy reference mismatch: lesson %q version %q, policy %q version %q", reference.PolicyID, reference.Version, contract.PolicyID, contract.Version)
	}
	return contract, nil
}

func evaluationPolicyForMode(contract evaluation.PolicyContract, mode string) (*evaluation.CompiledPolicy, error) {
	switch mode {
	case EvaluatorModeDeterministic:
		return evaluation.CompilePolicy(contract)
	case EvaluatorModeAI:
		return evaluation.CompilePolicyForEvaluator(contract, evaluation.AIEvaluatorID)
	default:
		return nil, fmt.Errorf("unknown evaluator mode %q", mode)
	}
}

func LoadLessonV2(cfg lessonv2.Config, schemas *SchemaValidator) (*lessonv2.LoadedLesson, error) {
	if schemas == nil {
		return nil, fmt.Errorf("%w: schema validator is required", ErrInvalidLessonV2)
	}
	lessonPath, err := resolveV2Fixture(cfg.ContractsDir, cfg.LessonFixture)
	if err != nil {
		return nil, fmt.Errorf("%w: lesson fixture: %v", ErrInvalidLessonV2, err)
	}
	actionSetPath, err := resolveV2Fixture(cfg.ContractsDir, cfg.ActionSetFixture)
	if err != nil {
		return nil, fmt.Errorf("%w: action set fixture: %v", ErrInvalidLessonV2, err)
	}

	lessonRaw, err := os.ReadFile(lessonPath)
	if err != nil {
		return nil, fmt.Errorf("%w: read lesson fixture %s: %v", ErrInvalidLessonV2, cfg.LessonFixture, err)
	}
	if err := schemas.ValidateLessonSpecV2(lessonRaw); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidLessonV2, err)
	}
	var lesson lessonv2.LessonSpec
	if err := json.Unmarshal(lessonRaw, &lesson); err != nil {
		return nil, fmt.Errorf("%w: unmarshal lesson: %v", ErrInvalidLessonV2, err)
	}
	if lesson.SchemaVersion != lessonv2.LessonSchemaVersion {
		return nil, fmt.Errorf("%w: unsupported lesson schema_version %q", ErrInvalidLessonV2, lesson.SchemaVersion)
	}
	if lesson.ActionSet.Fixture != cfg.ActionSetFixture {
		return nil, fmt.Errorf("%w: configured action set fixture %q does not match lesson reference %q", ErrInvalidLessonV2, cfg.ActionSetFixture, lesson.ActionSet.Fixture)
	}

	actionSetRaw, err := os.ReadFile(actionSetPath)
	if err != nil {
		return nil, fmt.Errorf("%w: read action set fixture %s: %v", ErrInvalidLessonV2, cfg.ActionSetFixture, err)
	}
	if err := schemas.ValidateActionSet(actionSetRaw); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidLessonV2, err)
	}
	var actionSet lessonv2.ActionSet
	if err := json.Unmarshal(actionSetRaw, &actionSet); err != nil {
		return nil, fmt.Errorf("%w: unmarshal action set: %v", ErrInvalidLessonV2, err)
	}
	if actionSet.SchemaVersion != lessonv2.ActionSetSchemaVersion {
		return nil, fmt.Errorf("%w: unsupported action set schema_version %q", ErrInvalidLessonV2, actionSet.SchemaVersion)
	}
	if lesson.ActionSet.ID == "" {
		return nil, fmt.Errorf("%w: lesson action_set.id is required", ErrInvalidLessonV2)
	}
	if lesson.ActionSet.Version < 1 {
		return nil, fmt.Errorf("%w: lesson action_set.version must be at least 1", ErrInvalidLessonV2)
	}
	if lesson.ActionSet.ID != actionSet.ActionSetID {
		return nil, fmt.Errorf("%w: action set id mismatch: lesson %q, action set %q", ErrInvalidLessonV2, lesson.ActionSet.ID, actionSet.ActionSetID)
	}
	if lesson.ActionSet.Version != actionSet.Version {
		return nil, fmt.Errorf("%w: action set version mismatch: lesson %d, action set %d", ErrInvalidLessonV2, lesson.ActionSet.Version, actionSet.Version)
	}

	evaluationPolicyContract, err := loadEvaluationPolicyContract(cfg.ContractsDir, schemas, lesson.EvaluationPolicy)
	if err != nil {
		return nil, fmt.Errorf("%w: evaluation policy: %v", ErrInvalidLessonV2, err)
	}
	policy, err := evaluation.CompilePolicy(evaluationPolicyContract)
	if err != nil {
		return nil, fmt.Errorf("%w: evaluation policy: %v", ErrInvalidLessonV2, err)
	}

	return validateV2LoadedLesson(cfg.ContractsDir, schemas, lesson, actionSet, evaluationPolicyContract, policy)
}

func validateV2LoadedLesson(contractsDir string, schemas *SchemaValidator, lesson lessonv2.LessonSpec, actionSet lessonv2.ActionSet, evaluationPolicyContract evaluation.PolicyContract, policy *evaluation.CompiledPolicy) (*lessonv2.LoadedLesson, error) {
	objectiveIDs := make(map[lessonv2.ObjectiveID]struct{}, len(lesson.LearningObjectives))
	for _, objective := range lesson.LearningObjectives {
		if objective.ID == "" {
			return nil, fmt.Errorf("%w: objective id is required", ErrInvalidLessonV2)
		}
		if _, ok := objectiveIDs[lessonv2.ObjectiveID(objective.ID)]; ok {
			return nil, fmt.Errorf("%w: duplicate objective id %q", ErrInvalidLessonV2, objective.ID)
		}
		objectiveIDs[lessonv2.ObjectiveID(objective.ID)] = struct{}{}
		if err := validateV2Mastery(objective.Mastery); err != nil {
			return nil, fmt.Errorf("%w: objective %q: %v", ErrInvalidLessonV2, objective.ID, err)
		}
	}

	restricted := make(map[lessonv2.PresentationMethod]struct{}, len(lesson.PresentationPreferences.Restricted))
	for _, method := range lesson.PresentationPreferences.Restricted {
		restricted[method] = struct{}{}
	}
	for _, method := range lesson.PresentationPreferences.Required {
		if _, ok := restricted[method]; ok {
			return nil, fmt.Errorf("%w: presentation method %q is both required and restricted", ErrInvalidLessonV2, method)
		}
	}

	seenActionIDs := make(map[string]struct{}, len(actionSet.NormalActions)+len(actionSet.AdaptiveActions))
	normalSequences := make(map[int]struct{}, len(actionSet.NormalActions))
	normalActions := make([]teaching.TeachingAction, 0, len(actionSet.NormalActions))
	adaptiveActions := make(map[lessonv2.Decision]teaching.TeachingAction, len(actionSet.AdaptiveActions))
	actionsByID := make(map[string]teaching.TeachingAction, len(actionSet.NormalActions)+len(actionSet.AdaptiveActions))
	decisions := make(map[lessonv2.Decision][]string, len(supportedV2Decisions))

	previousSequence := 0
	for _, action := range actionSet.NormalActions {
		if action.ActionID == "" {
			return nil, fmt.Errorf("%w: action id is required", ErrInvalidLessonV2)
		}
		if _, ok := seenActionIDs[action.ActionID]; ok {
			return nil, fmt.Errorf("%w: duplicate action id %q", ErrInvalidLessonV2, action.ActionID)
		}
		seenActionIDs[action.ActionID] = struct{}{}
		if action.Role == lessonv2.ActionRoleAdaptiveAlternative {
			return nil, fmt.Errorf("%w: normal action %q has role %q", ErrInvalidLessonV2, action.ActionID, action.Role)
		}
		if len(action.Objectives) == 0 {
			return nil, fmt.Errorf("%w: normal action %q has no objectives", ErrInvalidLessonV2, action.ActionID)
		}
		if _, ok := normalSequences[action.Sequence]; ok {
			return nil, fmt.Errorf("%w: duplicate normal action sequence %d", ErrInvalidLessonV2, action.Sequence)
		}
		if previousSequence != 0 && action.Sequence <= previousSequence {
			return nil, fmt.Errorf("%w: normal action sequence %d is not after %d", ErrInvalidLessonV2, action.Sequence, previousSequence)
		}
		previousSequence = action.Sequence
		normalSequences[action.Sequence] = struct{}{}
		for _, objectiveID := range action.Objectives {
			if _, ok := objectiveIDs[objectiveID]; !ok {
				return nil, fmt.Errorf("%w: action %q references unknown objective %q", ErrInvalidLessonV2, action.ActionID, objectiveID)
			}
		}
		parsed, err := validateV2ActionFixture(contractsDir, schemas, action.Fixture, action.ActionID, action.Sequence)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidLessonV2, err)
		}
		normalActions = append(normalActions, parsed)
		actionsByID[action.ActionID] = parsed
	}

	for _, action := range actionSet.AdaptiveActions {
		if action.ActionID == "" {
			return nil, fmt.Errorf("%w: action id is required", ErrInvalidLessonV2)
		}
		if _, ok := seenActionIDs[action.ActionID]; ok {
			return nil, fmt.Errorf("%w: duplicate action id %q", ErrInvalidLessonV2, action.ActionID)
		}
		seenActionIDs[action.ActionID] = struct{}{}
		if action.Role != lessonv2.ActionRoleAdaptiveAlternative {
			return nil, fmt.Errorf("%w: adaptive action %q has role %q", ErrInvalidLessonV2, action.ActionID, action.Role)
		}
		for _, objectiveID := range action.Objectives {
			if _, ok := objectiveIDs[objectiveID]; !ok {
				return nil, fmt.Errorf("%w: action %q references unknown objective %q", ErrInvalidLessonV2, action.ActionID, objectiveID)
			}
		}
		if _, ok := normalSequences[action.Sequence]; ok {
			return nil, fmt.Errorf("%w: adaptive action %q uses normal sequence %d", ErrInvalidLessonV2, action.ActionID, action.Sequence)
		}
		if !v2IsSupportedDecision(action.Decision) {
			return nil, fmt.Errorf("%w: adaptive action %q has unsupported decision %q", ErrInvalidLessonV2, action.ActionID, action.Decision)
		}
		parsed, err := validateV2ActionFixture(contractsDir, schemas, action.Fixture, action.ActionID, action.Sequence)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidLessonV2, err)
		}
		adaptiveActions[action.Decision] = parsed
		actionsByID[action.ActionID] = parsed
		decisions[action.Decision] = append(decisions[action.Decision], action.ActionID)
	}
	for _, decision := range supportedV2Decisions {
		actions := decisions[decision]
		if len(actions) != 1 {
			return nil, fmt.Errorf("%w: decision %q maps to %d actions, want 1", ErrInvalidLessonV2, decision, len(actions))
		}
	}
	for _, decision := range policy.Decisions() {
		if _, ok := adaptiveActions[lessonv2.Decision(decision)]; !ok {
			return nil, fmt.Errorf("%w: evaluation policy decision %q has no adaptive action", ErrInvalidLessonV2, decision)
		}
	}

	return &lessonv2.LoadedLesson{
		Lesson:                   lesson,
		ActionSet:                actionSet,
		NormalActions:            normalActions,
		AdaptiveActions:          adaptiveActions,
		ActionsByID:              actionsByID,
		EvaluationPolicyContract: evaluationPolicyContract,
		EvaluationPolicy:         policy,
	}, nil
}
