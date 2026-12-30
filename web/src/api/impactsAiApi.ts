// Impatti proposti dall'AI per una richiesta (funzione «impacts», docs/development/ai.md).
import { call, q } from "./";

export type ImpactSourceKind = "text" | "asset" | "catalog" | "similar" | "dependencies" | "discovery";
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
  /** Le modifiche da fare, in Markdown; vuoto finché nessuno le scrive. */
  changes: string;
  confidence: "high" | "medium" | "low";
  sources: ImpactSource[];
  status: string;
  /** Origine: «regia» (il modello di Regia) o «mcp» (scritta dall'assistente di un client MCP). */
  origin?: "regia" | "mcp";
  /** Proposta dall'analisi all'invio della richiesta (la decide chi fa l'analisi). */
  at_submit?: boolean;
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

/** Analisi all'invio della richiesta (internal/ai/submit.go): categoria di rischio proposta e
 * quante applicazioni sono state proposte. */
export type AIIntake = {
  state: "running" | "done";
  /** ok, no_field, already_set o il codice dell'errore. */
  risk_outcome?: string;
  /** ok, off o il codice dell'errore. */
  impacts_outcome?: string;
  risk: {
    field: string;
    field_name: string;
    option_id: string;
    value: string;
    reason: string;
    status: "proposed" | "accepted" | "discarded";
    current?: string;
  } | null;
  impacts: number;
  open: number;
  created_at: string;
  finished_at?: string;
};

const base = (request: string) => `/demand/requests/${q(request)}/ai-impacts`;
const intakeBase = (request: string) => `/demand/requests/${q(request)}/ai-intake`;

export const impactsAiApi = {
  open: (request: string) => call<AIImpactProposals>("GET", base(request)),
  propose: (request: string) => call<AIImpactProposals>("POST", base(request)),
  decide: (request: string, d: { accept?: { id: string; change_kind?: string }[]; discard?: string[] }) =>
    call<AIImpactDecided>("POST", `${base(request)}/decide`, d),
  /** L'AI scrive le modifiche da fare sull'applicazione proposta. */
  describe: (request: string, id: string) => call<AIImpactProposals>("POST", `${base(request)}/${q(id)}/changes`),
  writeChanges: (request: string, id: string, changes: string) =>
    call<AIImpactProposals>("PUT", `${base(request)}/${q(id)}/changes`, { changes }),
  intake: (request: string) => call<{ analysis: AIIntake | null }>("GET", intakeBase(request)),
  decideRisk: (request: string, accept: boolean) =>
    call<{ analysis: AIIntake | null }>("POST", `${intakeBase(request)}/risk`, { accept }),
};
