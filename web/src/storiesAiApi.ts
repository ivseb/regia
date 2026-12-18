// Story proposte dall'AI per un epic (funzione «stories», docs/sviluppo/ai.md).
import { call } from "./api";

const q = encodeURIComponent;

export type AIStoryProposal = {
  id: string;
  title: string;
  description: string;
  /** Markdown, un punto d'elenco per criterio. */
  criteria: string;
  points: number | null;
  reason: string;
  confidence: "high" | "medium" | "low";
  status: string;
  /** Origine: «regia» (il modello di Regia) o «mcp» (scritta dall'assistente di un client MCP). */
  origin?: "regia" | "mcp";
  created_at: string;
};

export type AIStoryProposals = {
  epic: string;
  epic_id: string;
  space_key: string;
  /** La story ha il campo dei punti. */
  points: boolean;
  /** La story ha il campo dei criteri (altrimenti finiscono nella descrizione). */
  criteria: boolean;
  skipped?: number;
  read?: { origin: string[]; applications: number; existing: number };
  proposals: AIStoryProposal[];
};

export type AIStoryAccept = {
  id: string;
  title?: string;
  description?: string;
  criteria?: string;
  points?: number;
  no_points?: boolean;
};

export type AIStoryDecided = {
  created: { id: string; story_id: string; story_key: string; title: string; edited: boolean }[];
  failed: { id: string; title: string; error: string }[];
  discarded: number;
  proposals: AIStoryProposal[];
};

const base = (epic: string) => `/work/elements/${q(epic)}/ai-stories`;

export const storiesAiApi = {
  open: (epic: string) => call<AIStoryProposals>("GET", base(epic)),
  propose: (epic: string) => call<AIStoryProposals>("POST", base(epic)),
  decide: (epic: string, d: { accept?: AIStoryAccept[]; discard?: string[] }) =>
    call<AIStoryDecided>("POST", `${base(epic)}/decide`, d),
};
