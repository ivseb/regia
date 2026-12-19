import { send, type Desk, type Change, type Page } from "./model";
export type Mode = "synthesis" | "ask" | "interview" | "vision" | "analysis" | "candidate";
type Output = {
  next?: string;
  title: string;
  summary: string;
  citations: number[];
  facts?: string[];
  gaps?: string[];
  questions?: string[];
  criteria?: string;
  requirements?: string[];
  impacts?: string;
  tasks?: string[];
  estimate?: string;
};
export type Answer = {
  labels: string[];
  result: Output;
  personal: boolean;
  partial?: boolean;
  remaining?: number;
  tokens: number;
  cost: number;
};

export async function runAnalysis(
  d: Desk,
  input: Change,
  signal: AbortSignal,
  tick: (pending: number | undefined) => void,
) {
  const cost = { tokens: 0, cost: 0 };
  for (let i = 0; i < 50; i++) {
    signal.throwIfAborted();
    const a = await send<Answer>(d, input, true, signal);
    signal.throwIfAborted();
    cost.tokens += a.tokens;
    cost.cost += a.cost;
    if (!a.partial) return { ...a, ...cost };
    tick(a.remaining);
  }
  throw new Error("discovery.analysis.limit");
}

// Le risposte del modello possono suggerire soltanto pagine interne note.
export function destination(text: string): Page | undefined {
  const q = text.toLowerCase();
  if (/\b(vision|visione)\b/.test(q)) return "vision";
  if (/\b(intervist\w*|domand\w*|interview\w*|questions?|approfondiment\w*)\b/.test(q)) return "questions";
  if (/\b(iniziativ\w*|initiativ\w*|br|demand|work package)\b/.test(q)) return "candidates";
  if (/\b(analisi|analysis|impatt\w*|impact\w*)\b/.test(q)) return "analysis";
  if (/\b(font[ei]|sources?)\b/.test(q)) return "sources";
  if (/\b(panoramica|overview)\b/.test(q)) return "home";
}
export function task(page?: Page): Mode {
  switch (page) {
    case "vision":
      return "synthesis";
    case "questions":
      return "interview";
    case "candidates":
      return "candidate";
    case "analysis":
      return "analysis";
    default:
      return "ask";
  }
}
