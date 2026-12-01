// Impatti proposti dall'AI per una richiesta (funzione «impatti», docs/sviluppo/ai.md).
import { call } from "./api";

const q = encodeURIComponent;

export type ImpactSourceKind = "testo" | "asset" | "catalogo" | "simili" | "dipendenze";
export type ImpactSource = { kind: ImpactSourceKind; detail?: string };

export type AIImpactProposal = {
  id: string;
  application_id: string;
  application_key: string;
  application: string;
  code: string | null;
  team: string | null;
  change_kind: string;
  reason: string;
  confidence: "alta" | "media" | "bassa";
  sources: ImpactSource[];
  status: string;
  /** Origine: «regia» (il modello di Regia) o «mcp» (scritta dall'assistente di un client MCP). */
  origin?: "regia" | "mcp";
  created_at: string;
};

export type AIImpactProposals = {
  request: string;
  request_id: string;
  skipped?: number;
  read?: { assets: number; catalog: number; similar: number; impacted: number };
  proposals: AIImpactProposal[];
};

export type AIImpactDecided = {
  created: {
    id: string;
    impact_id: string;
    impact_key: string;
    application: string;
    edited: boolean;
  }[];
  failed: { id: string; application: string; error: string }[];
  discarded: number;
  proposals: AIImpactProposal[];
};

const base = (request: string) => `/demand/requests/${q(request)}/ai-impacts`;

export const impactsAiApi = {
  open: (request: string) => call<AIImpactProposals>("GET", base(request)),
  propose: (request: string) => call<AIImpactProposals>("POST", base(request)),
  decide: (request: string, d: { accept?: { id: string; change_kind?: string }[]; discard?: string[] }) =>
    call<AIImpactDecided>("POST", `${base(request)}/decide`, d),
};
