// Ritorno alla richiesta («non fattibile così») e chiusura con restituzione del budget non impegnato:
// client delle API /projects/{ref}/return, /close-preview, /close-return, /portal/requests/{ref}/return e /demand/settings.
import { call, q } from "./";

export type ReturnAlternatives = { text: string; cost_cents: number | null; days: number | null };
export type ReturnStatus = "open" | "proceed" | "variation" | "closed";
export type ReturnDecision = "proceed" | "variation" | "close";

export type ReturnRecord = {
  id: string;
  project_id: string;
  project_key: string;
  project_title: string;
  request_id: string;
  request_key: string;
  request_title: string;
  review?: { id: string; key: string; title: string; outcome_label: string; note: string };
  /** close_proposed: chi guida il progetto propone di chiuderlo. */
  outcome: "not_feasible" | "close_proposed";
  reason: string;
  constraints: string;
  alternatives: ReturnAlternatives[];
  from_phase: string;
  to_phase: string;
  status: ReturnStatus;
  created_by: string;
  created_at: string;
  decided_by?: string;
  decided_at?: string;
  decision_note: string;
  chosen_alternative: number | null;
  variation?: { extra_budget_cents: number; extra_days: number; note: string; estimate_before_cents?: number };
};

export type RestituzioneLine = {
  allocation_id: string;
  element_key: string;
  label: string;
  period: string;
  fiscal_year: string;
  parent_label: string;
  allocated_cents: number;
  distributed_cents: number;
  used_cents: number;
  return_cents: number;
  over_cents: number;
};

export type RestituzionePreview = {
  lines: RestituzioneLine[];
  total_cents: number;
  by_target: { parent_id: string; parent_label: string; period: string; fiscal_year: string; cents: number }[];
  /** I periodi chiusi o in chiusura, dove non si restituisce niente. */
  skipped_periods: { name: string; status: "closing" | "closed" }[];
};

export type RestituzioneRecord = {
  id: string;
  batch_id: string;
  reason: string;
  total_cents: number;
  lines: RestituzioneLine[];
  created_at: string;
};

export type ReturnProposal = {
  review_id: string;
  key: string;
  title: string;
  outcome_label: string;
  note: string;
  work_package: boolean;
};
export type ReturnRequestRef = {
  id: string;
  key: string;
  title: string;
  phase: string;
  open: boolean;
  stays_open: boolean;
};

/**
 * Chi chiude il progetto: direct, subito chi guarda; propose, chi guarda lo propone e decide il business. why dice perché:
 * setting (scelta dell'organizzazione), no_request, nobody (nessuno decide per il business), decider, finance, admin, business.
 */
export type CloseMode = {
  mode: "direct" | "propose" | "";
  why: "business" | "setting" | "no_request" | "nobody" | "decider" | "finance" | "admin" | "";
  deciders: string[];
};

export type ReturnProject = {
  project_id: string;
  requests: ReturnRequestRef[];
  configured: boolean;
  return_phase: string;
  can_return: boolean;
  can_close: boolean;
  project_open: boolean;
  /** Il progetto è annullato ma la richiesta ne tiene ancora i soldi. */
  money_held: boolean;
  close: CloseMode;
  /** I giorni in più dati dal business che il piano non ha ancora. */
  plan_days: { return_id: string; days: number; note: string; decided_at: string | null }[];
  waiting: ReturnRecord | null;
  history: ReturnRecord[];
  proposals: ReturnProposal[];
  budget_returns: RestituzioneRecord[];
};

export type ReturnCreate = {
  request_id?: string;
  review_id?: string;
  reason: string;
  constraints?: string;
  alternatives: { text: string; cost_cents?: number | null; days?: number | null }[];
  /** Propone di chiudere il progetto, invece di dire che così non si può. */
  close?: boolean;
};

export type ReturnDecide = {
  decision: ReturnDecision;
  alternative?: number;
  note?: string;
  extra_budget_cents?: number;
  extra_days?: number;
};

export type ReturnView = {
  return: ReturnRecord | null;
  can_decide: boolean;
  by_admin: boolean;
  /** Falso se il progetto è già annullato: resta da decidere se liberare i suoi soldi. */
  project_open: boolean;
  past: ReturnRecord[];
};

export type ReturnClosePreview = {
  project_open: boolean;
  requests: ReturnRequestRef[];
  waiting: boolean;
  by_admin: boolean;
  budget: RestituzionePreview;
};
export type ReturnCloseResult = {
  project_phase: string;
  requests: ReturnRequestRef[];
  budget?: RestituzionePreview & { batch_id: string };
};

/** freeze_after_portfolio: da quando la richiesta è in portafoglio si cambia solo il budget (StalledRequest.tsx). */
export type DemandSettings = {
  return_phase: string;
  effective_phase: string;
  configured: boolean;
  phases: string[];
  freeze_after_portfolio: boolean;
  /** La chiusura di un progetto che ha una richiesta la decide il business. */
  business_closes: boolean;
};

export const returnKeys = {
  project: (ref: string) => ["ritorno-progetto", ref] as const,
  request: (ref: string) => ["ritorno-richiesta", ref] as const,
  preview: (ref: string) => ["ritorno-anteprima", ref] as const,
  settings: ["demand-settings"] as const,
};

export const returnApi = {
  project: (ref: string) => call<ReturnProject>("GET", `/projects/${q(ref)}/return`),
  create: (ref: string, b: ReturnCreate) => call<ReturnRecord>("POST", `/projects/${q(ref)}/return`, b),
  planUpdated: (ref: string) => call<ReturnProject>("POST", `/projects/${q(ref)}/return/plan-updated`),
  closePreview: (ref: string) => call<ReturnClosePreview>("GET", `/projects/${q(ref)}/close-preview`),
  close: (ref: string, reason: string) =>
    call<ReturnCloseResult>("POST", `/projects/${q(ref)}/close-return`, { reason }),
  request: (ref: string) => call<ReturnView>("GET", `/portal/requests/${q(ref)}/return`),
  decide: (ref: string, b: ReturnDecide) =>
    call<{ return: ReturnRecord }>("POST", `/portal/requests/${q(ref)}/return/decide`, b),
  settings: () => call<DemandSettings>("GET", "/demand/settings"),
  saveSettings: (return_phase: string) => call<DemandSettings>("PUT", "/demand/settings", { return_phase }),
  saveFreeze: (freeze_after_portfolio: boolean) =>
    call<DemandSettings>("PUT", "/demand/settings", { freeze_after_portfolio }),
  saveBusinessCloses: (business_closes: boolean) =>
    call<DemandSettings>("PUT", "/demand/settings", { business_closes }),
  commonFacts: (types: string[]) =>
    call<{ facts: import("./").FactInfo[] }>("GET", `/conditions/common-facts?types=${q(types.join(","))}`),
};
