import type { ExecutionResult, SolutionResponse } from "../types/contracts";

interface ActionPanelProps {
  version: number;
  busy: boolean;
  applied: boolean;
  execution: ExecutionResult | null;
  solution: SolutionResponse | null;
  error: string | null;
  onApply: () => void;
  onReset: () => void;
  onCheck: (value: number) => void;
}

export function ActionPanel({
  version,
  busy,
  applied,
  execution,
  solution,
  error,
  onApply,
  onReset,
  onCheck,
}: ActionPanelProps) {
  return (
    <aside className="action-panel">
      <h2>Demo controls</h2>
      <p className="version">Board version: {version}</p>

      <button type="button" onClick={onApply} disabled={busy || applied}>
        {applied ? "Step 1 applied" : "Apply step 1"}
      </button>
      <button type="button" onClick={onReset} disabled={busy}>
        Reset board
      </button>

      <div className="checks">
        <button type="button" onClick={() => onCheck(7)} disabled={busy}>
          Check x = 7
        </button>
        <button type="button" onClick={() => onCheck(8)} disabled={busy}>
          Check x = 8
        </button>
      </div>

      {execution && (
        <p className="execution">
          {execution.idempotent
            ? "Replay recognised; board version unchanged by the retry."
            : `Applied ${execution.commands_applied} commands.`}
        </p>
      )}
      {solution && <p className={solution.valid ? "solution valid" : "solution invalid"}>{solution.message}</p>}
      {error && <p className="error">{error}</p>}
    </aside>
  );
}
