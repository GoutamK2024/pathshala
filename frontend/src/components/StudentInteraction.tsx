interface StudentInteractionProps {
  prompt: string | null;
  value: string;
  busy: boolean;
  disabled: boolean;
  confirmation: string | null;
  onChange: (value: string) => void;
  onSubmit: () => void;
}

export function StudentInteraction({
  prompt,
  value,
  busy,
  disabled,
  confirmation,
  onChange,
  onSubmit,
}: StudentInteractionProps) {
  if (!prompt) {
    return null;
  }

  return (
    <section className="student-interaction">
      <h2>Your explanation</h2>
      <p>{prompt}</p>
      <textarea
        aria-label="Your explanation"
        rows={3}
        value={value}
        disabled={busy || disabled}
        onChange={(event) => onChange(event.target.value)}
      />
      <button
        type="button"
        onClick={onSubmit}
        disabled={busy || disabled || value.trim() === ""}
      >
        {busy ? "Submitting…" : "Submit response"}
      </button>
      {confirmation && <p className="confirmation">{confirmation}</p>}
    </section>
  );
}
