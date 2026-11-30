package lessonv2

import (
	"pathshala/backend/internal/equation"
	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/teaching"
)

const (
	LessonSchemaVersion    = "2.0"
	ActionSetSchemaVersion = "1.0"

	LessonFixture    = "lesson-linear-equations-v2.json"
	ActionSetFixture = "linear-equations-actions-v1.json"
)

type TeachingStrategy string

const (
	TeachingStrategyGuidelineBased TeachingStrategy = "guideline_based"
	TeachingStrategyPrescriptive   TeachingStrategy = "prescriptive"
)

type AdaptationFreedom string

const (
	AdaptationFreedomFlexible   AdaptationFreedom = "flexible"
	AdaptationFreedomModerate   AdaptationFreedom = "moderate"
	AdaptationFreedomRestricted AdaptationFreedom = "restricted"
)

type GapHandling string

const (
	GapHandlingInlineRefresher GapHandling = "inline_refresher"
	GapHandlingRecommendLesson GapHandling = "recommend_lesson"
)

type MasteryRule string

const (
	MasteryRuleEqualitySameValue    MasteryRule = "equality_same_value"
	MasteryRuleSameOperationBalance MasteryRule = "same_operation_balance"
	MasteryRuleNumericSolution      MasteryRule = "numeric_solution"
	MasteryRuleSubstitutionCheck    MasteryRule = "substitution_check"
)

type EvidenceRequirement string

const (
	EvidenceSameValueExplanation     EvidenceRequirement = "same_value_explanation"
	EvidenceSameOperationExplanation EvidenceRequirement = "same_operation_explanation"
	EvidenceNumericSolution          EvidenceRequirement = "numeric_solution"
	EvidenceSubstitutionVerification EvidenceRequirement = "substitution_verification"
)

type AssessmentMethod string

const (
	AssessmentFreeTextExplanation AssessmentMethod = "free_text_explanation"
	AssessmentNumericResponse     AssessmentMethod = "numeric_response"
)

type PresentationMethod string

const (
	PresentationVisualExplanation PresentationMethod = "visual_explanation"
	PresentationDiagram           PresentationMethod = "diagram"
	PresentationAnalogy           PresentationMethod = "analogy"
	PresentationWorkedExample     PresentationMethod = "worked_example"
)

type Operation string

const (
	OperationAdd      Operation = "add"
	OperationSubtract Operation = "subtract"
)

type ObjectiveID string

type Decision string

const (
	DecisionClarify     Decision = "clarify"
	DecisionRemediate   Decision = "remediate"
	DecisionAskFollowUp Decision = "ask_follow_up"
	DecisionProceed     Decision = "proceed"
)

type ActionRole string

const (
	ActionRoleInstruction         ActionRole = "instruction"
	ActionRoleFormativeCheck      ActionRole = "formative_check"
	ActionRoleSummativeCheck      ActionRole = "summative_check"
	ActionRoleAdaptiveAlternative ActionRole = "adaptive_alternative"
)

type Prerequisite struct {
	ID                  string      `json:"id"`
	Description         string      `json:"description"`
	GapHandling         GapHandling `json:"gap_handling"`
	RecommendedLessonID string      `json:"recommended_lesson_id,omitempty"`
}

type Mastery struct {
	Rule                MasteryRule         `json:"rule"`
	EvidenceRequirement EvidenceRequirement `json:"evidence_requirement"`
}

type LearningObjective struct {
	ID                         string             `json:"id"`
	Description                string             `json:"description"`
	ExpectedCapability         string             `json:"expected_capability"`
	Mastery                    Mastery            `json:"mastery"`
	FormativeAssessmentMethods []AssessmentMethod `json:"formative_assessment_methods"`
	SummativeAssessmentMethods []AssessmentMethod `json:"summative_assessment_methods"`
}

type Boundaries struct {
	MustCover    []string `json:"must_cover"`
	MustNotCover []string `json:"must_not_cover"`
}

type PresentationPreferences struct {
	Required   []PresentationMethod `json:"required"`
	Preferred  []PresentationMethod `json:"preferred"`
	Restricted []PresentationMethod `json:"restricted"`
}

type Assessment struct {
	Prompt           string `json:"prompt"`
	RequireReasoning bool   `json:"require_reasoning"`
}

type Constraints struct {
	Operations           []Operation `json:"operations"`
	AllowNegativeNumbers bool        `json:"allow_negative_numbers"`
	Variable             string      `json:"variable"`
}

type ActionSetRef struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Fixture string `json:"fixture"`
}

type EvaluationPolicyRef struct {
	PolicyID string `json:"policy_id"`
	Version  string `json:"version"`
}

type LessonSpec struct {
	SchemaVersion           string                  `json:"schema_version"`
	LessonID                string                  `json:"lesson_id"`
	Subject                 string                  `json:"subject"`
	Grade                   int                     `json:"grade"`
	Topic                   string                  `json:"topic"`
	Title                   string                  `json:"title"`
	TeachingStrategy        TeachingStrategy        `json:"teaching_strategy"`
	AdaptationFreedom       AdaptationFreedom       `json:"adaptation_freedom"`
	Prerequisites           []Prerequisite          `json:"prerequisites"`
	LearningObjectives      []LearningObjective     `json:"learning_objectives"`
	Boundaries              Boundaries              `json:"boundaries"`
	PresentationPreferences PresentationPreferences `json:"presentation_preferences"`
	Assessment              Assessment              `json:"assessment"`
	Constraints             Constraints             `json:"constraints"`
	InitialEquation         equation.Equation       `json:"initial_equation"`
	EvaluationPolicy        EvaluationPolicyRef     `json:"evaluation_policy"`
	ActionSet               ActionSetRef            `json:"action_set"`
}

type NormalAction struct {
	ActionID   string        `json:"action_id"`
	Fixture    string        `json:"fixture"`
	Sequence   int           `json:"sequence"`
	Role       ActionRole    `json:"role"`
	Objectives []ObjectiveID `json:"objectives"`
}

type AdaptiveAction struct {
	ActionID   string        `json:"action_id"`
	Fixture    string        `json:"fixture"`
	Sequence   int           `json:"sequence"`
	Role       ActionRole    `json:"role"`
	Objectives []ObjectiveID `json:"objectives"`
	Decision   Decision      `json:"decision"`
}

type ActionSet struct {
	SchemaVersion   string           `json:"schema_version"`
	ActionSetID     string           `json:"action_set_id"`
	Version         int              `json:"version"`
	NormalActions   []NormalAction   `json:"normal_actions"`
	AdaptiveActions []AdaptiveAction `json:"adaptive_actions"`
}

type LoadedLesson struct {
	Lesson                   LessonSpec
	ActionSet                ActionSet
	NormalActions            []teaching.TeachingAction
	AdaptiveActions          map[Decision]teaching.TeachingAction
	ActionsByID              map[string]teaching.TeachingAction
	EvaluationPolicyContract evaluation.PolicyContract
	EvaluationPolicy         *evaluation.CompiledPolicy
}

type Config struct {
	ContractsDir     string
	LessonFixture    string
	ActionSetFixture string
}

func DefaultConfig(contractsDir string) Config {
	return Config{
		ContractsDir:     contractsDir,
		LessonFixture:    LessonFixture,
		ActionSetFixture: ActionSetFixture,
	}
}
