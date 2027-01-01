// I soldi chiesti in più per un lavoro già approvato (internal/api/finance/budget_asks.go).
import { call, q } from "./";
import type { ChangeRequest } from "./projectsApi";

export type AskBlocked = { code: string; params?: Record<string, unknown> };

export type MoneyAsk = {
  id: string;
  origin: "business" | "change";
  source_id: string;
  project_id: string;
  /** Quanto in più, o in meno con il segno. */
  delta_cents: number;
  extra_days: number;
  reason: string;
  status: "to_send" | "submitted" | "approved" | "rejected" | "withdrawn";
  asked_by: string;
  asked_at: string;
  waiting_on: string[];
  blocked: AskBlocked | null;
  granted_cents: number | null;
  decision_note: string;
  decided_at: string | null;
  can_answer: boolean;
};

export type SignedAsk = {
  ask: {
    origin: MoneyAsk["origin"];
    delta_cents: number;
    extra_days: number;
    reason: string;
    asked_by: string;
    project_key: string;
    project_title: string;
  } | null;
  /** La change request che si approva con la stessa firma. */
  change: ChangeRequest | null;
};

export type AskAnswer = { status: MoneyAsk["status"]; blocked?: AskBlocked | null };

export const moneyAskKeys = {
  of: (ref: string) => ["budget-asks", ref] as const,
  step: (id: string) => ["budget-ask-step", id] as const,
};

export const moneyAskApi = {
  of: (ref: string) => call<{ items: MoneyAsk[] }>("GET", `/elements/${q(ref)}/budget-asks`),
  ofStep: (id: string) => call<SignedAsk>("GET", `/approvals/steps/${q(id)}/budget-ask`),
  send: (id: string) => call<AskAnswer>("POST", `/finance/budget-asks/${q(id)}/send`),
  close: (id: string, note: string, included: boolean) =>
    call<AskAnswer>("POST", `/finance/budget-asks/${q(id)}/close`, { note, included }),
};
