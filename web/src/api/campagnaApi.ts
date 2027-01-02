// Campagna di demand per esercizio. Server: internal/api/demand/demand_campaign.go e
// internal/modules/demand/campaign*.go.
import type { ApprovalRequestMore } from "./approvalsApi";
import type { EstimateBasis } from "./estimateBasis";
import { call, q } from "./";

export type CampaignStatus = "draft" | "open" | "closed";

export type CampaignStage = {
  key: string;
  ordinal: number;
  label: string;
  starts_on: string | null;
  ends_on: string | null;
  /** Oggi cade nelle date della fase (calcolata dal server). */
  current: boolean;
};

export type StageInput = { key: string; label: string; starts_on: string | null; ends_on: string | null };

/** Le regole facoltative: valgono solo mentre la campagna è aperta. */
export type CampaignRules = {
  /** Le richieste si inviano solo nelle date della raccolta. */
  hold_submissions: boolean;
  /** I budget dell'anno vanno in approvazione solo dopo la chiusura. */
  hold_budgets: boolean;
  /** La gara è per i soldi di questo fondo; vuoto: per tutto il budget dell'anno. */
  fund_id: string;
};

export type Campagna = {
  id: string;
  fiscal_year_id: string;
  fiscal_year: string;
  title: string;
  status: CampaignStatus;
  group_field: string | null;
  subgroup_field: string | null;
  opened_at: string | null;
  closed_at: string | null;
  baseline_id: string | null;
  note: string;
  /** Quanto si può vincere: i soldi del fondo in gara o il budget dell'anno (non si copia). */
  envelope_cents: number | null;
  /** Il nome del fondo in gara; vuoto se la gara è per tutto il budget dell'anno. */
  fund: string;
  phases: CampaignStage[];
  current_phase: CampaignStage | null;
  requests: number;
  /** Quanto pesano le richieste vive (budget approvato, altrimenti stima massima). */
  committed_cents: number;
  invites: number;
  can_manage: boolean;
  created_at: string;
  /** Da quando si può chiudere, se quel giorno non è ancora arrivato. */
  closes_from: string | null;
  can_close_early: boolean;
  /** I budget decisi qui e andati in approvazione dopo la chiusura: se ce n'è, la campagna non si riapre più. */
  budgets_sent: number;
  /** Una decisione sola per tutte le richieste dentro, se è stata chiesta. */
  approval: CampaignApproval | null;
} & CampaignRules;

export type CampaignDecider = "body" | "group" | "member" | "self";

export type CampaignApprovalInput = {
  decider: CampaignDecider;
  id: string;
  /** La fase in cui passano le richieste approvate; vuoto: restano dove sono. */
  move_to: string;
};

export type CampaignApproval = {
  /** Nullo se ha deciso chi ha chiuso la campagna. */
  request: ApprovalRequestMore | null;
  move_to: string;
  approved_at: string | null;
  approved_by: string;
  /** Le richieste approvate che aspettano ancora qualcosa, con il motivo. */
  left: {
    element_id: string;
    key: string;
    title: string;
    reason: string;
    code: string;
    params?: Record<string, string | number>;
  }[];
};

export type CampaignApprovalChoices = {
  bodies: { id: string; name: string }[];
  /** Chi guarda segue la finanza: può far decidere anche un gruppo, una persona o decidere da sé. */
  free: boolean;
  /** L'organo che decide sul fondo in gara. */
  body: string;
  /** La prossima fase in cui il processo chiede un'approvazione. */
  move_to: string;
};

/** Ciò che legge chi decide una campagna. */
export type CampaignReview = {
  campaign_id: string;
  campaign: string;
  fiscal_year: string;
  fund: string;
  move_to: string;
  amount_cents: number;
  later_cents: number;
  budget_cents: number | null;
  requests: NonNullable<Baseline["rows"]>;
  left_out: number;
  left_out_cents: number;
};

export type Scadenza = {
  id: string;
  phase_key: string;
  phase_label: string;
  group_value: string | null;
  group_label: string;
  subgroup_value: string | null;
  subgroup_label: string;
  due_on: string;
  note: string;
  status: "upcoming" | "met" | "late";
  incomplete: number;
  days_late: number;
};

/** La pagina della campagna: la campagna con le scadenze e gli invitati. */
export type CampagnaPagina = Omit<Campagna, "invites"> & { invites: Invitation[]; deadlines: Scadenza[] };

export type Invitation = {
  member_id: string;
  name: string;
  group_value: string | null;
  group_label: string;
  invited_at: string;
  reminded_at: string | null;
};

export type InventoryEntry = {
  /** 0: non è in graduatoria (per esempio è ancora in Bozza), non conta nel plafond. */
  position: number;
  id: string;
  key: string;
  title: string;
  state: string;
  group: string | null;
  group_label: string;
  subgroup: string | null;
  subgroup_label: string;
  mandatory: boolean;
  score: number | null;
  /** Quanto chiede per l'anno e per quelli dopo; `amount_cents` e `later_cents` sono quanto si propone di darle. */
  asked_cents: number;
  amount_cents: number;
  later_asked_cents: number;
  later_cents: number;
  /** Che cosa resta fuori, o perché non ora. */
  note: string;
  /** Il budget è già approvato: non si propone altro. */
  decided: boolean;
  /** L'area che la paga: non è in gara per il fondo. Vuoto: è in gara. */
  paid_by: string;
  amount_source: "approved_budget" | "written_budget" | "estimate_high" | "none";
  cumulative_cents: number;
  inside: boolean;
  ranked: boolean;
  /** Proposta a zero: non riceve niente quest'anno. */
  not_now: boolean;
  /** Si propone qualcosa, ma meno della stima minima. */
  below_min: boolean;
} & EstimateBasis;

export type GroupTotal = {
  value: string | null;
  label: string;
  count: number;
  amount_cents: number;
  inside_count: number;
  over_count: number;
  without_estimate: number;
  subgroups: { value: string | null; label: string; count: number; amount_cents: number }[];
};

export type Census = {
  campaign: Campagna;
  envelope_cents: number | null;
  total_cents: number;
  /** Quanto chiedono tutte, prima delle proposte. */
  asked_cents: number;
  inside_cents: number;
  over_cents: number;
  remaining_cents: number | null;
  inside_count: number;
  over_count: number;
  not_now_count: number;
  without_estimate: number;
  unranked: number;
  items: InventoryEntry[];
  groups: GroupTotal[];
  deadlines: Scadenza[];
  overdue: Scadenza[];
};

export type Candidata = {
  id: string;
  key: string;
  title: string;
  state: string;
  campaign: string | null;
  group: string | null;
  group_label: string;
};

export type Baseline = {
  id: string;
  campaign_id: string;
  fiscal_year_id: string;
  taken_at: string;
  taken_by: string;
  envelope_cents: number | null;
  total_cents: number;
  inside_cents: number;
  note: string;
  items: number;
  inside_items: number;
  rows?: {
    element_id: string;
    /** Richiesta riservata per chi guarda: conta nei totali, chiave e titolo arrivano vuoti. */
    restricted?: boolean;
    rank: number;
    key: string;
    title: string;
    group_value: string | null;
    group_label: string;
    subgroup_value: string | null;
    subgroup_label: string;
    score: number | null;
    asked_cents: number;
    amount_cents: number;
    later_cents: number;
    note: string;
    amount_source: InventoryEntry["amount_source"];
    inside: boolean;
    state: string;
  }[];
};

export type Fascia = {
  id: string;
  title: string;
  fiscal_year: string;
  phase: CampaignStage | null;
  deadline: { phase_label: string; due_on: string; group_value: string | null; note: string } | null;
  group_field: string | null;
  group_value: string | null;
  group_label: string;
  /** Il periodo in cui si inviano le richieste, se la campagna lo limita. */
  submissions: { starts_on: string | null; ends_on: string | null; closed: boolean } | null;
};

export type GroupChoices = {
  groups: { value: string; label: string }[];
  subgroups: { value: string; label: string }[];
};

export type Esercizio = {
  id: string;
  name: string;
  start_date: string;
  end_date: string;
  envelope_cents: number | null;
  campaign_id: string | null;
};
export type RequestField = { key: string; name: string; data_type: string };

const base = "/demand/campaigns";

export const campagnaApi = {
  list: () => call<{ items: Campagna[] }>("GET", base),
  years: () => call<{ items: Esercizio[] }>("GET", `${base}/years`),
  fields: () => call<{ items: RequestField[] }>("GET", `${base}/fields`),
  create: (b: {
    fiscal_year_id: string;
    title: string;
    group_field?: string;
    subgroup_field?: string;
    note?: string;
  }) => call<Campagna>("POST", base, b),
  get: (id: string) => call<CampagnaPagina>("GET", `${base}/${q(id)}`),
  update: (
    id: string,
    b: {
      title?: string;
      group_field?: string;
      subgroup_field?: string;
      note?: string;
      phases?: StageInput[];
    } & Partial<CampaignRules>,
  ) => call<Campagna>("PATCH", `${base}/${q(id)}`, b),
  open: (id: string) => call<Campagna>("POST", `${base}/${q(id)}/open`),
  groups: (id: string) => call<GroupChoices>("GET", `${base}/${q(id)}/groups`),
  setDeadline: (
    id: string,
    b: {
      phase_key: string;
      group_value?: string | null;
      subgroup_value?: string | null;
      due_on: string;
      note?: string;
    },
  ) => call<Scadenza>("POST", `${base}/${q(id)}/deadlines`, b),
  deleteDeadline: (id: string, deadline: string) => call<void>("DELETE", `${base}/${q(id)}/deadlines/${q(deadline)}`),
  invite: (id: string, b: { member_id: string; group_value?: string | null }) =>
    call<Invitation>("POST", `${base}/${q(id)}/invites`, b),
  uninvite: (id: string, member: string) => call<void>("DELETE", `${base}/${q(id)}/invites/${q(member)}`),
  candidates: (id: string) => call<{ items: Candidata[] }>("GET", `${base}/${q(id)}/candidates`),
  addRequests: (id: string, b: { refs?: string[]; all?: boolean }) =>
    call<{ added: number }>("POST", `${base}/${q(id)}/candidates`, b),
  removeRequest: (id: string, ref: string) => call<void>("DELETE", `${base}/${q(id)}/requests/${q(ref)}`),
  census: (id: string) => call<Census>("GET", `${base}/${q(id)}/census`),
  /** I fondi per cui si può fare la gara. */
  funds: () => call<{ items: { id: string; name: string }[] }>("GET", `${base}/funds`),
  /** Quanto si propone di dare a una richiesta in gara, e perché meno di quanto chiede. */
  propose: (id: string, element: string, b: { amount_cents: number; later_cents: number; note: string }) =>
    call<Census>("PUT", `${base}/${q(id)}/proposals/${q(element)}`, b),
  workshop: (id: string, b: { meeting_id: string; group_value?: string | null; subgroup_value?: string | null }) =>
    call<{ added: string[]; already: string[] }>("POST", `${base}/${q(id)}/workshop`, b),
  close: (id: string, b: { note?: string; move_over_to?: string; approval?: CampaignApprovalInput }) =>
    call<{ campaign: Campagna; baseline: Baseline; moved: string[]; skipped: string[] }>(
      "POST",
      `${base}/${q(id)}/close`,
      b,
    ),
  reopen: (id: string, reason: string) => call<Campagna>("POST", `${base}/${q(id)}/reopen`, { reason }),
  approvalChoices: (id: string) => call<CampaignApprovalChoices>("GET", `${base}/${q(id)}/approval`),
  askApproval: (id: string, b: CampaignApprovalInput) => call<Campagna>("POST", `${base}/${q(id)}/approval`, b),
  ofStep: (stepId: string) => call<CampaignReview>("GET", `/approvals/steps/${q(stepId)}/campaign`),
  takeBaseline: (id: string, note?: string) =>
    call<Baseline>("POST", `${base}/${q(id)}/baseline`, { note: note ?? "" }),
  baselines: (id: string) => call<{ items: Baseline[] }>("GET", `${base}/${q(id)}/baselines`),
  baseline: (id: string, baseline: string) => call<Baseline>("GET", `${base}/${q(id)}/baselines/${q(baseline)}`),
  current: () => call<{ campaign: Fascia | null }>("GET", `${base}/current`),
};
