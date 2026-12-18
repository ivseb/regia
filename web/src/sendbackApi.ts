// Ritorno alla richiesta («non fattibile così») e chiusura con restituzione del budget non impegnato:
// client delle API /projects/{ref}/return, /close-preview, /close-return, /portal/requests/{ref}/return e /demand/settings.
import { call } from "./api";

const q = encodeURIComponent;

export type RitornoAlternative = { text: string; cost_cents: number | null; days: number | null };
export type RitornoStatus = "open" | "proceed" | "variation" | "closed";
export type RitornoDecision = "proceed" | "variation" | "close";

export type RitornoRecord = {
  id: string;
  project_id: string;
  project_key: string;
  project_title: string;
  request_id: string;
  request_key: string;
  request_title: string;
  review?: { id: string; key: string; title: string; outcome_label: string; note: string };
  outcome: "not_feasible";
  reason: string;
  constraints: string;
  alternatives: RitornoAlternative[];
  from_phase: string;
  to_phase: string;
  status: RitornoStatus;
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
  warnings: string[];
};

export type RestituzionePreview = {
  lines: RestituzioneLine[];
  total_cents: number;
  by_target: { parent_id: string; parent_label: string; period: string; fiscal_year: string; cents: number }[];
  unlinked_budgets: number;
  warnings: string[];
};

export type RestituzioneRecord = {
  id: string;
  batch_id: string;
  reason: string;
  total_cents: number;
  lines: RestituzioneLine[];
  created_at: string;
};

export type RitornoProposal = {
  review_id: string;
  key: string;
  title: string;
  outcome_label: string;
  note: string;
  work_package: boolean;
};
export type RitornoRequestRef = { id: string; key: string; title: string; phase: string; open: boolean };

export type RitornoProject = {
  project_id: string;
  requests: RitornoRequestRef[];
  configured: boolean;
  return_phase: string;
  can_return: boolean;
  can_close: boolean;
  project_open: boolean;
  waiting: RitornoRecord | null;
  history: RitornoRecord[];
  proposals: RitornoProposal[];
  budget_returns: RestituzioneRecord[];
};

export type RitornoCreate = {
  request_id?: string;
  review_id?: string;
  reason: string;
  constraints?: string;
  alternatives: { text: string; cost_cents?: number | null; days?: number | null }[];
};

export type RitornoDecide = {
  decision: RitornoDecision;
  alternative?: number;
  note?: string;
  extra_budget_cents?: number;
  extra_days?: number;
};

export type RitornoView = {
  return: RitornoRecord | null;
  can_decide: boolean;
  by_admin: boolean;
  past: RitornoRecord[];
};

export type RitornoClosePreview = {
  project_open: boolean;
  requests: RitornoRequestRef[];
  waiting: boolean;
  by_admin: boolean;
  budget: RestituzionePreview;
};
export type RitornoCloseResult = {
  project_phase: string;
  requests: RitornoRequestRef[];
  budget?: RestituzionePreview & { batch_id: string };
};

/** freeze_after_portfolio: da quando la richiesta è in portafoglio si cambia solo il budget (StalledRequest.tsx). */
export type DemandSettings = {
  return_phase: string;
  effective_phase: string;
  configured: boolean;
  phases: string[];
  freeze_after_portfolio: boolean;
};

export const ritornoKeys = {
  project: (ref: string) => ["ritorno-progetto", ref] as const,
  request: (ref: string) => ["ritorno-richiesta", ref] as const,
  preview: (ref: string) => ["ritorno-anteprima", ref] as const,
  settings: ["demand-settings"] as const,
};

export const ritornoApi = {
  project: (ref: string) => call<RitornoProject>("GET", `/projects/${q(ref)}/return`),
  create: (ref: string, b: RitornoCreate) => call<RitornoRecord>("POST", `/projects/${q(ref)}/return`, b),
  closePreview: (ref: string) => call<RitornoClosePreview>("GET", `/projects/${q(ref)}/close-preview`),
  close: (ref: string, reason: string) =>
    call<RitornoCloseResult>("POST", `/projects/${q(ref)}/close-return`, { reason }),
  request: (ref: string) => call<RitornoView>("GET", `/portal/requests/${q(ref)}/return`),
  decide: (ref: string, b: RitornoDecide) =>
    call<{ return: RitornoRecord }>("POST", `/portal/requests/${q(ref)}/return/decide`, b),
  settings: () => call<DemandSettings>("GET", "/demand/settings"),
  saveSettings: (return_phase: string) => call<DemandSettings>("PUT", "/demand/settings", { return_phase }),
  saveFreeze: (freeze_after_portfolio: boolean) =>
    call<DemandSettings>("PUT", "/demand/settings", { freeze_after_portfolio }),
  commonFacts: (types: string[]) =>
    call<{ facts: import("./api").FactInfo[] }>("GET", `/conditions/common-facts?types=${q(types.join(","))}`),
};
