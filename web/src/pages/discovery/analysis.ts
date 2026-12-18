import { send, type Desk, type Change } from "./model";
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
