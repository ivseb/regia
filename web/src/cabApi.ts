// Modelli di change standard e CAB. Server: internal/api/cab.go, internal/modules/changemodel.
import { call } from "./api";
import type { CondCount } from "./casaApi";

const q = encodeURIComponent;

/** La finestra in cui si può eseguire un change del modello (giorni da 1 = lunedì a 7 = domenica). */
export type CabWindow = { days: number[]; from: string; to: string; timezone: string };

export type ChangeModel = {
  id: string;
  key: string;
  title: string;
  description: string;
  state: string;
  state_category: "todo" | "in_progress" | "done" | "cancelled";
  condition: string;
  window: CabWindow | null;
  valid_until: string | null;
  sample_rate: number;
  revoke_proposed_at: string | null;
  revoke_reason: string | null;
  revoke_incident_id: string | null;
  revoke_proposed_by: string | null;
  /** Vale per i change nuovi adesso: approvato, non scaduto, senza revoca proposta. */
  active: boolean;
  /** Perché non vale (una frase), vuoto se vale. */
  why: string;
  /** La definizione si modifica (solo in bozza). */
  editable: boolean;
  /** Quanti change si sono autorizzati con questo modello. */
  used: number;
  updated_at: string;
};

export type ChangeModelInput = {
  title?: string;
  description?: string;
  condition?: string;
  window?: CabWindow;
  clear_window?: boolean;
  valid_until?: string;
  sample_rate?: number;
};

export const cabApi = {
  models: () => call<{ items: ChangeModel[] }>("GET", "/change-models"),
  model: (ref: string) => call<ChangeModel>("GET", `/change-models/${q(ref)}`),
  create: (m: ChangeModelInput & { title: string }) => call<ChangeModel>("POST", "/change-models", m),
  update: (ref: string, m: ChangeModelInput) => call<ChangeModel>("PATCH", `/change-models/${q(ref)}`, m),
  proposeRevocation: (ref: string, reason: string) =>
    call<ChangeModel>("POST", `/change-models/${q(ref)}/revocation`, { reason }),
  /** «Oggi vera per N change su M», nella forma del costruttore di condizioni. */
  preview: (condition: string) => call<CondCount>("POST", "/change-models/preview", { condition }),
  composeMeeting: (id: string) => call<unknown>("POST", `/governance/meetings/${q(id)}/compose`),
};

/** Scopi di un punto dell'ordine del giorno, nell'ordine in cui l'interfaccia li raggruppa. */
export const PURPOSES = [
  "decision",
  "ratification",
  "retrospective_review",
  "sample",
  "information",
  "revocation",
] as const;
export type Purpose = (typeof PURPOSES)[number];

/** Gli esiti che un punto ammette, secondo lo scopo (specchio di governance/agenda.go). */
export const PURPOSE_DECISIONS: Record<Purpose, string[]> = {
  decision: ["approved", "approved_with_conditions", "deferred", "rejected", "informational"],
  ratification: ["approved", "rejected", "deferred"],
  retrospective_review: ["approved", "rejected", "deferred"],
  sample: ["approved", "rejected", "deferred"],
  information: ["informational"],
  revocation: ["approved", "rejected", "deferred"],
};
