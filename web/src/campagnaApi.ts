// Campagna di demand per esercizio (ondata 5, C11). Server: internal/api/demand_campaign.go e
// internal/modules/demand/campaign*.go.
import { call } from "./api";

const q = encodeURIComponent;

export type CampagnaStato = "draft" | "open" | "closed";

export type CampagnaFase = {
  key: string;
  ordinal: number;
  label: string;
  starts_on: string | null;
  ends_on: string | null;
  /** Oggi cade nelle date della fase (calcolata dal server). */
  current: boolean;
};

export type FaseInput = { key: string; label: string; starts_on: string | null; ends_on: string | null };

export type Campagna = {
  id: string;
  fiscal_year_id: string;
  fiscal_year: string;
  title: string;
  status: CampagnaStato;
  group_field: string | null;
  subgroup_field: string | null;
  opened_at: string | null;
  closed_at: string | null;
  baseline_id: string | null;
  note: string;
  /** Il plafond dell'esercizio (non si copia). */
  envelope_cents: number | null;
  phases: CampagnaFase[];
  current_phase: CampagnaFase | null;
  requests: number;
  /** Quanto pesano le richieste vive (budget approvato, altrimenti stima massima). */
  committed_cents: number;
  invites: number;
  can_manage: boolean;
  created_at: string;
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
export type CampagnaPagina = Omit<Campagna, "invites"> & { invites: Invito[]; deadlines: Scadenza[] };

export type Invito = {
  member_id: string;
  name: string;
  group_value: string | null;
  group_label: string;
  invited_at: string;
  reminded_at: string | null;
};

export type VoceCensimento = {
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
  amount_cents: number;
  amount_source: "approved_budget" | "estimate_high" | "none";
  cumulative_cents: number;
  inside: boolean;
  ranked: boolean;
};

export type TotaleGruppo = {
  value: string | null;
  label: string;
  count: number;
  amount_cents: number;
  inside_count: number;
  over_count: number;
  without_estimate: number;
  subgroups: { value: string | null; label: string; count: number; amount_cents: number }[];
};

export type Censimento = {
  campaign: Campagna;
  envelope_cents: number | null;
  total_cents: number;
  inside_cents: number;
  over_cents: number;
  remaining_cents: number | null;
  inside_count: number;
  over_count: number;
  without_estimate: number;
  unranked: number;
  items: VoceCensimento[];
  groups: TotaleGruppo[];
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
    amount_cents: number;
    amount_source: VoceCensimento["amount_source"];
    inside: boolean;
    state: string;
  }[];
};

export type Fascia = {
  id: string;
  title: string;
  fiscal_year: string;
  phase: CampagnaFase | null;
  deadline: { phase_label: string; due_on: string; group_value: string | null; note: string } | null;
  group_field: string | null;
  group_value: string | null;
  group_label: string;
};

export type ScelteGruppo = {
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
export type CampoRichiesta = { key: string; name: string; data_type: string };

const base = "/demand/campaigns";

export const campagnaApi = {
  list: () => call<{ items: Campagna[] }>("GET", base),
  years: () => call<{ items: Esercizio[] }>("GET", `${base}/years`),
  fields: () => call<{ items: CampoRichiesta[] }>("GET", `${base}/fields`),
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
    b: { title?: string; group_field?: string; subgroup_field?: string; note?: string; phases?: FaseInput[] },
  ) => call<Campagna>("PATCH", `${base}/${q(id)}`, b),
  open: (id: string) => call<Campagna>("POST", `${base}/${q(id)}/open`),
  groups: (id: string) => call<ScelteGruppo>("GET", `${base}/${q(id)}/groups`),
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
    call<Invito>("POST", `${base}/${q(id)}/invites`, b),
  uninvite: (id: string, member: string) => call<void>("DELETE", `${base}/${q(id)}/invites/${q(member)}`),
  candidates: (id: string) => call<{ items: Candidata[] }>("GET", `${base}/${q(id)}/candidates`),
  addRequests: (id: string, b: { refs?: string[]; all?: boolean }) =>
    call<{ added: number }>("POST", `${base}/${q(id)}/candidates`, b),
  removeRequest: (id: string, ref: string) => call<void>("DELETE", `${base}/${q(id)}/requests/${q(ref)}`),
  census: (id: string) => call<Censimento>("GET", `${base}/${q(id)}/census`),
  workshop: (id: string, b: { meeting_id: string; group_value?: string | null; subgroup_value?: string | null }) =>
    call<{ added: string[]; already: string[] }>("POST", `${base}/${q(id)}/workshop`, b),
  close: (id: string, b: { note?: string; move_over_to?: string }) =>
    call<{ campaign: Campagna; baseline: Baseline; moved: string[]; skipped: string[] }>(
      "POST",
      `${base}/${q(id)}/close`,
      b,
    ),
  takeBaseline: (id: string, note?: string) =>
    call<Baseline>("POST", `${base}/${q(id)}/baseline`, { note: note ?? "" }),
  baselines: (id: string) => call<{ items: Baseline[] }>("GET", `${base}/${q(id)}/baselines`),
  baseline: (id: string, baseline: string) => call<Baseline>("GET", `${base}/${q(id)}/baselines/${q(baseline)}`),
  current: () => call<{ campaign: Fascia | null }>("GET", `${base}/current`),
};
