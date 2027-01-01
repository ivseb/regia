// Comitati: seduta modificabile e annullata con la motivazione
//, correzione e rettifica delle decisioni, condizioni delle approvazioni come voci.
// Server: internal/api/governance/committees.go, internal/modules/governance/corrections.go, internal/engine/approval/conditions.go.
import { call, type AgendaItem, type MeetingDetail, q } from "./";

/** Correzione prima del verbale («correction») o rettifica dopo («rectification»). */
export type Correction = {
  kind: "correction" | "rectification";
  from_outcome: string;
  from_note: string | null;
  from_conditions: string | null;
  outcome: string;
  note: string | null;
  conditions: string | null;
  reason: string;
  by: string | null;
  at: string;
};

/** L'approvazione in corso sulla richiesta quando l'organo non ha un passo attivo (governance/open_steps.go). */
export type OpenApproval = { stage: string; approvers: string[] };
/** Una decisione già presa su un passo precedente della stessa approvazione (governance/context.go). */
export type PriorDecision = {
  stage: string;
  approver: string;
  decided_by: string | null;
  outcome: string;
  note: string | null;
  conditions: string | null;
  decided_at: string | null;
};
/** Il budget in decisione e quanto resta nell'area da cui attinge. */
export type ItemBudget = {
  step_id?: string;
  kind: string;
  version: number;
  fiscal_year: string;
  total_cents: number;
  has_node: boolean;
  numbers_known: boolean;
  area?: string;
  allocated_cents: number;
  available_cents: number;
  others_cents: number;
  pending_cents: number;
};
/** Un membro del comitato che è sponsor, richiedente o project manager del punto. */
export type Conflict = { member_id: string; name: string; role: string; role_name: string; is_chair: boolean };
export type AgendaItemMore = AgendaItem & {
  /** A che titolo il punto è all'ordine del giorno (cab/AgendaByPurpose.tsx) e che cosa è l'elemento. */
  purpose?: string;
  purpose_name?: string;
  type?: string;
  type_name?: string;
  corrections?: Correction[];
  open_approval?: OpenApproval;
  prior_decisions?: PriorDecision[];
  budget?: ItemBudget;
  conflicts?: Conflict[];
  /** Chi ha prenotato il punto: riceve un avviso se lo si toglie. */
  booked_by?: string;
};

export type MeetingMore = MeetingDetail & {
  items: AgendaItemMore[];
  can_correct?: boolean;
  /** Può spostare e annullare la seduta anche chi è solo membro, se l'organo lo consente. */
  can_schedule?: boolean;
  duration_minutes?: number | null;
  cancel_reason?: string | null;
  cancelled_at?: string | null;
  cancelled_by?: string | null;
};

/** Una condizione indicata da chi decide; responsabile e scadenza sono facoltativi. */
export type ConditionInput = { text: string; owner_id?: string; due?: string };

export type Condition = {
  id: string;
  request_id: string;
  step_id: string;
  ordinal: number;
  text: string;
  owner_id: string | null;
  owner: string | null;
  due: string | null;
  late: boolean;
  status: "open" | "met";
  met_at: string | null;
  met_by: string | null;
  met_note: string | null;
  decided_by: string | null;
  can_meet: boolean;
  can_edit: boolean;
};

/** Una condizione da soddisfare in «Da fare». */
export type ConditionTodo = {
  id: string;
  text: string;
  due: string | null;
  late: boolean;
  element_key: string;
  title: string;
  stage: string;
  decided_by: string | null;
};

export type CorrectionInput = {
  decision: string;
  note?: string;
  conditions?: string;
  condition_items?: ConditionInput[];
  reason: string;
};

const mp = (id: string) => `/governance/meetings/${q(id)}`;

/** Solo le condizioni con un testo; responsabile e scadenza vuoti non si mandano. */
export function cleanConditions(items: ConditionInput[]): ConditionInput[] {
  return items
    .map((c) => ({
      text: c.text.trim(),
      ...(c.owner_id ? { owner_id: c.owner_id } : {}),
      ...(c.due ? { due: c.due } : {}),
    }))
    .filter((c) => c.text !== "");
}

export const comitatiApi = {
  meeting: (id: string) => call<MeetingMore>("GET", mp(id)),
  update: (id: string, m: { body_id: string; title: string; scheduled_at: string; location: string; link: string }) =>
    call<MeetingMore>("PATCH", mp(id), m),
  start: (id: string) => call<MeetingMore>("POST", `${mp(id)}/status`, { status: "held" }),
  cancel: (id: string, reason: string) =>
    call<MeetingMore>("POST", `${mp(id)}/status`, { status: "cancelled", reason }),
  decide: (
    id: string,
    element: string,
    decision: string,
    note: string,
    conditions: ConditionInput[],
    conflictConfirmed = false,
    version?: string,
  ) =>
    call<MeetingMore>("POST", `${mp(id)}/items/${q(element)}/decision`, {
      decision,
      note,
      condition_items: cleanConditions(conditions),
      conflict_confirmed: conflictConfirmed,
      evidence_version: version,
    }),
  correct: (id: string, element: string, input: CorrectionInput) =>
    call<MeetingMore>("POST", `${mp(id)}/items/${q(element)}/correction`, input),
  conditions: (ref: string) => call<{ items: Condition[] }>("GET", `/elements/${q(ref)}/approval-conditions`),
  updateCondition: (id: string, patch: { owner_id?: string; due?: string }) =>
    call<Condition>("PATCH", `/approval-conditions/${q(id)}`, patch),
  meet: (id: string, note: string) => call<Condition>("POST", `/approval-conditions/${q(id)}/met`, { note }),
  reopen: (id: string) => call<Condition>("POST", `/approval-conditions/${q(id)}/reopen`),
};

export type OpenCondition = {
  id: string;
  text: string;
  owner: string | null;
  due: string | null;
  late: boolean;
  request: { id: string; key: string; title: string };
};

export const openConditions = (ref: string) =>
  call<{ items: OpenCondition[] }>("GET", `/elements/${q(ref)}/open-conditions`);
