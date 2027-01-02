// API dei rischi ICT, dei fornitori e del registro delle informazioni, degli incidenti con le
// notifiche normative (piano, passo 20). Modulo a parte, caricato con le pagine di Governo →
// Rischi e incidenti, così il bundle iniziale non cresce.
import { scopeHeader } from "../lib/scopeContext";
import { call, type Element, q, queryString } from "./";
import { tr } from "../i18n/core";

export type Tone = "ok" | "neutral" | "accent" | "danger";
export type Level = { value: number; name: string; description?: string };
export type Band = { key: string; name: string; min: number; max: number; tone: Tone };
export type Matrix = {
  id?: string;
  key: string;
  name: string;
  description?: string;
  default: boolean;
  appetite_score: number | null;
  likelihood: Level[];
  impact: Level[];
  bands: Band[];
};

export type Score = {
  likelihood: number;
  likelihood_name: string;
  impact: number;
  impact_name: string;
  score: number;
  band: string;
  band_name: string;
  tone: Tone;
  over_appetite: boolean;
};

export type Ref = {
  id: string;
  key: string;
  title: string;
  type: string;
  type_name: string;
  state: string;
  state_category: string;
  critical?: boolean;
};

export type RiskItem = {
  matrix_id?: string;
  id: string;
  key: string;
  title: string;
  phase: string;
  phase_category: string;
  category: string;
  inherent: Score | null;
  residual: Score | null;
  treatment: string;
  treatment_name: string;
  treatment_due: string | null;
  review_due: string | null;
  acceptance: string;
  acceptance_name: string;
  owner: string | null;
  targets: string[];
  controls: number;
  overdue: boolean;
};
/** partial: chi guarda non legge il registro (risk.read) e vede solo i rischi in cui è coinvolto. */
export type RiskRegister = {
  items: RiskItem[];
  phases: string[];
  categories: string[];
  matrix: Matrix | null;
  /** Le fasce fra cui filtrare, di tutte le matrici usate dai rischi del registro. */
  bands: Matrix["bands"];
  can_create: boolean;
  partial?: boolean;
};
export type RiskFilter = {
  q?: string;
  stage?: string;
  level?: string;
  treatment?: string;
  category?: string;
  over_threshold?: boolean;
};

export type RiskView = {
  element: Element;
  key: string;
  matrix: Matrix;
  category: string;
  inherent: Score | null;
  residual: Score | null;
  treatment: string | null;
  treatment_name: string;
  treatment_plan: string;
  treatment_due: string | null;
  review_due: string | null;
  acceptance: string;
  route?: import("./projectsApi").DecisionRoute;
  acceptance_name: string;
  accepted_at: string | null;
  accepted_until: string | null;
  owner_id: string | null;
  owner: string | null;
  targets: Ref[];
  controls: Ref[];
  incidents: Ref[];
  can: { edit: boolean; treat: boolean; request_acceptance: boolean };
};
export type RiskInput = Partial<{
  /** Solo alla creazione. */
  unit_id: string;
  title: string;
  description: string;
  category: string;
  matrix: string;
  inherent_likelihood: number;
  inherent_impact: number;
  residual_likelihood: number;
  residual_impact: number;
  treatment: string;
  treatment_plan: string;
  treatment_due: string;
  review_due: string;
  owner_id: string;
  targets: string[];
}>;

export type Cell = {
  likelihood: number;
  impact: number;
  score: number;
  band: string;
  tone: Tone;
  count: number;
  keys: string[];
};
export type Heatmap = { matrix: Matrix; inherent: Cell[]; residual: Cell[] };

export type Provider = {
  id: string;
  key: string;
  name: string;
  phase: string;
  legal_name: string;
  lei: string | null;
  country: string | null;
  provider_type: string | null;
  is_intragroup: boolean;
  substitutability: string | null;
  substitutability_name: string;
  critical: boolean;
  critical_reason: string;
  critical_applications: number;
  contracts: number;
  next_contract_end: string | null;
  applications: string[];
};
export type Subcontractor = { name: string; country?: string; service?: string; lei?: string };
export type Contract = {
  id: string;
  provider_id: string;
  provider_key: string;
  provider: string;
  reference: string;
  service_type: string;
  services: string;
  functions: string;
  supports_critical_function: boolean;
  criticality: string | null;
  criticality_name: string;
  start_date: string | null;
  end_date: string | null;
  notice_days: number | null;
  annual_cost_cents: number | null;
  currency: string | null;
  data_locations: string[];
  processing_locations: string[];
  subcontractors: Subcontractor[];
  exit_strategy: string;
  exit_tested_on: string | null;
  governing_law: string | null;
  auto_renewal: boolean;
  /** Impegno contrattuale di ripristino (continuità operativa), in minuti. */
  rto_minutes: number | null;
  rpo_minutes: number | null;
  applications: Ref[];
  /** Entità del registro che usano il contratto (registro delle informazioni DORA). */
  entities: EntityRef[];
  days_to_end: number | null;
  expiring: boolean;
  expired: boolean;
};
export type ContractInput = Partial<
  Omit<
    Contract,
    | "id"
    | "provider_id"
    | "provider_key"
    | "provider"
    | "applications"
    | "entities"
    | "days_to_end"
    | "expiring"
    | "expired"
    | "criticality_name"
  >
> & {
  applications?: string[];
  /** Id o LEI delle entità che usano il contratto (sostituisce l'elenco). */
  entities?: string[];
  /** I numeri da svuotare, per nome: un numero che manca resta com'è. */
  clear?: ("notice_days" | "annual_cost_cents")[];
};

/** Entità del registro delle informazioni DORA (chi lo tiene e le entità del gruppo nel perimetro). */
export type EntityRef = { id: string; lei: string; name: string };
export type EntityContract = { id: string; reference: string; provider_key: string; provider: string };
export type Entity = {
  id: string;
  lei: string;
  name: string;
  country: string | null;
  entity_type: string;
  competent_authority: string;
  is_register_holder: boolean;
  parent_lei: string | null;
  parent_name: string;
  included_on: string | null;
  excluded_on: string | null;
  notes: string;
  in_scope: boolean;
  contracts: EntityContract[];
};
export type EntityInput = Partial<
  Omit<Entity, "id" | "in_scope" | "contracts" | "country" | "parent_lei" | "included_on" | "excluded_on">
> & {
  country?: string;
  parent_lei?: string;
  included_on?: string;
  excluded_on?: string;
};

/** Modello di una notifica (DORA, NIS2, volontarie) precompilato con i dati dell'incidente. */
export type NoticeTemplate = {
  key: string;
  name: string;
  recipient: string;
  voluntary: boolean;
  sections: Record<string, string>;
  sources: string[];
  note: string;
};
export type NoticeField = {
  num: string;
  name: string;
  section: number;
  when?: string;
  hint?: string;
  value: string;
  status: "compilato" | "da_verificare" | "mancante";
  source?: string;
};
export type NoticePrefill = {
  notification: Notification;
  template: NoticeTemplate;
  reference: string;
  fields: NoticeField[];
  missing: number;
  markdown: string;
};
/** Notifica volontaria proposta per l'incidente. */
export type VoluntaryOption = {
  key: "dora_voluntary" | "nis2_voluntary";
  regime: "dora" | "nis2";
  name: string;
  reference: string;
  available: boolean;
  reason?: "mandatory" | "regime_inactive" | "exists";
  notification_id?: string;
};
export type ProviderView = Provider & {
  element: Element;
  owner_id: string | null;
  owner: string | null;
  application_refs: Ref[];
  risks: Ref[];
  contract_list: Contract[];
  can: { edit: boolean };
};
export type ProviderInput = Partial<{
  name: string;
  description: string;
  legal_name: string;
  lei: string;
  country: string;
  provider_type: string;
  is_intragroup: boolean;
  substitutability: string;
  owner_id: string;
  applications: string[];
}>;

export type CriterionResult = { key: string; name: string; met: boolean; primary?: boolean };
export type SchemeResult = {
  key: string;
  name: string;
  outcome: string;
  positive: boolean;
  criteria: CriterionResult[];
  reference?: string;
  at: string;
};
export type Notification = {
  id: string;
  incident_id: string;
  incident_key: string;
  incident: string;
  scheme_key: string;
  scheme_name: string;
  stage_key: string;
  stage_name: string;
  ordinal: number;
  status: "pending" | "draft" | "submitted" | "not_required";
  due_at: string | null;
  content: string;
  hint: string;
  reference: string | null;
  channel: string | null;
  note: string | null;
  submitted_at: string | null;
  submitted_by: string | null;
  seconds_left: number | null;
};
export type IncidentEvent = {
  id: string;
  at: string;
  kind: string;
  text: string;
  system: boolean;
  created_by: string | null;
};
export type ActionRef = Ref & { assignee: string | null; due: string | null };
export type Postmortem = { summary: string; root_cause: string; lessons: string };
/** Che cosa è successo alla fase quando si è registrata la risoluzione (solo nella risposta della modifica). */
export type PhaseMove = {
  status: "moved" | "choose";
  phase?: string;
  target?: string;
  message: string;
  options: { to: string; label: string }[];
};
/** La violazione vista da chi gestisce l'incidente (privacy/breaches.go, IncidentNotice). */
export type IncidentPrivacy = {
  source: "manual" | "treatment" | "application";
  applications: string[];
  deadline_at: string;
  hours_left: number;
  status: "open" | "overdue" | "notified" | "notified_late" | "not_required" | "to_assess";
  notified_at: string | null;
  dpos: string[];
  alerted_at: string | null;
};

export type IncidentView = {
  element: Element;
  key: string;
  detected_at: string;
  classified_at: string | null;
  contained_at: string | null;
  resolved_at: string | null;
  duration_hours: number;
  major: boolean;
  classification: SchemeResult[];
  clients_affected: number | null;
  clients_affected_pct: number | null;
  downtime_minutes: number | null;
  data_loss: string[];
  economic_impact_cents: number | null;
  member_states: number | null;
  reputational: boolean;
  recurring: boolean;
  cause: string | null;
  cause_name: string;
  cause_provider: Ref | null;
  phase_move?: PhaseMove;
  lead_id: string | null;
  lead: string | null;
  impacted: Ref[];
  risks: Ref[];
  events: IncidentEvent[];
  notifications: Notification[];
  postmortem: Postmortem | null;
  postmortem_at: string | null;
  postmortem_by: string | null;
  actions: ActionRef[];
  options: { data_loss: Record<string, string>; cause: Record<string, string> };
  voluntary: VoluntaryOption[];
  can: { manage: boolean };
  /** Possibile violazione di dati personali con la scadenza del Garante; null se non tocca dati personali. */
  privacy?: IncidentPrivacy | null;
};
export type IncidentInput = Partial<{
  /** Solo alla creazione. */
  unit_id: string;
  title: string;
  description: string;
  detected_at: string;
  contained_at: string;
  resolved_at: string;
  clients_affected: number;
  clients_affected_pct: number;
  downtime_minutes: number;
  data_loss: string[];
  economic_impact_cents: number;
  member_states: number;
  reputational: boolean;
  recurring: boolean;
  cause: string;
  /** Chiave del fornitore ICT quando la causa è «fornitore terzo»; vuoto lo toglie. */
  cause_provider: string;
  lead_id: string;
  impacted: string[];
  /** I numeri da svuotare, per nome: un numero che manca resta com'è. */
  clear: string[];
}>;
export type IncidentItem = {
  id: string;
  key: string;
  title: string;
  phase: string;
  phase_category: string;
  detected_at: string;
  resolved_at: string | null;
  major: boolean;
  outcomes: string[];
  open_notifications: number;
  next_due: string | null;
  next_stage: string;
  impacted: string[];
};

export type Dashboard = {
  heatmap: Heatmap | null;
  over_threshold: RiskItem[];
  overdue: RiskItem[];
  open_risks: number;
  critical_providers: Provider[];
  providers: number;
  expiring_contracts: Contract[];
  open_incidents: IncidentItem[];
  open_notifications: Notification[];
  settings: Settings;
  can: { risk: boolean; incident: boolean; manage_incidents: boolean; report_risk?: boolean };
  /** I riquadri che chi guarda può leggere: ognuno con la lettura del suo modulo. */
  sees?: { risks: boolean; incidents: boolean; providers: boolean };
};

export type Column = { key: string; label: string };
export type ColumnInfo = Column & { group: string; help?: string };
export type Settings = {
  register_columns: Column[];
  contract_notice_days: number;
  review_notice_days: number;
  notification_warning_hours: number;
};
export type Criterion = { key: string; name: string; condition: string; primary?: boolean; help?: string };
export type Due = { from: string; hours?: number; days?: number };
export type Stage = { key: string; name: string; due: Due[]; hint?: string };
export type Scheme = {
  id?: string;
  key: string;
  name: string;
  outcome_name: string;
  reference?: string;
  description?: string;
  active: boolean;
  ordinal: number;
  criteria: Criterion[];
  when: string;
  stages: Stage[];
};
export type Approver = { role?: string; body?: string; member?: string };
export type PolicyRule = { when: { risk_lte?: number; risk_gt?: number }; steps: { approvers: Approver[] }[] };
export type RiskConfig = {
  matrices: Matrix[];
  settings: Settings;
  policy: { id: string; name: string; rules: PolicyRule[] };
  schemes: Scheme[];
  column_catalog: ColumnInfo[];
  tones: Tone[];
  can_edit: boolean;
  can_edit_schemes: boolean;
};

export const riskApi = {
  dashboard: () => call<Dashboard>("GET", "/risk/dashboard"),
  risks: (f: RiskFilter = {}) => call<RiskRegister>("GET", `/risks${queryString(f)}`),
  risksCSV: (f: RiskFilter = {}) => `/api/v1/risks.csv${queryString({ ...f, scope_id: scopeHeader() })}`,
  createRisk: (in_: RiskInput) => call<RiskView>("POST", "/risks", in_),
  risk: (ref: string) => call<RiskView>("GET", `/risks/${q(ref)}`),
  updateRisk: (ref: string, in_: RiskInput) => call<RiskView>("PATCH", `/risks/${q(ref)}`, in_),
  linkRisk: (ref: string, target: string) => call<RiskView>("POST", `/risks/${q(ref)}/links`, { target }),
  unlinkRisk: (ref: string, target: string) => call<RiskView>("DELETE", `/risks/${q(ref)}/links/${q(target)}`),
  requestAcceptance: (ref: string, until: string, comment: string) =>
    call<RiskView>("POST", `/risks/${q(ref)}/acceptance`, { until, comment }),

  providers: (search = "", critical = false) =>
    call<{ items: Provider[] }>("GET", `/ict/providers${queryString({ q: search, critical: critical })}`),
  createProvider: (in_: ProviderInput) => call<ProviderView>("POST", "/ict/providers", in_),
  provider: (ref: string) => call<ProviderView>("GET", `/ict/providers/${q(ref)}`),
  updateProvider: (ref: string, in_: ProviderInput) => call<ProviderView>("PATCH", `/ict/providers/${q(ref)}`, in_),
  linkApp: (ref: string, application: string) =>
    call<ProviderView>("POST", `/ict/providers/${q(ref)}/applications`, { application }),
  unlinkApp: (ref: string, app: string) =>
    call<ProviderView>("DELETE", `/ict/providers/${q(ref)}/applications/${q(app)}`),
  /** Fornitori ICT di un'applicazione, per la sua scheda. */
  applicationProviders: (app: string) =>
    call<{ providers: Ref[]; can_edit: boolean }>("GET", `/ict/applications/${q(app)}/providers`),
  createContract: (ref: string, in_: ContractInput) =>
    call<Contract>("POST", `/ict/providers/${q(ref)}/contracts`, in_),
  updateContract: (id: string, in_: ContractInput) => call<Contract>("PATCH", `/ict/contracts/${q(id)}`, in_),
  deleteContract: (id: string) => call<void>("DELETE", `/ict/contracts/${q(id)}`),
  contracts: (expiring = false) =>
    call<{ items: Contract[] }>("GET", `/ict/contracts${queryString({ expiring: expiring })}`),
  registerCSV: (columns: string[] = [], grain = "") =>
    `/api/v1/ict/register.csv${queryString({ columns: columns.join(","), grain })}`,
  entities: () => call<{ items: Entity[]; entity_types: string[]; can_edit: boolean }>("GET", "/ict/entities"),
  createEntity: (in_: EntityInput) => call<Entity>("POST", "/ict/entities", in_),
  updateEntity: (id: string, in_: EntityInput) => call<Entity>("PATCH", `/ict/entities/${q(id)}`, in_),
  deleteEntity: (id: string) => call<void>("DELETE", `/ict/entities/${q(id)}`),

  incidents: (f: { q?: string; open?: boolean; severe?: boolean } = {}) =>
    call<{ items: IncidentItem[]; more: boolean; partial?: boolean }>("GET", `/incidents${queryString(f)}`),
  createIncident: (in_: IncidentInput) => call<IncidentView>("POST", "/incidents", in_),
  incident: (ref: string) => call<IncidentView>("GET", `/incidents/${q(ref)}`),
  updateIncident: (ref: string, in_: IncidentInput) => call<IncidentView>("PATCH", `/incidents/${q(ref)}`, in_),
  linkIncident: (ref: string, target: string) => call<IncidentView>("POST", `/incidents/${q(ref)}/links`, { target }),
  unlinkIncident: (ref: string, target: string) =>
    call<IncidentView>("DELETE", `/incidents/${q(ref)}/links/${q(target)}`),
  addEvent: (ref: string, body: { at?: string; kind: string; text: string }) =>
    call<IncidentView>("POST", `/incidents/${q(ref)}/events`, body),
  classify: (ref: string, dryRun: boolean) =>
    call<{ results: SchemeResult[]; major: boolean; created: number }>(
      "POST",
      `/incidents/${q(ref)}/classify${dryRun ? "?dry_run=true" : ""}`,
    ),
  savePostmortem: (ref: string, pm: Postmortem) => call<IncidentView>("PUT", `/incidents/${q(ref)}/postmortem`, pm),
  addAction: (
    ref: string,
    body: { title: string; body_text?: string; assignee_id?: string; team_id?: string; due?: string },
  ) => call<IncidentView>("POST", `/incidents/${q(ref)}/actions`, body),
  saveDraft: (id: string, content: string) =>
    call<Notification>("PUT", `/regulatory-notifications/${q(id)}/draft`, { content }),
  submit: (
    id: string,
    body: { content?: string; submitted_at?: string; reference?: string; channel?: string; note?: string },
  ) => call<Notification>("POST", `/regulatory-notifications/${q(id)}/submit`, body),
  notRequired: (id: string, note: string) =>
    call<Notification>("POST", `/regulatory-notifications/${q(id)}/not-required`, { note }),
  correctNotice: (id: string, body: { submitted_at?: string; reference?: string; channel?: string; reason: string }) =>
    call<Notification>("POST", `/regulatory-notifications/${q(id)}/correct`, body),
  reopenNotice: (id: string, reason: string) =>
    call<Notification>("POST", `/regulatory-notifications/${q(id)}/reopen`, { reason }),
  noticeTemplate: (id: string) => call<NoticePrefill>("GET", `/regulatory-notifications/${q(id)}/template`),
  createVoluntary: (ref: string, kind: string) =>
    call<Notification>("POST", `/incidents/${q(ref)}/voluntary-notifications`, { kind }),

  config: () => call<RiskConfig>("GET", "/risk-config"),
  saveMatrix: (m: Matrix) => call<Matrix>("PUT", `/risk-config/matrices/${q(m.key)}`, m),
  saveSettings: (s: Settings) => call<Settings>("PUT", "/risk-config/settings", s),
  savePolicy: (rules: PolicyRule[]) => call<unknown>("PUT", "/risk-config/acceptance-policy", { rules }),
  saveScheme: (s: Scheme) => call<Scheme>("PUT", `/risk-config/schemes/${q(s.key)}`, s),
  previewScheme: (scheme: Scheme, incident: string) =>
    call<{ valid: boolean; result: SchemeResult | null }>("POST", "/risk-config/schemes/preview", { scheme, incident }),
  exportConfig: () => call<unknown>("GET", "/risk-config/export"),
  importConfig: (raw: string) =>
    fetch("/api/v1/risk-config/import", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: raw,
    }).then(async (r) => {
      const data = await r.json().catch(() => ({}));
      if (!r.ok) throw new Error(data.detail ?? r.statusText);
      return data as { matrices: string[]; schemes: string[]; settings: boolean; policy: boolean };
    }),
};

export const TREATMENTS: Record<string, string> = {
  get mitigate() {
    return tr("governance.riskapi.mitigare");
  },
  get accept() {
    return tr("governance.riskapi.accettare");
  },
  get transfer() {
    return tr("governance.riskapi.trasferire");
  },
  get avoid() {
    return tr("governance.riskapi.evitare");
  },
};
/** Sostituibilità del fornitore: codice → nome. */
export const SUBSTITUTABILITY: Record<string, string> = {
  get easy() {
    return tr("governance.riskdetail.facile");
  },
  get medium() {
    return tr("governance.pipelinepolicy.media");
  },
  get hard() {
    return tr("governance.riskdetail.difficile");
  },
  get none() {
    return tr("governance.riskdetail.impossibile");
  },
};
export const EVENT_KINDS: Record<string, string> = {
  get detected() {
    return tr("governance.riskapi.detection");
  },
  get classified() {
    return tr("governance.riskapi.classificazione");
  },
  get contained() {
    return tr("governance.riskapi.containment");
  },
  get resolved() {
    return tr("governance.riskapi.ripristino");
  },
  get update() {
    return tr("governance.riskapi.aggiornamento");
  },
  get communication() {
    return tr("governance.riskapi.communication");
  },
  get decision() {
    return tr("crisis.event.decision");
  },
  get notification() {
    return tr("governance.riskapi.notifica");
  },
  get action() {
    return tr("governance.riskapi.azione");
  },
  get closed() {
    return tr("governance.riskapi.chiusura");
  },
};
export const NOTIFICATION_STATUS: Record<string, string> = {
  get pending() {
    return tr("governance.riskapi.to_prepare");
  },
  get draft() {
    return tr("governance.riskapi.bozza");
  },
  get submitted() {
    return tr("governance.riskapi.inviata");
  },
  get not_required() {
    return tr("governance.riskapi.not_due");
  },
};
