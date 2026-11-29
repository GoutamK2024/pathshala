import type { LearningProgress } from "../types/contracts";

interface ProgressPanelProps {
  progress: LearningProgress | null;
}

function statusLabel(status: string): string {
  return status.replace(/_/g, " ");
}

export function ProgressPanel({ progress }: ProgressPanelProps) {
  return (
    <section className="progress-panel" aria-live="polite">
      <h2>Learning progress</h2>
      {!progress ? (
        <p>Loading progress…</p>
      ) : (
        <>
          <p>{progress.completed ? "Lesson complete. All objectives demonstrated." : "Lesson in progress."}</p>
          <ul>
            {progress.objectives.map((objective) => (
              <li key={objective.id}>
                <strong>{objective.id}</strong>: {statusLabel(objective.status)}
                <span> — {objective.text}</span>
                {objective.evidence.length > 0 && (
                  <ul>
                    {objective.evidence.map((evidence, index) => (
                      <li key={`${evidence.event_id}-${index}`}>
                        {evidence.detail} <em>({evidence.action_id})</em>
                      </li>
                    ))}
                  </ul>
                )}
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}
