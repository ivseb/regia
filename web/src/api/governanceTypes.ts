/** Assente adesso: fino a quando e chi lo sostituisce nelle approvazioni (non presiede e non vota per lui). */
export type BodyAway = { until: string; substitute: string };
export type BodyMember = { member_id: string; name: string; voting: boolean; away?: BodyAway };
export type CalendarBy = "members" | "officers";
export type GovBody = {
  id: string;
  name: string;
  kind: string;
  kind_name: string;
  description: string;
  chair_id: string | null;
  chair: string | null;
  chair_away?: BodyAway;
  secretary_id: string | null;
  secretary: string | null;
  secretary_away?: BodyAway;
  quorum: number | null;
  quorum_required: number;
  /** I votanti attivi sono meno del quorum (per esempio dopo una sospensione). */
  quorum_unreachable?: boolean;
  active_voting?: number;
  /** La persona può modificare l'organo (portfolio.admin o responsabile dell'organo). */
  can_edit?: boolean;
  approval_limit_cents: number | null;
  // Si può decidere dall'elenco senza aprire la richiesta.
  inline_decision: boolean;
  /** Ordine del giorno composto da Regia e quanti elementi a campione a ogni seduta. */
  auto_agenda?: boolean;
  sample_size?: number;
  /** Le decisioni prese fuori seduta tornano in seduta per la ratifica. */
  ratify_offsession?: boolean;
  /** Agenda prenotabile: pubblica finestre che si prenotano (agendaApi.ts). */
  bookable?: boolean;
  slot_minutes?: number;
  outcome_days?: number;
  /** Chi gestisce il calendario delle sedute: tutti i membri o solo presidente e segretario. */
  calendar_by?: CalendarBy;
  archived: boolean;
  members: BodyMember[];
  groups: { group_id: string; name: string; voting: boolean; members: number }[];
  effective: { member_id: string; name: string; voting: boolean; via_group: string | null; away?: BodyAway }[];
  pending: number;
  next_meeting: string | null;
  can_manage: boolean;
  /** Chi guarda crea, sposta e annulla le sedute (bodyCalendarApi.ts). */
  can_schedule?: boolean;
};
export type BodyMerge = {
  from: string;
  into: string;
  members: number;
  groups: number;
  meetings: number;
  bookings: number;
  proposals: number;
  open_steps: number;
  rules: number;
  owners: number;
  secretary: boolean;
  chair_instead?: string;
  applied: boolean;
};
export type BodyUse = {
  policy_id: string;
  name: string;
  type: string;
  stage: string;
  area: string;
  by_kind: boolean;
  ambiguous: boolean;
};
export type BodyUsage = {
  policies: BodyUse[];
  open_steps: number;
  /** Sedute future non ancora tenute, con la data della prima. */
  upcoming_meetings: number;
  next_meeting: string | null;
};
export type BodyInput = {
  name: string;
  kind: string;
  description?: string;
  chair_id: string;
  secretary_id?: string;
  quorum?: number | null;
  inline_decision?: boolean;
  /** Ordine del giorno composto da Regia e campione a ogni seduta (cab/). */
  auto_agenda?: boolean;
  sample_size?: number;
  ratify_offsession?: boolean;
  /** Agenda prenotabile: se l'organo pubblica finestre, quanto dura lo spazio di un'iniziativa e i giorni per l'esito. */
  bookable?: boolean;
  slot_minutes?: number;
  outcome_days?: number;
  calendar_by?: CalendarBy;
  approval_limit_cents?: number | null;
  archived?: boolean;
  members: { member_id: string; voting?: boolean }[];
  groups?: { group_id: string; voting?: boolean }[];
};
export type MeetingStatus = "planned" | "convened" | "held" | "minuted" | "cancelled";
export type MeetingSummary = {
  id: string;
  body_id: string;
  body: string;
  body_kind: string;
  title: string;
  scheduled_at: string;
  location: string;
  link: string;
  status: MeetingStatus;
  items: number;
  decided: number;
  /** Durata, posti prenotabili con quelli presi e la serie di cui la seduta fa parte (vuota se è singola). */
  duration_minutes: number | null;
  capacity: number | null;
  booked: number;
  series_id: string;
};
export type AgendaItem = {
  ordinal: number;
  element_id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  is_mandatory: boolean;
  amount_cents: number | null;
  score: number | null;
  proposed: boolean;
  step_active: boolean;
  outcome: string | null;
  note: string | null;
  conditions: string | null;
  decided_by: string | null;
  decided_at: string | null;
  /** Che cosa si chiede di decidere (dalla proposta) e la descrizione breve della richiesta. */
  ask?: string;
  summary?: string;
};
export type CommitteeProposals = {
  can_propose: boolean;
  bodies: {
    id: string;
    name: string;
    decider: string;
    decider_role: "secretary" | "chair";
    next_meeting_id: string | null;
    next_meeting_at: string | null;
  }[];
  proposals: {
    id: string;
    body_id: string;
    body: string;
    ask: string;
    status: "open" | "added" | "declined" | "withdrawn";
    /** Chi l'ha fatta (o chi amministra) la può ritirare finché è in attesa. */
    can_withdraw?: boolean;
    proposed_by: string;
    created_at: string;
    decider: string;
    decider_role: "secretary" | "chair";
    meeting_id: string | null;
    meeting_at: string | null;
    resolved_by: string;
    resolved_at: string | null;
    resolved_note: string;
  }[];
};
export type MeetingProposal = {
  element_id: string;
  key: string;
  title: string;
  state: string;
  is_mandatory: boolean;
  amount_cents: number | null;
  score: number | null;
  requested_at: string;
  /** Qualsiasi elemento con un passo dell'organo: il tipo e i suoi campi compilati. */
  type?: string;
  type_name?: string;
  fields?: { key: string; name: string; value: string }[];
};
export type MeetingDetail = Omit<MeetingSummary, "items" | "decided"> & {
  convened_at: string | null;
  held_at: string | null;
  chair_id: string | null;
  chair: string | null;
  secretary_id: string | null;
  secretary: string | null;
  items: AgendaItem[];
  proposals: MeetingProposal[];
  /** Quante persone sono state avvisate dall'ultimo punto aggiunto. */
  notified?: number;
  attendance: { member_id: string; name: string; voting: boolean; present: boolean }[];
  quorum: { required: number; present: number; voting: number; reached: boolean; unreachable?: boolean };
  minutes: string | null;
  minutes_draft: string;
  minutes_approved_at: string | null;
  minutes_approved_by: string | null;
  minutes_hash: string | null;
  /** A quando risalgono le decisioni del testo salvato, e il momento della bozza generata adesso. */
  minutes_based_at: string | null;
  minutes_draft_at: string;
  can_manage: boolean;
  can_decide: boolean;
  can_approve: boolean;
};
export type MeetingInput = {
  body_id: string;
  title?: string;
  scheduled_at: string;
  location?: string;
  link?: string;
  propose?: boolean;
  duration_minutes?: number;
};
