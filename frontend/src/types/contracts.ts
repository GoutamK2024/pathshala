export const SCHEMA_VERSION = "1.0";

export type Variable = "x";

export interface Term {
  variable: Variable;
  coefficient: number;
  constant: number;
}

export interface Equation {
  left: Term;
  right: Term;
}

export type Side = "left" | "right";
export type TermPart = "variable" | "constant" | "all";

export interface HighlightTarget {
  side: Side;
  term: TermPart;
}

export interface Position {
  x: number;
  y: number;
}

export type Content =
  | { kind: "equation"; equation: Equation; highlights: HighlightTarget[] }
  | { kind: "text"; text: string }
  | { kind: "annotation"; text: string }
  | { kind: "diagram"; description: string };

export interface WhiteboardObject {
  object_id: string;
  type: "equation" | "text" | "annotation" | "diagram";
  position: Position;
  visible: boolean;
  content: Content;
}

export interface WhiteboardState {
  schema_version: string;
  board_id: string;
  version: number;
  lesson_id: string;
  objects: WhiteboardObject[];
}

export type PresentationCommand =
  | { type: "display_equation"; object_id: string; equation: Equation }
  | { type: "highlight"; object_id: string; target: HighlightTarget }
  | {
      type: "transform_equation";
      object_id: string;
      operation: { type: "add" | "subtract"; value: number; scope: "both" };
    }
  | {
      type: "annotate";
      object_id: string;
      position: Position;
      content: { kind: "annotation"; text: string };
    }
  | { type: "remove"; object_id: string }
  | { type: "clear" };

export type Interaction =
  | { type: "free_text"; prompt: string }
  | { type: "numeric"; prompt: string }
  | {
      type: "multiple_choice";
      prompt: string;
      options: { id: string; label: string }[];
    };

export type CompletionWaitFor =
  | "presentation_complete"
  | "student_response"
  | "student_task_complete";

export interface TeachingAction {
  schema_version: string;
  action_id: string;
  sequence: number;
  expected_presentation_version: number;
  teacher: { message: string };
  presentation: { commands: PresentationCommand[] };
  interaction?: Interaction;
  completion: { wait_for: CompletionWaitFor };
}

export type RuntimeEventType =
  | "presentation_complete"
  | "student_response"
  | "student_task_complete";

export interface RuntimeEvent {
  schema_version: string;
  event_id: string;
  action_id: string;
  type: RuntimeEventType;
  response?: string;
}

export interface EventResponse {
  event_id: string;
  action_id: string;
  applied: boolean;
  idempotent: boolean;
  action_completed: boolean;
}

export type EvaluationOutcome =
  | "understood"
  | "partially_understood"
  | "misconception"
  | "inconclusive";

export type TeachingDecision =
  | "proceed"
  | "clarify"
  | "remediate"
  | "ask_follow_up";

export interface EvaluationResult {
  action_id: string;
  outcome: EvaluationOutcome;
  explanation: string;
  misconception?: string;
  evaluator: string;
}

export interface EvaluationResponse {
  evaluation: EvaluationResult;
  decision: TeachingDecision;
  decision_message: string;
}

export interface AdaptiveResponse extends EvaluationResponse {
  action: TeachingAction;
  execution: ExecutionResult;
  state: WhiteboardState;
}

export interface ExecutionResult {
  action_id: string;
  applied: boolean;
  idempotent: boolean;
  teacher_message: string;
  commands_applied: number;
  version: number;
}

export interface ActionResponse {
  execution: ExecutionResult;
  state: WhiteboardState;
}

export interface SolutionResponse {
  valid: boolean;
  solution?: number;
  message: string;
}

export interface LearningObjective {
  id: string;
  text: string;
}

export interface TeachingActionRef {
  fixture: string;
}

export interface LessonSpec {
  schema_version: string;
  lesson_id: string;
  topic: string;
  grade: number;
  learning_objectives: LearningObjective[];
  teaching_actions: TeachingActionRef[];
  prerequisites: string[];
  constraints: {
    operations: ("add" | "subtract")[];
    allow_negative_numbers: boolean;
    variable: Variable;
  };
  assessment: { prompt: string; require_reasoning: boolean };
  initial_equation: Equation;
}

export type ObjectiveStatus = "not_started" | "in_progress" | "demonstrated";

export interface ObjectiveEvidence {
  objective_id: string;
  action_id: string;
  event_id?: string;
  evaluator?: string;
  outcome?: EvaluationOutcome;
  detail: string;
}

export interface LearningObjectiveProgress {
  id: string;
  text: string;
  status: ObjectiveStatus;
  evidence: ObjectiveEvidence[];
}

export interface LearningProgress {
  lesson_id: string;
  objectives: LearningObjectiveProgress[];
  completed: boolean;
}

export interface RuntimeInfo {
  evaluator_mode: "deterministic" | "ai" | string;
  evaluator_id: string;
}
