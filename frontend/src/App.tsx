import { useEffect, useState } from "react";
import { api } from "./api";
import { ActionPanel } from "./components/ActionPanel";
import { ProgressPanel } from "./components/ProgressPanel";
import { StudentInteraction } from "./components/StudentInteraction";
import { TeacherMessage } from "./components/TeacherMessage";
import { Whiteboard } from "./components/Whiteboard";
import {
  SCHEMA_VERSION,
  type EvaluationResponse,
  type ExecutionResult,
  type LearningProgress,
  type RuntimeInfo,
  type SolutionResponse,
  type TeachingAction,
  type WhiteboardState,
} from "./types/contracts";

function createEventId(): string {
  const uuid = globalThis.crypto?.randomUUID?.();
  return uuid ?? `event-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

export default function App() {
  const [board, setBoard] = useState<WhiteboardState | null>(null);
  const [topic, setTopic] = useState("");
  const [runtime, setRuntime] = useState<RuntimeInfo | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [execution, setExecution] = useState<ExecutionResult | null>(null);
  const [solution, setSolution] = useState<SolutionResponse | null>(null);
  const [progress, setProgress] = useState<LearningProgress | null>(null);
  const [action, setAction] = useState<TeachingAction | null>(null);
  const [responseText, setResponseText] = useState("");
  const [conversation, setConversation] = useState<string[]>([]);
  const [confirmation, setConfirmation] = useState<string | null>(null);
  const [evaluation, setEvaluation] = useState<EvaluationResponse | null>(null);
  const [evaluatedActionID, setEvaluatedActionID] = useState<string | null>(null);
  const [adaptiveApplied, setAdaptiveApplied] = useState(false);
  const [responseSubmitted, setResponseSubmitted] = useState(false);
  const [busy, setBusy] = useState(false);
  const [applied, setApplied] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    Promise.all([api.getBoard(), api.getLesson(), api.getProgress(), api.getRuntime()])
      .then(([state, lesson, progressState, runtimeInfo]) => {
        if (active) {
          setBoard(state);
          setTopic(lesson.topic);
          setProgress(progressState);
          setRuntime(runtimeInfo);
        }
      })
      .catch((cause: unknown) => {
        if (active) {
          setError(cause instanceof Error ? cause.message : String(cause));
        }
      });
    return () => {
      active = false;
    };
  }, []);

  const run = async (task: () => Promise<void>) => {
    setBusy(true);
    setError(null);
    try {
      await task();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      setBusy(false);
    }
  };

  const applyStep = () =>
    run(async () => {
      const nextAction = await api.getNextAction();
      const response = await api.applyAction(nextAction);
      setBoard(response.state);
      setExecution(response.execution);
      setMessage(response.execution.teacher_message);
      setAction(nextAction);
      setResponseText("");
      setConversation([]);
      setConfirmation(null);
      setEvaluation(null);
      setEvaluatedActionID(null);
      setAdaptiveApplied(false);
      setResponseSubmitted(false);
      setSolution(null);
      setApplied(true);
      setProgress(await api.getProgress());
    });

  const submitResponse = () => {
    if (!action || responseText.trim() === "") {
      return;
    }
    const response = responseText.trim();
    run(async () => {
      if (!adaptiveApplied) {
        setEvaluation(null);
      }
      const result = await api.submitEvent({
        schema_version: SCHEMA_VERSION,
        event_id: createEventId(),
        action_id: action.action_id,
        type: "student_response",
        response,
      });
      setConversation((entries) => [...entries, response]);
      setConfirmation(
        result.action_completed
          ? adaptiveApplied
            ? "Response submitted. Adaptive interaction is complete."
            : "Response submitted. Step 1 is complete."
          : "Response recorded.",
      );
      setResponseText("");
      setResponseSubmitted(true);
      setProgress(await api.getProgress());
    });
  };

  const evaluate = () => {
    if (!action || !responseSubmitted || adaptiveApplied) {
      return;
    }
    run(async () => {
      const actionID = action.action_id;
      const result = await api.evaluateResponse(actionID);
      setEvaluatedActionID(actionID);
      setEvaluation(result);
    });
  };

  const applyAdaptive = () => {
    if (!evaluatedActionID || !evaluation || adaptiveApplied) {
      return;
    }
    run(async () => {
      const result = await api.applyAdaptiveAction(evaluatedActionID);
      setBoard(result.state);
      setExecution(result.execution);
      setMessage(result.execution.teacher_message);
      setAction(result.action);
      setResponseText("");
      setConfirmation(null);
      setResponseSubmitted(false);
      setEvaluation({
        evaluation: result.evaluation,
        decision: result.decision,
        decision_message: result.decision_message,
      });
      setAdaptiveApplied(true);
      setSolution(null);
      setApplied(true);
      setProgress(await api.getProgress());
    });
  };

  const continueLesson = () =>
    run(async () => {
      const nextAction = await api.getNextAction();
      const response = await api.applyAction(nextAction);
      setBoard(response.state);
      setExecution(response.execution);
      setMessage(response.execution.teacher_message);
      setAction(nextAction);
      setResponseText("");
      setConfirmation(null);
      setEvaluation(null);
      setEvaluatedActionID(null);
      setAdaptiveApplied(true);
      setResponseSubmitted(false);
      setSolution(null);
      setApplied(true);
      setProgress(await api.getProgress());
    });

  const reset = () =>
    run(async () => {
      const state = await api.resetBoard();
      setBoard(state);
      setMessage(null);
      setExecution(null);
      setAction(null);
      setResponseText("");
      setConversation([]);
      setConfirmation(null);
      setEvaluation(null);
      setEvaluatedActionID(null);
      setAdaptiveApplied(false);
      setResponseSubmitted(false);
      setSolution(null);
      setApplied(false);
      setProgress(await api.getProgress());
    });

  const check = (value: number) =>
    run(async () => {
      setSolution(await api.checkSolution(value));
    });

  return (
    <main className="app">
      <header>
        <h1>Pathshala · Learner Runtime</h1>
        <p>{topic || "Loading lesson…"}</p>
        {runtime && (
          <p className="runtime-mode" aria-live="polite">
            <strong>Evaluator:</strong>{" "}
            {runtime.evaluator_mode === "ai" ? "AI (Gemini)" : "Deterministic"}
            {runtime.evaluator_id ? ` · ${runtime.evaluator_id}` : ""}
          </p>
        )}
      </header>
      <TeacherMessage message={message} />
      <section className="conversation" aria-live="polite">
        <h2>Conversation</h2>
        {conversation.length === 0 ? (
          <p>No responses yet.</p>
        ) : (
          <ul>
            {conversation.map((entry, index) => (
              <li key={index}>
                <strong>Student:</strong> {entry}
              </li>
            ))}
          </ul>
        )}
      </section>
      <StudentInteraction
        prompt={action?.interaction?.prompt ?? null}
        value={responseText}
        busy={busy}
        disabled={!applied || !action?.interaction || responseSubmitted}
        confirmation={confirmation}
        onChange={setResponseText}
        onSubmit={submitResponse}
      />
      {responseSubmitted && adaptiveApplied && !progress?.completed && (
        <section className="lesson-actions">
          <button type="button" onClick={continueLesson} disabled={busy}>
            {busy ? "Continuing…" : "Continue lesson"}
          </button>
        </section>
      )}
      {progress?.completed && (
        <section className="lesson-complete" aria-live="polite">
          <h2>Lesson complete</h2>
          <p>All learning objectives have been demonstrated.</p>
        </section>
      )}
      {(evaluation || (action && responseSubmitted && !adaptiveApplied)) && (
        <section className="evaluation" aria-live="polite">
          <h2>Evaluation</h2>
          {!adaptiveApplied && (
            <button type="button" onClick={evaluate} disabled={busy || !responseSubmitted}>
              {busy ? "Evaluating…" : "Evaluate response"}
            </button>
          )}
          {evaluation && !adaptiveApplied && (
            <button type="button" onClick={applyAdaptive} disabled={busy}>
              {busy ? "Applying…" : "Apply selected action"}
            </button>
          )}
          {evaluation && (
            <div className="evaluation-result">
              <p>
                <strong>Outcome:</strong>{" "}
                {evaluation.evaluation.outcome.replace(/_/g, " ")}
              </p>
              <p>{evaluation.evaluation.explanation}</p>
              {evaluation.evaluation.misconception && (
                <p>
                  <strong>Misconception:</strong>{" "}
                  {evaluation.evaluation.misconception.replace(/_/g, " ")}
                </p>
              )}
              <p>
                <strong>Teaching decision:</strong>{" "}
                {evaluation.decision.replace(/_/g, " ")}
              </p>
              <p>{evaluation.decision_message}</p>
            </div>
          )}
          {adaptiveApplied && action && (
            <p className="selected-action">
              <strong>Selected teaching action:</strong> {action.action_id}
            </p>
          )}
        </section>
      )}
      <ProgressPanel progress={progress} />
      <div className="workspace">
        {board ? <Whiteboard state={board} /> : <p className="loading">Loading whiteboard…</p>}
        <ActionPanel
          version={board?.version ?? 0}
          busy={busy}
          applied={applied}
          execution={execution}
          solution={solution}
          error={error}
          onApply={applyStep}
          onReset={reset}
          onCheck={check}
        />
      </div>
    </main>
  );
}
