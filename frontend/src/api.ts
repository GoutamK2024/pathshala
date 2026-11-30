import type {
  ActionResponse,
  AdaptiveResponse,
  EvaluationResponse,
  EventResponse,
  LearningProgress,
  LessonSpec,
  RuntimeEvent,
  RuntimeInfo,
  SolutionResponse,
  TeachingAction,
  WhiteboardState,
} from "./types/contracts";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, init);
  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as { error?: string } | null;
    throw new Error(body?.error ?? `Request failed with status ${response.status}`);
  }
  return (await response.json()) as T;
}

const jsonPost = (body: unknown): RequestInit => ({
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

export const api = {
  getLesson: () => request<LessonSpec>("/api/lesson"),
  getRuntime: () => request<RuntimeInfo>("/api/runtime"),
  getBoard: () => request<WhiteboardState>("/api/board"),
  getDemoAction: () => request<TeachingAction>("/api/actions/demo"),
  getNextAction: () => request<TeachingAction>("/api/actions/next"),
  applyAction: (action: TeachingAction) => request<ActionResponse>("/api/actions", jsonPost(action)),
  submitEvent: (event: RuntimeEvent) => request<EventResponse>("/api/events", jsonPost(event)),
  getProgress: () => request<LearningProgress>("/api/progress"),
  evaluateResponse: (actionID: string) =>
    request<EvaluationResponse>(`/api/actions/${actionID}/evaluate`, { method: "POST" }),
  applyAdaptiveAction: (actionID: string) =>
    request<AdaptiveResponse>(`/api/actions/${actionID}/adaptive`, { method: "POST" }),
  resetBoard: () => request<WhiteboardState>("/api/board/reset", { method: "POST" }),
  checkSolution: (value: number) =>
    request<SolutionResponse>("/api/solutions/check", jsonPost({ object_id: "equation-1", value })),
};
