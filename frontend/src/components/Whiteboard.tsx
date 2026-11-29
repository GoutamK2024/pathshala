import type { Content, WhiteboardObject, WhiteboardState } from "../types/contracts";
import { EquationView } from "./EquationView";

interface WhiteboardProps {
  state: WhiteboardState;
}

function renderContent(content: Content) {
  switch (content.kind) {
    case "equation":
      return <EquationView equation={content.equation} highlights={content.highlights} />;
    case "text":
      return <p className="board-text">{content.text}</p>;
    case "annotation":
      return <p className="board-annotation">{content.text}</p>;
    case "diagram":
      return <p className="board-diagram">Diagram: {content.description}</p>;
  }
}

function BoardObject({ object }: { object: WhiteboardObject }) {
  return (
    <div
      className="board-object"
      style={{ left: object.position.x, top: object.position.y }}
    >
      {renderContent(object.content)}
    </div>
  );
}

export function Whiteboard({ state }: WhiteboardProps) {
  return (
    <div className="whiteboard" data-version={state.version}>
      {state.objects
        .filter((object) => object.visible)
        .map((object) => (
          <BoardObject key={object.object_id} object={object} />
        ))}
    </div>
  );
}
