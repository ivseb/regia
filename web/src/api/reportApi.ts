// Avanzamento: status report, cruscotto di portafoglio, portale del richiedente.
import { ApiError, call, type Element, q } from "./";
import { tr } from "../i18n/core";
import type { FieldView } from "./fieldsApi";
import type { EntryView } from "./portalCatalogApi";

export type RAG = "green" | "amber" | "red";
// Etichette lette al momento dell'uso (getter): seguono la lingua corrente.
export const RAG_LABEL: Record<RAG, string> = {
  get green() {
    return tr("work.statusreports.ragGreen");
  },
  get amber() {
    return tr("work.statusreports.ragAmber");
  },
  get red() {
    return tr("work.statusreports.ragRed");
  },
};
export const DIMENSIONS: { key: "overall" | "schedule" | "cost" | "scope" | "risk"; label: string }[] = [
  {
    key: "overall",
    get label() {
      return tr("work.statusreports.dimOverall");
    },
  },
  {
    key: "schedule",
    get label() {
      return tr("work.statusreports.dimSchedule");
    },
  },
  {
    key: "cost",
    get label() {
      return tr("work.statusreports.dimCost");
    },
  },
  {
    key: "scope",
    get label() {
      return tr("work.statusreports.dimScope");
    },
  },
  {
    key: "risk",
    get label() {
      return tr("work.statusreports.dimRisk");
    },
  },
];

export type Sections = {
  summary: string;
  done: string;
  next: string;
  risks: string;
  decisions: string;
  notes: Record<string, string>;
};
export type TaskRef = { id?: string; key: string; application: string; team: string | null; end: string | null };
export type Snapshot = {
  as_of: string;
  phase: string;
  schedule: {
    start: string | null;
    end: string | null;
    desired_date: string | null;
    regulatory_deadline: string | null;
    tasks: number;
    tasks_done: number;
    tasks_scheduled: number;
    tasks_late: number;
    planned_pct: number | null;
    actual_pct: number | null;
    late: TaskRef[];
  };
  cost: {
    currency: string;
    approved_cents: number | null;
    actual_cents: number;
    committed_cents: number;
    forecast_cents: number | null;
    consumption_pct: number | null;
    cpi: number | null;
    spi: number | null;
    ev_as_of: string | null;
    /** Chi legge non vede il budget del progetto: gli importi sono tolti. */
    hidden?: boolean;
  };
  reviews_late: { key: string; title: string; team: string; due: string; late_days: number; mandatory: boolean }[];
  impacts_blocked: { key: string; application: string; reason: string }[];
  suggested: { overall: RAG; schedule: RAG; cost: RAG; scope: RAG; risk: RAG; reasons: Record<string, string[]> };
  /** I numeri del progetto, solo nei report del progetto (passo 5). */
  project?: ProjectData;
};

/** Voce del progetto citata nel report (senza titolo per chi non la legge). */
export type ProjRef = {
  id: string;
  key: string;
  title: string;
  kind: string;
  date: string | null;
  days_late: number;
  restricted?: boolean;
};
export type ProjectData = {
  signal: "green" | "amber" | "red" | "none";
  reasons: string[];
  progress: number;
  work_packages: number;
  work_packages_done: number;
  milestones: number;
  milestones_done: number;
  baseline: number | null;
  baseline_end: string | null;
  variance_days: number | null;
  variance_pct: number | null;
  budget_variance_pct: number | null;
  tolerance_days: number;
  tolerance_budget_pct: number;
  target: string | null;
  target_kind: string;
  margin_days: number | null;
  next_milestone: ProjRef | null;
  late: ProjRef[];
  over_tolerance: ProjRef[];
  scope_added: ProjRef[];
  scope_removed: ProjRef[];
  blocked: number;
  claims_pending: number;
  conflicts: number;
  open_change_requests: number;
  risks: ProjRef[];
  missing_roles: string[];
};

export type StatusReport = {
  id: string;
  element_id: string;
  element_key: string;
  element_title: string;
  period_start: string | null;
  period_end: string;
  status: "draft" | "submitted";
  overall: RAG;
  schedule: RAG;
  cost: RAG;
  scope: RAG;
  risk: RAG;
  sections: Sections;
  data: Snapshot;
  author_id: string | null;
  author: string | null;
  submitted_at: string | null;
  acknowledged_by: string | null;
  acknowledged_by_name: string | null;
  acknowledged_at: string | null;
  version: number;
  created_at: string;
  updated_at: string;
  prev_id: string | null;
  can_edit: boolean;
  can_acknowledge: boolean;
};

export type Frequency = "weekly" | "biweekly" | "monthly" | "off";
export const FREQUENCIES: Record<Frequency, string> = {
  get weekly() {
    return tr("work.statusreports.freqWeekly");
  },
  get biweekly() {
    return tr("work.statusreports.freqBiweekly");
  },
  get monthly() {
    return tr("work.statusreports.freqMonthly");
  },
  get off() {
    return tr("work.statusreports.freqOff");
  },
};

export type ReportSchedule = {
  frequency: Frequency | null;
  effective_frequency: Frequency;
  next_due: string | null;
  overdue: boolean;
  expected: boolean;
  last_overall: RAG | null;
  last_period_end: string | null;
  tenant_frequency: Frequency;
  reminder_days: number;
  expected_in_phases: string[];
};
/** La richiesta è confluita in un progetto (progetti, passo 6): l'ultimo report inviato del progetto.
 * restricted: l'attore non legge il progetto (niente chiave, titolo né report). */
export type ProjectLink = {
  id?: string;
  key?: string;
  title?: string;
  restricted?: boolean;
  latest: StatusReport | null;
  submitted: number;
};
export type ReportList = {
  items: StatusReport[];
  schedule: ReportSchedule;
  can_edit: boolean;
  project?: ProjectLink;
  /** I PM (o i demand manager) a cui va «Chiedi un aggiornamento»; chi guarda può chiederlo. */
  managers?: string[];
  can_ask_update?: boolean;
};
export type Change = { field: string; label: string; from: unknown; to: unknown; trend: "better" | "worse" | "same" };
export type Comparison = { from: StatusReport; to: StatusReport; changes: Change[] };
export type ReportInput = Partial<Pick<StatusReport, "overall" | "schedule" | "cost" | "scope" | "risk">> & {
  version: number;
  period_start?: string;
  period_end?: string;
  sections?: Sections;
};
export type Indicator = { label: string; query: string };
export type ReportSettings = {
  frequency: Frequency;
  reminder_days: number;
  phases: string[];
  regulatory: Indicator[];
  updated_at: string | null;
  can_edit: boolean;
};

// Cruscotto
export type Num = { count: number; query: string };
export type PhaseStat = Num & {
  name: string;
  category: string;
  off_path: boolean;
  avg_days: number | null;
  median: number | null;
  p90: number | null;
  reentries: number;
  stays: number;
  wait_days: number | null;
};
export type Slice = Num & { key: string; label: string };
export type Dashboard = {
  as_of: string;
  filter: { unit: string; driver: string; from: string; to: string };
  base_query: string;
  total: Num;
  open: Num;
  phases: PhaseStat[];
  late_desired: Num;
  late_deadline: Num;
  deadline_soon: Num;
  mandatory: Num;
  regulatory: (Num & { label: string; more: boolean })[];
  finance: {
    currency: string;
    approved_cents: number;
    actual_cents: number;
    committed_cents: number;
    consumption_pct: number | null;
    budget_query: string;
    cost_query: string;
    with_budget: number;
    with_costs: number;
    can_see_details: boolean;
    by_request?: {
      key: string;
      title: string;
      approved_cents: number;
      actual_cents: number;
      committed_cents: number;
      consumption_pct: number | null;
    }[];
    by_category?: { category: string; nature: string; actual_cents: number; committed_cents: number }[];
  };
  reviews_late: (Num & { team: string })[];
  reviews_late_total: Num;
  team_load: {
    team: string;
    capacity_days: number;
    load_days: number;
    peak_pct: number;
    over_weeks: number;
    weeks: number[];
    query: string;
  }[];
  load_from: string;
  load_to: string;
  by_driver: Slice[];
  by_unit: Slice[];
  rag: {
    green: Num;
    amber: Num;
    red: Num;
    overdue: Num;
    items: {
      key: string;
      title: string;
      overall: RAG;
      schedule: RAG;
      cost: RAG;
      scope: RAG;
      risk: RAG;
      period_end: string;
      overdue: boolean;
    }[];
  };
  units: Slice[];
};
export type PanelPref = { key: string; label: string; visible: boolean };
export type DashFilter = { unit?: string; driver?: string; from?: string; to?: string };

// Portale
export type NamedField = { key: string; name: string };
export type PortalTypeView = {
  type: string;
  label: string;
  description: string;
  fields: FieldView[];
  standard: NamedField[];
};
/** Un allegato caricato nel modulo del portale (diventa allegato della richiesta all'invio). */
export type PortalDraftFile = { id: string; name: string; mime_type: string; size_bytes: number; created_at: string };
export type PortalDraft = {
  id: string;
  entry: string;
  type: string;
  title: string;
  data: Record<string, unknown>;
  step: number;
  files?: PortalDraftFile[];
  created_at: string;
  updated_at: string;
};
export type MyRequest = {
  id: string;
  key: string;
  title: string;
  type_name: string;
  phase: string;
  category: string;
  text: string;
  step: number;
  steps: number;
  comments: number;
  /** Rimandata al richiedente: la home la mette in evidenza («Tornata da te»). */
  returned?: boolean;
  /** Chi la segue ha fatto una domanda senza risposta. */
  asked?: boolean;
  /** Il ruolo di chi guarda quando non l'ha aperta lui (sponsor, referente di business). */
  role?: string;
  created_at: string;
  updated_at: string;
};
export type Portal = {
  welcome: string;
  types: PortalTypeView[];
  entries: EntryView[];
  units: NamedField[];
  my_unit: string;
  drafts: PortalDraft[];
  requests: MyRequest[];
};
export type SimilarRequest = { key: string; title: string; phase: string; mine: boolean };
export type CloseAsk = {
  id: string;
  at: string;
  by: string;
  reason: string;
  answer?: "closed" | "declined";
  answered_by?: string;
  answered_at?: string;
  answer_note?: string;
};
export type PortalWithdraw = {
  mode: "now" | "ask";
  to?: string;
  comment_required?: boolean;
  decider: string;
  pending?: CloseAsk;
  last?: CloseAsk;
};
export type Clarification = {
  id: string;
  kind: "ask" | "return";
  question: string;
  asked_by: string;
  asked_at: string;
  answer?: string;
  answered_by?: string;
  answered_at?: string;
};
export type ClarifyView = { items: Clarification[]; can_ask: boolean; to: string[] };
export type Contact = { name: string; email?: string };
export type DocAsk = {
  name: string;
  project: string;
  phase?: string;
  status: "pending" | "delivered" | "accepted";
  author: boolean;
  approver: boolean;
  page_key?: string;
  page_state?: string;
  page_category?: string;
};
export type CampaignResult = {
  campaign: string;
  won: boolean;
  amount_cents: number;
  later_cents: number;
  asked_cents: number;
  note?: string;
  /** La campagna si approva tutta insieme: la decisione manca ancora, o c'è già e non servono altre firme. */
  waits?: boolean;
  approved?: boolean;
};
export type PortalRequest = {
  id: string;
  key: string;
  title: string;
  description: string;
  type_name: string;
  phase: string;
  category: string;
  text: string;
  path: { name: string; state: "done" | "current" | "stopped" | "todo"; at?: string }[];
  /** Come è finita una richiesta chiusa o respinta: fase, data, chi, motivo. */
  outcome?: { from: string; at: string; by?: string; comment?: string };
  /** Che cosa le ha dato la campagna chiusa in cui era. */
  campaign?: CampaignResult;
  /** Cosa è stato consegnato: progetto, rilascio e data in produzione. */
  delivered?: { project?: { key: string; title: string }; release?: string; released_at?: string };
  /** Il progetto nato dalla richiesta, col suo avanzamento. */
  project?: import("../pages/portal/portalProject").PortalProject;
  /** Un'altra richiesta della persona la riprende. */
  continues_in?: { key: string; title: string };
  next_step: string;
  /** Che cosa serve da chi guarda nel passo che viene. */
  next_ask: string;
  followed_by: { role: string; name: string; contacts: Contact[]; group?: boolean }[];
  /** «Sollecita»: a chi andrebbe l'avviso e quando l'ultimo (al massimo uno al giorno); assente se non c'è nessuno. */
  nudge?: { to: string[]; last?: string };
  /** I documenti del progetto collegato che la persona scrive o approva. */
  asks: DocAsk[];
  clarifications: Clarification[];
  can_answer: boolean;
  my_role?: string;
  data: { label: string; value: string }[];
  actions: { to: string; label: string; comment_required: boolean; blocked?: string; missing?: string[] }[];
  /** «Non mi serve più»: ritira subito (mode now) o chiede di chiuderla a chi la segue (mode ask). */
  withdraw?: PortalWithdraw;
  /** L'ultimo passaggio di fase con il commento di chi l'ha fatto (back: tornata in bozza; outcome: respinta, sospesa…). */
  returned?: { kind: "back" | "outcome"; from: string; to: string; by: string; at: string; comment: string };
  /** In bozza: la richiesta nel formato del modulo del portale, da modificare. */
  edit?: {
    entry: string;
    title: string;
    data: Record<string, unknown>;
    version: number;
    sponsor_name?: string;
    sent?: boolean;
  };
  /** Manca lo sponsor: chi lo indicherà. */
  sponsor_note?: string;
  created_at: string;
  updated_at: string;
};
export type PortalType = { type: string; label: string; description: string; fields: string[]; standard: string[] };
export type PortalSettings = {
  welcome: string;
  types: PortalType[];
  phase_texts: Record<string, string>;
  available?: { key: string; name: string; fields: NamedField[] }[];
  standard_fields?: NamedField[];
  phases?: { name: string; description: string; default: string }[];
  updated_at: string | null;
  can_edit: boolean;
};

/**
 * Status report di un elemento: la richiesta (scheda «Stato», sotto la domanda) oppure il progetto
 * (sotto il modulo dei progetti). Le operazioni sono le stesse, cambiano gli indirizzi.
 */
export type ReportKind = "request" | "project";
export function reportsOf(kind: ReportKind) {
  const base = kind === "project" ? "/projects" : "/demand/requests";
  const one = kind === "project" ? "/project-reports" : "/status-reports";
  return {
    list: (ref: string) => call<ReportList>("GET", `${base}/${q(ref)}/status-reports`),
    create: (ref: string, period_end?: string) =>
      call<StatusReport>("POST", `${base}/${q(ref)}/status-reports`, { period_end: period_end ?? "" }),
    schedule: (ref: string, frequency: string, next_due?: string) =>
      call<ReportList>("PUT", `${base}/${q(ref)}/status-reports/schedule`, {
        frequency,
        ...(next_due !== undefined ? { next_due } : {}),
      }),
    /** «Chiedi un aggiornamento a <PM>»: avviso al PM con la nota facoltativa. */
    askUpdate: (ref: string, note: string) =>
      call<{ to: string[] }>("POST", `${base}/${q(ref)}/status-reports/ask-update`, { note }),
    get: (id: string) => call<StatusReport>("GET", `${one}/${id}`),
    update: (id: string, input: ReportInput) => call<StatusReport>("PATCH", `${one}/${id}`, input),
    remove: (id: string) => call<void>("DELETE", `${one}/${id}`),
    refresh: (id: string) => call<StatusReport>("POST", `${one}/${id}/refresh`),
    submit: (id: string) => call<StatusReport>("POST", `${one}/${id}/submit`),
    acknowledge: (id: string) => call<StatusReport>("POST", `${one}/${id}/acknowledge`),
    compare: (id: string, other?: string) =>
      call<Comparison>("GET", `${one}/${id}/compare${other ? `?with=${other}` : ""}`),
    markdownUrl: (id: string) => `/api/v1${one}/${id}/export.md`,
  };
}
export type ReportCalls = ReturnType<typeof reportsOf>;

export const reportApi = {
  ...reportsOf("request"),
  settings: () => call<ReportSettings>("GET", "/report/settings"),
  saveSettings: (s: Partial<Pick<ReportSettings, "frequency" | "reminder_days" | "phases" | "regulatory">>) =>
    call<ReportSettings>("PUT", "/report/settings", s),

  dashboard: (f: DashFilter) => {
    const p = new URLSearchParams();
    for (const [k, v] of Object.entries(f)) if (v) p.set(k, v);
    const s = p.toString();
    return call<Dashboard>("GET", `/dashboard/portfolio${s ? `?${s}` : ""}`);
  },
  layout: () => call<{ panels: PanelPref[] }>("GET", "/dashboard/portfolio/layout"),
  saveLayout: (panels: PanelPref[]) => call<{ panels: PanelPref[] }>("PUT", "/dashboard/portfolio/layout", { panels }),

  portal: () => call<Portal>("GET", "/portal"),
  similar: (text: string) =>
    call<{ items: SimilarRequest[]; others: boolean }>("GET", `/portal/similar?q=${encodeURIComponent(text)}`),
  askClose: (ref: string, reason: string) => call<CloseAsk>("POST", `/portal/requests/${q(ref)}/close-ask`, { reason }),
  nudge: (ref: string, note: string) => call<{ to: string[] }>("POST", `/portal/requests/${q(ref)}/nudge`, { note }),
  clarifications: (ref: string) => call<ClarifyView>("GET", `/portal/requests/${q(ref)}/clarifications`),
  askClarification: (ref: string, question: string) =>
    call<Clarification>("POST", `/portal/requests/${q(ref)}/clarifications`, { question }),
  answerClarification: (id: string, answer: string) =>
    call<Clarification>("POST", `/portal/clarifications/${q(id)}/answer`, { answer }),
  answerReturn: (ref: string, answer: string) =>
    call<Clarification>("POST", `/portal/requests/${q(ref)}/return-answer`, { answer }),
  answerClose: (id: string, answer: "close" | "decline", note: string) =>
    call<{ ok: boolean }>("POST", `/portal/closures/${q(id)}/answer`, { answer, note }),
  portalRequest: (ref: string) => call<PortalRequest>("GET", `/portal/requests/${q(ref)}`),
  saveDraft: (
    id: string | null,
    d: { entry: string; type: string; title: string; data: Record<string, unknown>; step: number },
  ) => (id ? call<PortalDraft>("PUT", `/portal/drafts/${id}`, d) : call<PortalDraft>("POST", "/portal/drafts", d)),
  deleteDraft: (id: string) => call<void>("DELETE", `/portal/drafts/${id}`),
  uploadDraftFile: (draftId: string, file: File) =>
    new Promise<PortalDraftFile>((resolve, reject) => {
      const form = new FormData();
      form.append("file", file, file.name);
      const xhr = new XMLHttpRequest();
      xhr.open("POST", `/api/v1/portal/drafts/${draftId}/files`);
      xhr.withCredentials = true;
      xhr.onload = () => {
        let data: Record<string, unknown> = {};
        try {
          data = JSON.parse(xhr.responseText);
        } catch {
          /* risposta non JSON */
        }
        if (xhr.status >= 200 && xhr.status < 300) resolve(data as unknown as PortalDraftFile);
        else reject(new ApiError(xhr.status, String(data.code ?? "unknown"), String(data.detail ?? xhr.statusText)));
      };
      xhr.onerror = () => reject(new ApiError(0, "network", "Errore di rete durante il caricamento: riprova."));
      xhr.send(form);
    }),
  deleteDraftFile: (draftId: string, fileId: string) =>
    call<void>("DELETE", `/portal/drafts/${draftId}/files/${fileId}`),
  submitDraft: (id: string) => call<Element>("POST", `/portal/drafts/${id}/submit`),
  /** Salva le modifiche del richiedente alla sua richiesta in bozza (il modulo del portale già compilato). */
  updatePortalRequest: (ref: string, d: { title: string; data: Record<string, unknown>; version: number }) =>
    call<Element>("PUT", `/portal/requests/${q(ref)}`, d),
  /** Persone che possono fare da sponsor, cercate per nome. */
  portalPeople: (text: string) =>
    call<{ items: { key: string; name: string }[] }>("GET", `/portal/people?q=${encodeURIComponent(text)}`),
  portalSettings: () => call<PortalSettings>("GET", "/portal/settings"),
  savePortalSettings: (s: Partial<Pick<PortalSettings, "welcome" | "types" | "phase_texts">>) =>
    call<PortalSettings>("PUT", "/portal/settings", s),
};
