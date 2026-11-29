import type { Term } from "../types/contracts";

export function hasVariable(term: Term): boolean {
  return term.coefficient !== 0;
}

export function variableLatex(term: Term): string {
  if (!hasVariable(term)) {
    return "";
  }
  if (term.coefficient === 1) {
    return "x";
  }
  if (term.coefficient === -1) {
    return "-x";
  }
  return `${term.coefficient}x`;
}

export function constantLatex(term: Term, leading: boolean): string {
  if (term.constant === 0) {
    return "";
  }
  if (leading) {
    return String(term.constant);
  }
  return term.constant > 0 ? `+${term.constant}` : `-${Math.abs(term.constant)}`;
}
