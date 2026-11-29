interface TeacherMessageProps {
  message: string | null;
}

export function TeacherMessage({ message }: TeacherMessageProps) {
  return (
    <section className="teacher-message" aria-live="polite">
      <h2>Teacher</h2>
      <p>{message ?? "Press “Apply step 1” to begin the lesson."}</p>
    </section>
  );
}
