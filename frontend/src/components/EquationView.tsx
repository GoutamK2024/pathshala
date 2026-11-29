import { useEffect, useRef } from "react";
import katex from "katex";
import type { Equation, HighlightTarget, Side } from "../types/contracts";
import { constantLatex, hasVariable, variableLatex } from "../whiteboard/latex";

interface EquationViewProps {
  equation: Equation;
  highlights: HighlightTarget[];
}

interface MathFragmentProps {
  latex: string;
  active: boolean;
}

function MathFragment({ latex, active }: MathFragmentProps) {
  const ref = useRef<HTMLSpanElement>(null);

  useEffect(() => {
    if (ref.current) {
      katex.render(latex, ref.current, { throwOnError: false });
    }
  }, [latex]);

  return <span ref={ref} className={active ? "math-fragment highlighted" : "math-fragment"} />;
}

export function EquationView({ equation, highlights }: EquationViewProps) {
  const active = (side: Side, part: "variable" | "constant") =>
    highlights.some((target) => target.side === side && (target.term === part || target.term === "all"));

  const leftLeading = !hasVariable(equation.left);
  const rightLeading = !hasVariable(equation.right);

  return (
    <div className="equation">
      <MathFragment latex={variableLatex(equation.left)} active={active("left", "variable")} />
      <MathFragment latex={constantLatex(equation.left, leftLeading)} active={active("left", "constant")} />
      <span className="equals">=</span>
      <MathFragment latex={variableLatex(equation.right)} active={active("right", "variable")} />
      <MathFragment latex={constantLatex(equation.right, rightLeading)} active={active("right", "constant")} />
    </div>
  );
}
