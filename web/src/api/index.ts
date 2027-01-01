// Client dell'API. Sarà sostituito dal client generato da OpenAPI; i tipi rispecchiano le risposte del backend.
import type { CitedApp } from "./citedAppsApi";
import { scopeHeader } from "../lib/scopeContext";
import { oidcApi, readMe } from "./authApi";
import { ApiError, call, q } from "../http";
export { ApiError, call, q, queryString } from "../http";
import type { QDefinition, QEvaluation } from "../lib/condition";
import type { VersionChanges } from "./elementPanelApi";
import type { FieldView } from "./fieldsApi";
import type { Confidentiality } from "./confidentialityApi";

export type Membership = {
  tenant_id: string;
  slug: string;
  name: string;
  member_id: string;
  member_type: string;
  /** Stato dell'organizzazione: solo «active» si può usare; «suspended» la sospende il superamministratore. */
  status?: "active" | "suspended" | "offboarding";
};

export type LanguageInfo = {
  effective: "it" | "en";
  source: "member" | "tenant" | "browser" | "default";
  member: "it" | "en" | null;
  tenant: "it" | "en" | null;
  options: ("it" | "en")[];
};

export type Me = {
  account_id: string;
  email: string;
  display_name: string;
  tenants: Membership[];
  /** Superamministratore dell'istanza: può creare organizzazioni. */
  is_platform_admin?: boolean;
  /** Solo per il superamministratore: le organizzazioni attive di cui non fa parte. Sceglierne una
   *  lo fa entrare d'ufficio come amministratore. */
  other_tenants?: { tenant_id: string; slug: string; name: string }[];
  /** Lingua effettiva dell'interfaccia: la scelta del membro, il predefinito del tenant o il browser. */
  language?: LanguageInfo;
  /** Chi amministra sta simulando questa persona (impersonate.ts): c'è la barra «Stai vedendo Regia come…». */
  impersonated_by?: { member_id: string; display_name: string; email: string; read_only?: boolean };
  active_tenant: {
    tenant_id: string;
    member_id: string;
    member_type: string;
    permissions: string[];
    /** Permessi dati solo da incarichi su unità: valgono nel loro perimetro, lo controlla il server. */
    unit_permissions?: string[];
    /** Solo i permessi sull'organizzazione (withUnitPermissions li unisce a quelli delle unità in «permissions»):
     *  per le azioni che non stanno in un'unità, come segnalare un incidente. */
    org_permissions?: string[];
    /** Moduli accesi del tenant (chiave → acceso); un modulo assente vale acceso. */
    modules?: Record<string, boolean>;
    /** «auditor»: menu ridotto ai moduli di controllo, in sola lettura. */
    menu_profile?: string;
    cve_only?: boolean;
    cve_features?: string[] | null;
    /** Aree e oggetti di configurazione di cui la persona è responsabile (vuoto per chi amministra). */
    config?: { area: string; all: boolean; objects: { area: string; kind: string; key: string; name: string }[] }[];
    /** Siede in un organo (presidente, segretario o membro): il menu ha «Comitati». */
    committees?: boolean;
    discovery?: boolean;
    /** Titolare, segnalatore o assegnatario di almeno un rischio o incidente: il menu gli lascia «Rischi e incidenti». */
    own_risks?: boolean;
    /** Referente di almeno un team: il menu gli lascia «Vulnerabilità», dove trova quelle del suo team. */
    leads_team?: boolean;
    /** Guida almeno un'unità: vede «Il mio reparto» per assegnare gli incarichi delegabili. */
    manages_units?: boolean;
    /** Il tipo di ognuna delle unità che guida: ne segue il nome della voce di menu. */
    led_unit_kinds?: string[];
    /** Società, divisioni e reparti in cui apre richieste chi non può farlo sull'intera organizzazione. */
    request_units?: { id: string; name: string }[];
    /** Unità da proporre quando si crea un elemento: quelle della persona e la società; manca senza divisioni o reparti. */
    owner_units?: { mine: { id: string; name: string }[]; company_id?: string };
  } | null;
};

export type Element = {
  id: string;
  key: string;
  type: string;
  type_name: string;
  title: string;
  body_text: string;
  state: string;
  state_category: string;
  fields: Record<string, unknown>;
  version: number;
  created_at: string;
  updated_at: string;
  // Colonne della vista tabella (piano, passo 16).
  space_key?: string;
  number?: number | null;
  assignee_id?: string | null;
  reporter_id?: string | null;
  parent_id?: string | null;
  resolved_at?: string | null;
  start_at?: string | null;
  due_at?: string | null;
  /** Colonne della domanda (solo per le richieste, se la lista le ha chieste: «demand=1»). */
  demand?: DemandColumn;
  /** Etichette (tag) dell'elemento, nelle liste. */
  tags?: Tag[];
  /** Richiesta riservata, o figlia di una riservata: negli elenchi mostra «Riservata». */
  confidential?: boolean;
};

/** Etichetta (tag) di un elemento. */
export type Tag = { id: string; name: string; color?: string };

/** Dati della domanda mostrati come colonne nella lista delle richieste. */
export type DemandColumn = {
  unit: string | null;
  sponsor: string | null;
  estimate_low_cents: number | null;
  estimate_high_cents: number | null;
  regulatory_deadline: string | null;
  is_mandatory: boolean;
  score: number | null;
  days_in_state: number;
};

/** meaning: che cos'è la fase per il programma (bozza, approvata…), già risolto dal server. */
export type State = {
  id: string;
  name: string;
  category: string;
  color?: string;
  off_path?: boolean;
  meaning?: string;
  labels?: Record<string, string>;
};
export type ProcessRef = { id: string; key: string; name: string; version_id: string; version: number };
export type TypeInfo = { key: string; name: string; states: State[]; process?: ProcessRef };

export type Stakeholder = {
  role: string;
  role_name: string;
  member_id: string | null;
  group_id: string | null;
  name: string;
};
/** Una voce che blocca un cancello, con chi deve agire (engine/gate_approvers.go): «VAL-8 Security review: la compila…». */
export type GateItem = { key?: string; title: string; who?: string; link?: string };
export type GateResult = { key: string; name: string; passed: boolean; message?: string; items?: GateItem[] };
export type TransitionView = {
  to: string;
  label: string;
  comment_required: boolean;
  gates: GateResult[];
  blocked: string[];
  forward?: boolean;
  /** Passaggio riservato a un ruolo che non hai (engine/reserved.go): lo forzi da amministratore, con motivazione. */
  override?: boolean;
  /** A chi spetta il passaggio riservato: i ruoli con chi li ricopre. */
  roles?: string;
  /** Bloccato, ma chi guarda amministra e scavalca i controlli d'ufficio con la motivazione (engine/by_admin.go). */
  can_override?: boolean;
};

export type DemandView = {
  requesting_unit_id: string | null;
  requesting_unit: string | null;
  driver: string | null;
  is_mandatory: boolean;
  regulatory_deadline: string | null;
  desired_date: string | null;
  estimate_low_cents: number | null;
  estimate_high_cents: number | null;
  estimate_effort_days: number | null;
  /** I soldi approvati: il budget se c'è, altrimenti l'importo firmato con l'approvazione. */
  approved_cents?: number | null;
  currency: string;
  /** Periodo di budget di competenza. */
  budget_period_id?: string | null;
  budget_period?: string | null;
  /** Stima di massima nel tempo, per trimestre («2027-Q1»); period_from_plan: la calcola il piano degli impatti. */
  period_from?: string | null;
  period_to?: string | null;
  period_from_plan?: boolean;
};

export type Step = {
  eligible?: string[] | null;
  id: string;
  ordinal: number;
  approver: string;
  decision: string;
  comment: string | null;
  conditions: string | null;
  decided_by: string | null;
  decided_at: string | null;
  can_decide: boolean;
  // Per un organo vale la sua impostazione «si può decidere in linea»; negli altri casi è vero.
  inline_decision: boolean;
  // Riassegnazione di un passo fermo (reassignApi.ts): chi guarda amministra l'iter e il passo è aperto.
  can_reassign?: boolean;
  /** Il passo chiede un ruolo e chi lo amministra può ricalcolare chi firma dopo una riorganizzazione. */
  can_recompute?: boolean;
  reassigned_from?: string | null;
  reassigned_by?: string | null;
  reassigned_at?: string | null;
  reassign_reason?: string | null;
  /** Nome di chi sostituisci, se puoi decidere il passo solo come sostituto. */
  on_behalf_of?: string | null;
  /**
   * Saresti tra chi decide il passo ma non puoi (separazione dei passi, engine/approval/approval.go): hai
   * chiesto l'approvazione («requested»), hai aperto la richiesta («opened») o ne hai deciso un altro passo («decided»).
   */
  not_you?: "requested" | "opened" | "decided" | "contributor";
  /** Puoi decidere il passo solo d'ufficio, da amministratore dell'organizzazione: resta nell'audit. */
  by_admin?: boolean;
  /** «all» (devono firmare tutti), «any» (ne basta uno) o assente (richiesta aperta prima della scelta). */
  mode?: "all" | "any";
  /** Passo «tutti» su un ruolo: chi ha già firmato, quante firme mancano, se hai già firmato tu. */
  everyone?: boolean;
  signed?: string[];
  missing?: number;
  you_signed?: boolean;
  /** Il passo è salito da questo livello perché lì nessuno poteva firmare (engine/approval/signer_climb.go). */
  climbed_from?: "element" | "unit" | "unit_sub";
  climbed_from_unit?: string | null;
};
export type ApprovalRequest = {
  id: string;
  stage: string;
  status: string;
  amount_cents: number | null;
  requested_at: string;
  steps: Step[];
};

export type ElementDetail = {
  element: Element;
  stakeholders: Stakeholder[];
  transitions: TransitionView[];
  /** Passaggi riservati a un ruolo che non hai: con «override» li forzi, gli altri dicono a chi spettano. */
  reserved_transitions?: TransitionView[];
  demand?: DemandView;
  /** Il processo della richiesta fa nascere il progetto da solo: valutazioni, requisiti, piano e gate stanno sul progetto. */
  project_led?: boolean;
  /** La richiesta è in portafoglio e da lì si cambia solo il budget (scelta dell'organizzazione): niente comandi di modifica del contenuto. */
  frozen?: boolean;
  /** Chi guarda può modificare questo elemento: lo decide il server, elemento per elemento. */
  can_write: boolean;
  approvals: ApprovalRequest[];
  phases: State[];
  process: ProcessRef | null;
  impact?: Impact;
  application?: Application;
  // Campi personalizzati del tipo con valore, visibilità e obbligatorietà (fieldsApi.ts).
  custom_fields?: FieldView[];
  /** Riservatezza della richiesta e chi la vede (confidentialityApi.ts). */
  confidential?: Confidentiality;
  /** Chiavi che l'elemento aveva prima della numerazione per tipo (WP-3 era PRJ-7). */
  previous_keys?: string[];
};

// Architettura: catalogo e analisi tecnica delle richieste.
export type Team = {
  id: string;
  name: string;
  lead_id: string | null;
  lead: string | null;
  applications: number;
  capacity_days_week: number | null;
};
export type Application = {
  id: string;
  key: string;
  name: string;
  description: string;
  state: string;
  state_category: string;
  code: string | null;
  criticality: string | null;
  supports_critical_function: boolean;
  data_classification: string | null;
  /** Tipi di dati (scelta guidata); data_guided è falso per un testo libero di prima, da rivedere. */
  data_kinds?: string[];
  data_guided?: boolean;
  hosting: string | null;
  rto_minutes: number | null;
  rpo_minutes: number | null;
  team_id: string | null;
  team: string | null;
  assets: string[];
  /** internal (sviluppata da noi) o third_party (software di terze parti). */
  origin?: "internal" | "third_party";
  /** Riunita in un'altra applicazione (lo stesso prodotto): chiave e nome. */
  joined_into?: string | null;
  joined_into_title?: string | null;
};
/** Modifica di un'applicazione (PATCH): i campi assenti restano; clear svuota RTO, RPO e gli altri. */
export type ApplicationInput = Partial<{
  name: string;
  code: string;
  criticality: string;
  supports_critical_function: boolean;
  data_classification: string;
  hosting: string;
  rto_minutes: number;
  rpo_minutes: number;
  team_id: string;
  origin: "internal" | "third_party";
  clear: ("rto_minutes" | "rpo_minutes" | "hosting" | "data_classification" | "criticality")[];
}>;
export type Component = {
  application_id: string;
  key: string;
  code: string | null;
  name: string;
  relation: string;
  team: string | null;
  criticality: string | null;
};
export type Asset = {
  id: string;
  key: string;
  name: string;
  description: string;
  kind: string;
  state: string;
  owner_unit_id: string | null;
  owner_unit: string | null;
  /** Chi ne risponde: una persona, un gruppo o l'unità; vuoto se nessuno. */
  answers?: string;
  components: Component[];
};
export type Impact = {
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  request_id: string;
  request_key: string;
  request_title: string;
  application_id: string;
  application_key: string;
  application: string;
  criticality: string | null;
  supports_critical_function: boolean;
  team_id: string | null;
  team: string | null;
  change_kind: string;
  technical_note: string;
  estimate_effort_days: number | null;
  estimate_cost_cents: number | null;
  depends_on: string[];
  /** Posto nell'ordine di priorità della richiesta (1 = la prima); null = senza ordine. */
  priority: number | null;
  /** Solo nella scheda dell'impatto: la stima in giornate non si può svuotare (il processo la chiede già). */
  estimate_needed?: import("./blocksApi").ClearNeed;
};
export type Analysis = {
  assets: { id: string; key: string; name: string }[];
  proposed: { application_id: string; key: string; name: string; via: string; relation: string; team: string | null }[];
  impacts: Impact[];
  /** Applicazioni citate dal documento da cui la richiesta è nata, senza quelle che hanno già un impatto. */
  cited: CitedApp[];
  can_edit: boolean;
};
export type ImportReport = {
  dry_run: boolean;
  created: number;
  updated: number;
  errors: number;
  teams_created: string[];
  assets_created: string[];
  rows: { line: number; code: string; name: string; outcome: string; message?: string }[];
};
// Pianificazione (Gantt, roadmap, carico dei team).
export type PlanTask = {
  id: string;
  key: string;
  application: string;
  team_id: string | null;
  team: string | null;
  state: string;
  state_category: string;
  start: string | null;
  end: string | null;
  estimate_effort_days: number | null;
  depends_on: string[];
  team_capacity: number;
};
export type RequestWindow = {
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  start: string | null;
  end: string | null;
  desired_date: string | null;
  regulatory_deadline: string | null;
  is_mandatory: boolean;
  driver: string | null;
  impacts: number;
  scheduled: number;
  phase_index: number;
  phase_count: number;
  /** La richiesta è confluita in un progetto (progetti, passo 6). */
  in_project?: boolean;
};
export type Plan = { request: RequestWindow; tasks: PlanTask[]; can_edit: boolean };
export type PlanChange = { id: string; key: string; start: string; end: string; cause: string };
export type TeamLoad = {
  id: string;
  name: string;
  capacity_days_week: number;
  weeks: { week: string; load_days: number; capacity_days: number }[];
};

export type ImpactInput = {
  application_id?: string;
  team_id?: string;
  change_kind?: string;
  technical_note?: string;
  estimate_effort_days?: number;
  depends_on?: string[];
  /** Le stime da svuotare, per nome: un numero che manca dalla modifica resta com'è. */
  clear?: ("estimate_effort_days" | "estimate_cost_cents")[];
};

export type Activity = {
  id: number;
  actor_name: string;
  kind: string;
  field_key: string | null;
  added: Record<string, unknown> | null;
  removed: Record<string, unknown> | null;
  created_at: string;
  relation_label?: string;
  other?: string;
};

export type InboxItem = {
  step_id: string;
  element_id: string;
  element_key: string;
  title: string;
  stage: string;
  amount_cents: number | null;
  requested_at: string;
  inline_decision: boolean;
  /** «stage_gate», «budget», … o «timesheet». Una settimana di timesheet e un trasferimento tra due aree non hanno elemento (element_key vuoto). */
  approval_subject: string;
  /** Tipo dell'elemento del passo («project», «page»…): serve a scegliere dove si firma. */
  element_type?: string;
  timesheet_member: string | null;
  timesheet_week: string | null;
  /** L'hai chiesto tu (o ne hai deciso un altro passo): da amministratore lo decidi d'ufficio. */
  by_admin?: boolean;
  /** Nome di chi sostituisci, se il passo arriva solo per sostituzione. */
  on_behalf_of?: string | null;
};

/** service: utente di servizio (solo il ruolo «Pipeline»), non una persona. */
export type Member = { id: string; display_name: string; member_type: string; service?: boolean };
export type OrgUnit = { id: string; name: string; kind: string };

export type NewRequest = {
  title: string;
  description: string;
  sponsor_id?: string;
  business_owner_id?: string;
  requesting_unit_id?: string;
  /** Unità responsabile (components/OwnerUnitField.tsx, o request_units di /me per chi crea solo nelle sue unità). */
  unit_id?: string;
  driver?: string;
  is_mandatory?: boolean;
  regulatory_deadline?: string;
  desired_date?: string;
  fields?: Record<string, unknown>;
};

// Configurazione dei processi (sdlc.md): definizione versionata di fasi, passaggi, gate e regole.
export type Phase = {
  name: string;
  category: string;
  color?: string;
  description?: string;
  off_path?: boolean;
  meaning?: string;
  labels?: Record<string, string>;
  /** Giorni lavorativi di permanenza al massimo, e ruoli da avvisare quando si supera. */
  max_days?: number;
  late_roles?: string[];
};
export type ProcessTransition = {
  from: string[];
  to: string;
  label?: string;
  roles?: string[];
  system?: boolean;
  when?: string;
  gates?: string[];
  approval?: string;
  comment_required?: boolean;
};
export type Gate = {
  key: string;
  name: string;
  condition?: string;
  check?: string;
  message?: string;
  /** Se manca chiede conferma e lascia passare. */
  warn?: boolean;
  /** Chi se ne occupa: ruoli sull'elemento, per chi legge e per chi sollecita. */
  roles?: string[];
};
export type RuleAction = {
  kind: string;
  role?: string;
  group?: string;
  member?: string;
  replace?: boolean;
  ref?: string;
  when?: string;
  params?: Record<string, string>;
};
export type Rule = { key: string; name: string; on: string; when?: string; actions: RuleAction[] };
export type Definition = {
  phases: Phase[];
  initial: string;
  transitions: ProcessTransition[];
  gates?: Gate[];
  rules?: Rule[];
};
export type Problem = { level: "error" | "warning"; path: string; message: string };
export type VersionInfo = {
  id: string;
  number: number;
  status: "draft" | "scheduled" | "published" | "superseded";
  notes: string;
  created_at: string;
  created_by: string | null;
  published_at: string | null;
  published_by: string | null;
  elements: number;
  /** Entrata in vigore, fine facoltativa, deprecazione e stato derivato (src/pages/processes/versions.tsx). */
  effective_from: string | null;
  effective_to: string | null;
  deprecated_at: string | null;
  lifecycle: "draft" | "scheduled" | "in_force" | "deprecated" | "concluded" | "withdrawn";
};
export type TransitionRule = { default?: string; phases?: Record<string, string> };
export type TransitionGroup = {
  from_version: number;
  phase: string;
  count: number;
  mode: string;
  target_phase?: string;
  missing?: boolean;
};
export type PublishPreview = {
  version: number;
  immediate: boolean;
  effective_from: string;
  effective_to?: string;
  in_force: number;
  withdrawn: number;
  plan: {
    to_version: number;
    rule: TransitionRule;
    groups: TransitionGroup[];
    total: number;
    auto: number;
    stay: number;
    manual: number;
  };
  problems: Problem[];
  /** Fasi di cui la bozza cambia i passaggi in uscita: la regola predefinita le fa passare alla versione nuova. */
  exits_changed?: string[];
};
/** Richieste ferme in una fase di cui la bozza cambia le uscite: alla pubblicazione passano alla versione nuova. */
export type PhaseMove = { phase: string; count: number };
export type PublishOptions = {
  notes?: string;
  effective_from?: string;
  effective_to?: string;
  transition?: TransitionRule | null;
};
export type Guide = {
  id: string;
  phase: string | null;
  kind: "document" | "link" | "knowledge";
  title: string;
  target: string;
  position: number;
};
export type GuideInput = { phase: string | null; kind: Guide["kind"]; title: string; target: string };
export type ProcessInfo = {
  id: string;
  key: string;
  name: string;
  description: string;
  type: string;
  type_name: string;
  priority: number;
  applies_when: string;
  archived: boolean;
  updated_at: string;
  versions: VersionInfo[];
  /** La persona può modificare e pubblicare questo processo (responsabile del processo o dell'area). */
  can_edit?: boolean;
  current?: Definition;
  draft?: Definition;
  /** Dati, blocchi e legami che entrano in vigore con la bozza. */
  /** Le fasi del percorso in vigore, in ordine (solo nell'elenco). */
  phases?: string[];
  draft_changes?: VersionChanges;
  draft_problems?: Problem[];
  warnings?: string[];
};
export type MigrationGroup = { from_version: number; phase: string; count: number; target_phase: string; ok: boolean };
export type MigrationPlan = { to_version: number; groups: MigrationGroup[]; total: number; blocked: number };
export type ConditionCheck = {
  ok: boolean;
  error?: string;
  keys: string[];
  result?: boolean;
  facts?: Record<string, unknown[]>;
};

/** Che cosa fa una modifica dei campi oltre a scriverli (engine/edit_effects.go). */
export interface ChangeEffects {
  process_from?: string;
  process_to?: string;
  phase_from?: string;
  phase_to?: string;
  reviews?: string[];
  documents?: string[];
  phases?: string[];
}

export const api = {
  me: readMe,
  login: (email: string, password: string) => call<Me>("POST", "/auth/login", { email, password }),
  logout: () => call<void>("POST", "/auth/logout"),
  switchTenant: (tenant_id: string) => call<Me>("POST", "/me/tenant", { tenant_id }),

  type: (key: string) => call<TypeInfo>("GET", `/types/${q(key)}`),
  search: (
    query: string,
    cursor?: string,
    limit?: number,
    opts: { demand?: boolean; documents?: boolean; changes?: boolean; program?: string } = {},
  ) =>
    call<{
      review?: string[];
      documents?: Record<string, { current: number; approved: number | null; controlled: boolean }>;
      items: Element[];
      next?: string;
      labels?: Record<string, { label: string; key?: string; type?: string }>;
      demand?: Record<string, DemandColumn>;
    }>(
      "GET",
      `/elements?q=${q(query)}${opts.program ? "&program=" + q(opts.program) : ""}${cursor ? `&cursor=${q(cursor)}` : ""}${limit ? `&limit=${limit}` : ""}${opts.demand ? "&demand=1" : ""}${opts.documents ? "&documents=1" : ""}${opts.changes ? "&changes=1" : ""}`,
    ).then((r) => ({
      ...r,
      items: r.demand ? r.items.map((el) => (r.demand![el.id] ? { ...el, demand: r.demand![el.id] } : el)) : r.items,
    })),
  element: (ref: string) => call<ElementDetail>("GET", `/elements/${q(ref)}`),
  /** override: chi amministra scavalca d'ufficio i controlli non superati, con la motivazione in comment. */
  transition: (id: string, to: string, comment?: string, override?: boolean) =>
    call<Element>("POST", `/elements/${id}/transitions`, override ? { to, comment, override } : { to, comment }),
  activity: (id: string) => call<{ items: Activity[] }>("GET", `/elements/${id}/activity`),

  createRequest: (r: NewRequest) => call<Element>("POST", "/demand/requests", r),
  /** requesting_unit_id e budget_period_id: "" li toglie. */
  updateDemand: (
    id: string,
    d: Partial<
      Pick<
        DemandView,
        | "estimate_low_cents"
        | "estimate_high_cents"
        | "estimate_effort_days"
        | "requesting_unit_id"
        | "budget_period_id"
      >
    >,
  ) => call<void>("PATCH", `/demand/requests/${id}`, d),

  changeInbox: () => call<{ items: InboxItem[] }>("GET", "/approvals/inbox?type=change"),
  inbox: () => call<{ items: InboxItem[] }>("GET", "/approvals/inbox"),
  decide: (stepId: string, decision: string, comment?: string, conditions?: string) =>
    call<void>("POST", `/approvals/steps/${stepId}/decision`, { decision, comment, conditions }),

  members: () => call<{ items: Member[] }>("GET", "/members"),

  teams: () => call<{ items: Team[] }>("GET", "/teams"),
  /** board_key vuota = proposta dal nome; board_model vuoto = una colonna per fase (scrum, kanban, supporto). */
  createTeam: (name: string, lead_id?: string, board?: { board_key?: string; board_model?: string }) =>
    call<{ id: string }>("POST", "/teams", { name, lead_id, ...board }),
  updateTeam: (id: string, name: string, lead_id?: string) => call<void>("PATCH", `/teams/${id}`, { name, lead_id }),
  assets: () => call<{ items: Asset[] }>("GET", "/architecture/assets"),
  createAsset: (a: { name: string; description?: string; kind?: string; owner_unit_id?: string }) =>
    call<{ id: string }>("POST", "/architecture/assets", a),
  updateAsset: (id: string, change: { kind?: string; owner_unit_id?: string }) =>
    call<void>("PATCH", `/architecture/assets/${id}`, change),
  addComponent: (assetId: string, application_id: string, relation: string) =>
    call<void>("POST", `/architecture/assets/${assetId}/components`, { application_id, relation }),
  removeComponent: (assetId: string, appId: string) =>
    call<void>("DELETE", `/architecture/assets/${assetId}/components/${appId}`),
  applications: (search = "", offset = 0, limit = 0) =>
    call<{ items: Application[]; more?: boolean }>(
      "GET",
      `/architecture/applications?q=${q(search)}` + (limit ? "&limit=" + limit + "&offset=" + offset : ""),
    ),
  updateApplication: (id: string, in_: ApplicationInput) =>
    call<Application>("PATCH", `/architecture/applications/${q(id)}`, in_),
  createApplication: (
    a: Partial<Omit<Application, "id" | "key" | "state" | "state_category" | "team" | "assets">> & { unit_id?: string },
  ) => call<Application>("POST", "/architecture/applications", a),
  importApplications: (csv: string, dryRun: boolean) =>
    call<ImportReport>("POST", `/architecture/applications/import${dryRun ? "?dry_run=true" : ""}`, { csv }),
  analysis: (ref: string) => call<Analysis>("GET", `/demand/requests/${q(ref)}/analysis`),
  citeAsset: (ref: string, asset_id: string) => call<void>("POST", `/demand/requests/${q(ref)}/assets`, { asset_id }),
  unciteAsset: (ref: string, assetId: string) => call<void>("DELETE", `/demand/requests/${q(ref)}/assets/${assetId}`),
  createImpact: (ref: string, i: ImpactInput) => call<Impact>("POST", `/demand/requests/${q(ref)}/impacts`, i),
  updateImpact: (id: string, i: ImpactInput) => call<Impact>("PATCH", `/impacts/${id}`, i),
  /** Ordine di priorità delle aree toccate: gli id nell'ordine voluto; torna l'analisi aggiornata. */
  reorderImpacts: (ref: string, ids: string[]) =>
    call<Analysis>("PUT", `/demand/requests/${q(ref)}/impacts/order`, { ids }),

  plan: (ref: string) => call<Plan>("GET", `/demand/requests/${q(ref)}/plan`),
  autoPlan: (ref: string, replan: boolean) =>
    call<{ changes: PlanChange[] }>("POST", `/demand/requests/${q(ref)}/plan/auto`, { replan }),
  scheduleImpact: (id: string, start: string, end: string) =>
    call<{ changes: PlanChange[] }>("PUT", `/impacts/${id}/schedule`, { start, end, cascade: true }),
  shiftRequest: (ref: string, start: string, end: string) =>
    call<{ changes: PlanChange[] }>("PUT", `/demand/requests/${q(ref)}/schedule`, { start, end }),
  roadmap: (closed = false) =>
    call<{ items: RequestWindow[] }>("GET", `/demand/roadmap${closed ? "?closed=true" : ""}`),
  teamLoad: (from: string, to: string) => call<{ items: TeamLoad[] }>("GET", `/teams/load?from=${from}&to=${to}`),

  processes: () => call<{ items: ProcessInfo[]; checks: string[] }>("GET", "/processes"),
  process: (ref: string) => call<ProcessInfo>("GET", `/processes/${q(ref)}`),
  processVersion: (ref: string, n: number) => call<Definition>("GET", `/processes/${q(ref)}/versions/${n}`),
  updateProcess: (
    ref: string,
    p: { name?: string; description?: string; priority?: number; applies_when?: string; archived?: boolean },
  ) => call<ProcessInfo>("PATCH", `/processes/${q(ref)}`, p),
  saveDraft: (ref: string, definition: unknown, notes: string) =>
    call<ProcessInfo>("PUT", `/processes/${q(ref)}/draft`, { definition, notes }),
  /** «Riporta la vN in bozza»: copia la versione nella bozza (replace: sostituisce una bozza già aperta). */
  restoreVersion: (ref: string, n: number, replace: boolean) =>
    call<ProcessInfo>("POST", `/processes/${q(ref)}/versions/${n}/restore`, { replace }),
  discardDraft: (ref: string) => call<void>("DELETE", `/processes/${q(ref)}/draft`),
  publish: (ref: string, notes: string) =>
    call<{ process: ProcessInfo; problems: Problem[] }>("POST", `/processes/${q(ref)}/publish`, { notes }),
  publishWith: (ref: string, o: PublishOptions) =>
    call<{ process: ProcessInfo; problems: Problem[] }>("POST", `/processes/${q(ref)}/publish`, o),
  previewPublish: (ref: string, o: PublishOptions) =>
    call<PublishPreview>("POST", `/processes/${q(ref)}/publish/preview`, o),
  setInForce: (ref: string, n: number, body: { effective_from?: string; effective_to?: string }) =>
    call<ProcessInfo>("PATCH", `/processes/${q(ref)}/versions/${n}/effective`, body),
  guides: (ref: string) => call<{ items: Guide[] }>("GET", `/processes/${q(ref)}/guides`),
  addGuide: (ref: string, g: GuideInput) => call<Guide>("POST", `/processes/${q(ref)}/guides`, g),
  updateGuide: (ref: string, id: string, g: GuideInput) =>
    call<Guide>("PATCH", `/processes/${q(ref)}/guides/${q(id)}`, g),
  removeGuide: (ref: string, id: string) => call<void>("DELETE", `/processes/${q(ref)}/guides/${q(id)}`),
  importProcess: (bundle: unknown, publish: boolean) =>
    call<{ process: ProcessInfo; problems: Problem[] }>(
      "POST",
      `/processes/import${publish ? "?publish=true" : ""}`,
      bundle,
    ),
  exportUrl: (ref: string, version?: number) =>
    `/api/v1/processes/${q(ref)}/export${version ? `?version=${version}` : ""}`,
  previewMigration: (ref: string, phase_map: Record<string, string>) =>
    call<MigrationPlan>("POST", `/processes/${q(ref)}/migration/preview`, { phase_map }),
  migrate: (ref: string, phase_map: Record<string, string>) =>
    call<MigrationPlan>("POST", `/processes/${q(ref)}/migration`, { phase_map }),
  checkCondition: (condition: string, element?: string) =>
    call<ConditionCheck>("POST", "/conditions/check", { condition, element }),
  orgUnits: () => call<{ items: OrgUnit[] }>("GET", "/org-units"),
};

// ---------------------------------------------------------------------
// Collaborazione (piano, passo 3): commenti, allegati, osservatori e notifiche.
// ---------------------------------------------------------------------

export type Mention = { id: string; name: string };
export type Attachment = {
  id: string;
  element_id: string;
  comment_id: string | null;
  author_name: string;
  name: string;
  mime_type: string;
  size_bytes: number;
  sha256: string;
  width: number | null;
  height: number | null;
  preview: boolean;
  created_at: string;
  can_delete: boolean;
};
export type Comment = {
  id: string;
  element_id: string;
  author_id: string | null;
  author_name: string;
  body: string;
  mentions: Mention[];
  created_at: string;
  edited_at: string | null;
  can_edit: boolean;
  can_delete: boolean;
  attachments: Attachment[];
};
export type WatchStatus = { following: boolean; auto: boolean; followers: number };
export type NotificationKind =
  | "program"
  | "mention"
  | "comment"
  | "role"
  | "phase"
  | "approval"
  | "referent"
  | "review"
  | "sla"
  | "report"
  | "requirement"
  // Knowledge (piano, passo 19): revisione periodica dei documenti controllati.
  | "document"
  // Rischi, fornitori ICT e incidenti (piano, passo 20).
  | "risk"
  // DevSecOps, vulnerabilità governate: scadenze, escalation, eccezioni.
  | "vulnerability"
  // Budget gerarchico: avviso prima della chiusura del periodo.
  | "budget"
  // Timesheet: settimane da approvare, esito, riapertura.
  | "timesheet"
  // Progetti: conflitti sulle applicazioni, SAL e consegne dei fornitori da accettare.
  | "project"
  // AI: il budget del mese ha superato l'80% (a chi amministra l'organizzazione).
  | "ai"
  // Automazioni: notifica mandata da una regola di processo (azione «notify»).
  | "automation"
  // Revisione degli accessi: voci da rivedere, promemoria, revoche da applicare, scadenze.
  | "access"
  // Sostituti per assenza: nomina e revoca, al sostituto (substitutesApi.ts).
  | "delegation"
  // Sedute degli organi: spostata, con un altro luogo o annullata, ai partecipanti (notify/meetings.go).
  | "meeting"
  // Modifiche sensibili alla configurazione che aspettano una seconda approvazione (quattro occhi).
  | "config_change"
  // Avvisi dell'organizzazione: regole dei responsabili, obbligatori in app (orgNoticesApi.ts).
  | "org"
  // Azioni d'ufficio di chi amministra, a chi avrebbe dovuto agire (engine/by_admin.go).
  | "by_admin"
  // Un dato già bloccato corretto con motivazione: a chi aveva approvato e a chi ne subisce gli effetti.
  | "correction"
  // Un servizio esterno da completare, o a posto dopo che lo si era chiesto.
  | "external_service";
export type Notification = {
  id: string;
  kind: NotificationKind;
  payload: Record<string, unknown>;
  element_id: string | null;
  element_key: string;
  title: string;
  type: string;
  actor_name: string;
  read_at: string | null;
  created_at: string;
  /** La frase scritta dal server, per gli avvisi senza una resa propria nella pagina. */
  text?: string;
};
export type NotificationPrefs = {
  kinds: {
    kind: NotificationKind;
    in_app: boolean;
    email: boolean;
    push: boolean;
    group: "waiting" | "work" | "info";
    mandatory?: boolean;
  }[];
  email_available: boolean;
};

/** Carica un file con l'avanzamento (fetch non lo espone): onProgress riceve 0..1. */
function uploadFile(
  elementRef: string,
  file: File,
  commentId?: string,
  onProgress?: (p: number) => void,
): Promise<Attachment> {
  return new Promise((resolve, reject) => {
    const form = new FormData();
    if (commentId) form.append("comment_id", commentId);
    form.append("file", file, file.name);
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `/api/v1/elements/${q(elementRef)}/attachments`);
    xhr.withCredentials = true;
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress?.(e.loaded / e.total);
    };
    xhr.onload = () => {
      let data: Record<string, unknown> = {};
      try {
        data = JSON.parse(xhr.responseText);
      } catch {
        /* risposta non JSON */
      }
      if (xhr.status >= 200 && xhr.status < 300) resolve(data as unknown as Attachment);
      else reject(new ApiError(xhr.status, String(data.code ?? "unknown"), String(data.detail ?? xhr.statusText)));
    };
    xhr.onerror = () => reject(new ApiError(0, "network", "Errore di rete durante il caricamento: riprova."));
    xhr.send(form);
  });
}

export const collab = {
  comments: (ref: string) => call<{ items: Comment[] }>("GET", `/elements/${q(ref)}/comments`),
  addComment: (ref: string, body: string) => call<Comment>("POST", `/elements/${q(ref)}/comments`, { body }),
  editComment: (id: string, body: string) => call<Comment>("PATCH", `/comments/${id}`, { body }),
  deleteComment: (id: string) => call<void>("DELETE", `/comments/${id}`),

  attachments: (ref: string) =>
    call<{ items: Attachment[]; max_bytes: number }>("GET", `/elements/${q(ref)}/attachments`),
  upload: uploadFile,
  removeAttachment: (id: string) => call<void>("DELETE", `/attachments/${id}`),
  contentUrl: (id: string, download = false) => `/api/v1/attachments/${id}/content${download ? "?download=1" : ""}`,

  watch: (ref: string) => call<WatchStatus>("GET", `/elements/${q(ref)}/watch`),
  setWatch: (ref: string, follow: boolean) => call<WatchStatus>(follow ? "PUT" : "DELETE", `/elements/${q(ref)}/watch`),

  notifications: (unread: boolean, cursor?: string) =>
    call<{ items: Notification[]; next?: string }>(
      "GET",
      `/notifications?limit=50${unread ? "&unread=true" : ""}${cursor ? `&cursor=${q(cursor)}` : ""}`,
    ),
  unread: () => call<{ unread: number }>("GET", "/notifications/count"),
  markRead: (id: string) => call<void>("POST", `/notifications/${id}/read`),
  markAllRead: () => call<{ updated: number }>("POST", "/notifications/read-all"),
  prefs: () => call<NotificationPrefs>("GET", "/me/notification-prefs"),
  setPrefs: (kinds: NotificationPrefs["kinds"]) => call<NotificationPrefs>("PUT", "/me/notification-prefs", { kinds }),
};

// Accesso unico OIDC, profilo e token API personali (piano, passo 15).
export type OIDCConfig = { setup?: boolean; enabled: boolean; name: string; password_login: boolean };
export type LinkedIdentity = { issuer: string; linked_at: string; last_login_at: string | null };
export type Account = {
  account_id: string;
  email: string;
  display_name: string;
  is_platform_admin: boolean;
  method: "password" | "oidc" | "token";
  has_password: boolean;
  identities: LinkedIdentity[];
  last_login_at: string | null;
  oidc_name: string;
  password_login: boolean;
  tenant?: Membership;
};
export type APIToken = {
  id: string;
  name: string;
  hint: string;
  scopes: string[];
  expires_at: string;
  last_used_at: string | null;
  created_at: string;
};
export type TokenList = { items: APIToken[]; scopes: string[]; default_days: number; max_days: number };

export const ssoApi = {
  ...oidcApi,
  account: () => call<Account>("GET", "/me/account"),
  tokens: () => call<TokenList>("GET", "/me/tokens"),
  createToken: (t: { name: string; expires_in_days: number; scopes: string[] }) =>
    call<{ token: string; item: APIToken }>("POST", "/me/tokens", t),
  revokeToken: (id: string) => call<void>("DELETE", `/me/tokens/${q(id)}`),
};

// ---------------------------------------------------------------------------
// Valutazione e priorità del portafoglio, governance.
// ---------------------------------------------------------------------------

export type ScaleLevel = { value: number; label: string };
export type Criterion = {
  key: string;
  name: string;
  description?: string;
  weight: number;
  direction: "higher_better" | "lower_better";
  scale: ScaleLevel[];
  suggest?: { when: string; value: number }[];
  suggest_fact?: string;
};
export type ScorecardDefinition = {
  name: string;
  description?: string;
  method: string;
  scorer_roles: string[];
  criteria: Criterion[];
};
export type ScorecardVersion = {
  id: string;
  key: string;
  version: number;
  status: "draft" | "published" | "superseded";
  type: string | null;
  notes: string;
  created_at: string;
  published_at: string | null;
  published_by: string | null;
  results: number;
  definition?: ScorecardDefinition;
};
export type Scorecard = {
  key: string;
  name: string;
  type: string | null;
  current: ScorecardVersion | null;
  draft: ScorecardVersion | null;
  versions: ScorecardVersion[];
  can_edit: boolean;
};
export type Vote = { value: number; note?: string };
export type ScoreResult = {
  id: string;
  version: number;
  version_id: string;
  values: Record<string, Vote>;
  total: number;
  comment: string;
  scored_by: string | null;
  scored_at: string;
};
export type Evaluation = {
  scorecard: ScorecardVersion | null;
  can_score: boolean;
  score: number | null;
  current: ScoreResult | null;
  current_definition?: ScorecardDefinition;
  stale: boolean;
  proposals: Record<string, { value: number; reason: string }>;
  /** Nomi leggibili dei dati citati dai motivi delle proposte (chiave → nome). */
  fact_names?: Record<string, string>;
  /** Nomi leggibili dei valori che sono codici, per gli stessi dati (chiave → codice → nome). */
  value_names?: Record<string, Record<string, string>>;
  history: ScoreResult[];
};
export type PortfolioSettings = {
  mandatory_first: boolean;
  budget_cents: number | null;
  estimate_basis: "low" | "mid" | "high";
  excluded_phases: string[];
  rank_roles: string[];
  updated_at: string | null;
  updated_by: string | null;
};
export type RankItem = {
  position: number;
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  is_mandatory: boolean;
  driver: string | null;
  regulatory_deadline: string | null;
  desired_date: string | null;
  estimate_low_cents: number | null;
  estimate_high_cents: number | null;
  estimate_cents: number | null;
  score: number | null;
  score_version: number | null;
  score_stale: boolean;
  value_per_cost: number | null;
  cumulative_cents: number;
  funded: boolean | null;
  pinned: boolean;
  pin_reason: string | null;
  pinned_by: string | null;
  pinned_at: string | null;
  can_move: boolean;
  /** L'esito nella campagna che decide per il portafoglio; assente se la richiesta non è in gara. */
  race?: RankRace;
};
export type RankRace = {
  outcome: "inside" | "over" | "not_now" | "paid";
  asked_cents: number;
  amount_cents: number;
  later_cents: number;
  paid_by?: string;
  note?: string;
};
/** La campagna aperta o chiusa che decide chi entra: con lei la graduatoria non ha una linea di taglio. */
export type RankCampaign = {
  id: string;
  title: string;
  fiscal_year: string;
  status: "open" | "closed";
  fund: string;
  envelope_cents: number | null;
  remaining_cents: number | null;
  inside_cents: number;
  inside_count: number;
  over_count: number;
  not_now_count: number;
};
export type Ranking = {
  campaign?: RankCampaign;
  items: RankItem[];
  settings: PortfolioSettings;
  budget_cents: number | null;
  total_cents: number;
  funded_cents: number;
  funded_count: number;
  cut: number | null;
  mandatory: number;
  can_admin: boolean;
  scorecard: { key: string; name: string; version: number } | null;
  // Da dove viene il budget: plafond o residuo di un esercizio, impostato a mano, assente.
  /** Presente quando la graduatoria è ristretta a un'area (e a un periodo). */
  scope?: RankScope;
  budget_source: {
    kind: "fiscal_year" | "manual" | "none" | "allocation";
    fiscal_year?: string;
    basis?: "envelope" | "residual";
    suggested: { id: string; name: string; envelope_cents: number } | null;
  };
};

// Cabina di portafoglio: graduatoria, plafond, capacità dei team, roadmap e scenari in una chiamata.
export type ControlRoomRow = {
  sponsor: string;
  unit: string;
  risk: ("late" | "unplanned" | "no_estimate" | "no_score")[];
  efforts: { team_id: string; days: number; weeks: number[] }[];
};
export type ControlRoomCeiling = {
  id: string;
  name: string;
  envelope_cents: number;
  allocated_cents: number;
  residual_cents: number;
  linked: boolean;
  basis: "envelope" | "residual";
};
export type ControlRoomTeam = { id: string; name: string; capacity: number[]; base: number[] };
export type SavedSimulation = {
  request: string;
  offset: number;
  overload: number;
  before: number;
  outside: number;
  conflicts: number;
  affected: number;
  dates: Record<string, string>;
};
export type PortfolioScenario = {
  simulation?: SavedSimulation;
  id: string;
  name: string;
  cut: number;
  budget_cents: number | null;
  item_keys: string[];
  created_by: string | null;
  created_at: string;
};
export type Cabina = {
  dependencies?: Record<string, string[]>;
  release_dates?: Record<string, string>;
  actual?: Record<string, string>;
  ranking: Ranking;
  budget_origin: "allocation" | "fiscal_year" | "ceiling" | "simulation" | "manual" | "none" | "area_none";
  ceiling: ControlRoomCeiling | null;
  rows: Record<string, ControlRoomRow>;
  windows: Record<string, RequestWindow>;
  weeks: string[];
  teams: ControlRoomTeam[];
  scenarios: PortfolioScenario[];
};
export type MeetingItem = {
  ordinal: number;
  element_id: string;
  key: string;
  title: string;
  state: string;
  is_mandatory: boolean;
  amount_cents: number | null;
  score: number | null;
  outcome: string | null;
  note: string | null;
  conditions: string | null;
  position: number | null;
  reviews: {
    type: string;
    stage: string;
    outcome: string | null;
    polarity: "positive" | "conditional" | "negative" | null;
  }[];
  requirements: { total: number; verified: number };
};
export type MeetingPackage = {
  id: string;
  title: string;
  body: string;
  scheduled_at: string;
  status: string;
  location: string;
  can_manage: boolean;
  items: MeetingItem[];
  total_cents: number;
};
export type MinutesResult = { key: string; title: string; space: string; created: boolean; linked: number };

export type RankScope = {
  unit_id: string;
  unit: string;
  period_id?: string;
  period?: string;
  allocation_id?: string;
  allocated_cents: number;
  residual_cents: number;
  /** Di quanto l'area è oltre il suo budget (allora residual_cents è zero). */
  over_cents: number;
  /** La parte del residuo già chiesta da budget che aspettano una firma. */
  pending_cents: number;
  has_allocation: boolean;
};

/** I soldi di un'area nel periodo: free_cents è negativo se è oltre il suo budget. */
export type AreaMoneyRow = {
  id: string;
  parent_id: string | null;
  unit_id: string;
  label: string;
  allocated_cents: number;
  approved_cents: number;
  pending_cents: number;
  free_cents: number;
};
export type AreasMoney = {
  /** I periodi in cui almeno un'area ha un budget. */
  periods: { id: string; name: string; fiscal_year: string }[];
  period_id: string;
  currency: string;
  items: AreaMoneyRow[];
  /** La parte del budget che nessuna area ha ricevuto. */
  unassigned: { allocated_cents: number; free_cents: number } | null;
};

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

const mp = (id: string) => `/governance/meetings/${q(id)}`;

export const portfolioApi = {
  scorecards: () => call<{ items: Scorecard[] }>("GET", "/scorecards"),
  scorecard: (key: string) => call<Scorecard>("GET", `/scorecards/${q(key)}`),
  saveScorecardDraft: (key: string, definition: unknown, notes = "") =>
    call<Scorecard>("PUT", `/scorecards/${q(key)}/draft`, { definition, notes }),
  discardScorecardDraft: (key: string) => call<void>("DELETE", `/scorecards/${q(key)}/draft`),
  publishScorecard: (key: string, notes = "") => call<Scorecard>("POST", `/scorecards/${q(key)}/publish`, { notes }),
  evaluation: (ref: string) => call<Evaluation>("GET", `/demand/requests/${q(ref)}/evaluation`),
  score: (ref: string, version_id: string, values: Record<string, Vote>, comment: string) =>
    call<ScoreResult>("POST", `/demand/requests/${q(ref)}/evaluation`, { version_id, values, comment }),
  ranking: () => call<Ranking>("GET", "/portfolio/ranking"),
  /** Graduatoria ristretta a un'area (e a un periodo): il budget è il residuo del suo stanziamento. */
  rankingFor: (unit?: string, period?: string) => call<Ranking>("GET", `/portfolio/ranking?${qs({ unit, period })}`),
  /** Il budget delle aree in sola lettura, per chi governa il portafoglio o segue la finanza. */
  areas: (period?: string) => call<AreasMoney>("GET", `/portfolio/areas?${qs({ period })}`),
  cabina: (unit?: string, period?: string, budgetCents?: number | null) =>
    call<Cabina>(
      "GET",
      `/portfolio/control-room?${qs({ unit, period, budget_cents: budgetCents != null ? String(budgetCents) : undefined })}`,
    ),
  saveScenario: (s: {
    simulation?: SavedSimulation;
    name: string;
    cut: number;
    budget_cents: number | null;
    item_keys: string[];
  }) => call<PortfolioScenario>("POST", "/portfolio/scenarios", s),
  deleteScenario: (id: string) => call<void>("DELETE", `/portfolio/scenarios/${q(id)}`),
  sessionPackage: (id: string) => call<MeetingPackage>("GET", `/portfolio/meetings/${q(id)}/pack`),
  generateMinutes: (id: string, space?: string) =>
    call<MinutesResult>("POST", `/portfolio/meetings/${q(id)}/minutes`, { space: space ?? "" }),
  rankingCsvUrl: (budgetCents?: number | null, unit?: string, period?: string) =>
    `/api/v1/portfolio/ranking.csv?${qs({ budget_cents: budgetCents != null ? String(budgetCents) : undefined, unit, period, scope_id: scopeHeader() })}`,
  /** La posizione è quella letta nella graduatoria ristretta all'area e al periodo indicati (nessuno = tutta). */
  move: (ref: string, position: number | null, reason: string, unit?: string, period?: string) =>
    call<Ranking>("PUT", `/portfolio/ranking/${q(ref)}?${qs({ unit, period })}`, { position, reason }),
  updateSettings: (s: Partial<Omit<PortfolioSettings, "updated_at" | "updated_by">> & { clear_budget?: boolean }) =>
    call<PortfolioSettings>("PUT", "/portfolio/settings", s),

  bodies: () =>
    call<{ items: GovBody[]; kinds: Record<string, string>; groups: { id: string; name: string; members: number }[] }>(
      "GET",
      "/governance/bodies",
    ),
  /** Anche gli organi archiviati (per ripristinarli). */
  bodiesAll: () =>
    call<{ items: GovBody[]; kinds: Record<string, string>; groups: { id: string; name: string; members: number }[] }>(
      "GET",
      "/governance/bodies?archived=true",
    ),
  createBody: (b: BodyInput) => call<GovBody>("POST", "/governance/bodies", b),
  updateBody: (id: string, b: Partial<BodyInput>) => call<GovBody>("PATCH", `/governance/bodies/${q(id)}`, b),
  /** «Riunisci questi organi»: con preview = true dice solo cosa si sposta. */
  mergeBodies: (from: string, into: string, preview: boolean) =>
    call<BodyMerge>("POST", `/governance/bodies/${q(from)}/merge`, { into, preview }),
  /** Dove interviene l'organo: le regole di «Chi approva» che lo nominano. */
  bodyUsage: (id: string) => call<BodyUsage>("GET", `/governance/bodies/${q(id)}/usage`),
  meetings: (from?: string, to?: string) =>
    call<{ items: MeetingSummary[] }>("GET", `/governance/meetings?from=${from ?? ""}&to=${to ?? ""}`),
  meeting: (id: string) => call<MeetingDetail>("GET", mp(id)),
  createMeeting: (m: MeetingInput) => call<MeetingDetail>("POST", "/governance/meetings", m),
  updateMeeting: (id: string, m: MeetingInput) => call<MeetingDetail>("PATCH", mp(id), m),
  meetingStatus: (id: string, status: MeetingStatus) => call<MeetingDetail>("POST", `${mp(id)}/status`, { status }),
  addItem: (id: string, element: string) => call<MeetingDetail>("POST", `${mp(id)}/items`, { element }),
  removeItem: (id: string, element: string, reason: string) =>
    call<MeetingDetail>("DELETE", `${mp(id)}/items/${q(element)}`, { reason }),
  attendance: (id: string, attendance: { member_id: string; present: boolean }[]) =>
    call<MeetingDetail>("PUT", `${mp(id)}/attendance`, { attendance }),
  decide: (id: string, element: string, decision: string, note?: string, conditions?: string) =>
    call<MeetingDetail>("POST", `${mp(id)}/items/${q(element)}/decision`, { decision, note, conditions }),
  saveMinutes: (id: string, text: string, based_at: string | null) =>
    call<MeetingDetail>("PUT", `${mp(id)}/minutes`, { text, based_at }),
  // «Proponi al comitato».
  proposals: (ref: string) => call<CommitteeProposals>("GET", `/governance/requests/${q(ref)}/proposals`),
  propose: (ref: string, body_id: string, ask: string) =>
    call<CommitteeProposals>("POST", `/governance/requests/${q(ref)}/proposals`, { body_id, ask }),
  addProposal: (id: string, meeting_id?: string) =>
    call<MeetingDetail>("POST", `/governance/proposals/${q(id)}/add`, { meeting_id: meeting_id ?? "" }),
  withdrawProposal: (id: string) => call<CommitteeProposals>("POST", `/governance/proposals/${q(id)}/withdraw`),
  declineProposal: (id: string, note: string) =>
    call<{ ok: boolean }>("POST", `/governance/proposals/${q(id)}/decline`, { note }),
  approveMinutes: (id: string) => call<MeetingDetail>("POST", `${mp(id)}/minutes/approve`),
};

// ---------------------------------------------------------------------
// Budget e costi: /finance per chi ha finance.read, totali
// aggregati della richiesta per tutti quelli che la vedono.
// ---------------------------------------------------------------------

export type FinSettings = {
  base_currency: string;
  labor_category_id: string | null;
  portfolio_fiscal_year_id: string | null;
  portfolio_basis: "envelope" | "residual";
  alert_thresholds: number[];
};
export type FiscalYear = {
  id: string;
  name: string;
  start_date: string;
  end_date: string;
  status: "planning" | "open" | "closed";
  envelope_cents: number | null;
  allocated_cents: number;
  requested_cents: number;
  residual_cents: number | null;
  budgets: number;
};
export type CostCategory = {
  id: string;
  name: string;
  code: string | null;
  parent_id: string | null;
  nature: "capex" | "opex";
  sourcing: "internal" | "external";
  active: boolean;
};
export type FundingSource = { id: string; name: string; code: string | null; active: boolean };
export type FinOverview = {
  settings: FinSettings;
  fiscal_years: FiscalYear[];
  categories: CostCategory[];
  funding_sources: FundingSource[];
  import_fields: Record<string, string>;
  can_write: boolean;
};
export type BudgetLine = {
  id: string;
  cost_category_id: string;
  category: string;
  nature: string;
  org_unit_id: string | null;
  org_unit: string | null;
  funding_source_id: string | null;
  funding_source: string | null;
  period: string | null;
  amount_cents: number;
  effective_cents: number;
  pending_out_cents: number;
  note: string | null;
  /** Quanto costa la voce negli anni dopo quello del budget: `offset` 1 è il primo. */
  later: LaterAmount[];
};
export type LaterAmount = { offset: number; amount_cents: number };
export type BudgetKind = "requested" | "revised" | "forecast";
/** Finché la campagna è aperta le richieste dell'anno si confrontano: il budget resta in bozza. */
export type BudgetWaiting = {
  campaign_id: string;
  campaign: string;
  /** La gara è solo per i soldi di questo fondo; vuoto: per tutti i budget dell'anno. */
  fund_id: string;
  /** Quanto chiedono le altre richieste in gara per gli stessi soldi. */
  others_cents: number;
};
/** Che cosa ha deciso la campagna chiusa dell'anno per una richiesta. */
export type BudgetDecided = {
  campaign_id: string;
  campaign: string;
  /** I soldi in gara erano di questo fondo; vuoto: di tutto il budget dell'anno. */
  fund_id: string;
  /** Falso: la richiesta è rimasta fuori e gli importi sono zero. */
  inside: boolean;
  amount_cents: number;
  later_cents: number;
  asked_cents: number;
  /** Che cosa resta fuori, o perché non ora. */
  note: string;
};
export type Budget = {
  id: string;
  element_id: string;
  element_key: string;
  element_title: string;
  /** Riguarda un elemento riservato che chi guarda non vede: chiave, titolo e testi arrivano vuoti, gli importi no. */
  restricted?: boolean;
  fiscal_year_id: string;
  fiscal_year: string;
  kind: BudgetKind;
  version: number;
  status: "draft" | "submitted" | "approved" | "superseded" | "released";
  note: string;
  decision_note: string | null;
  based_on_id: string | null;
  total_cents: number;
  /** Negli anni dopo: si approva insieme, ma resta promesso finché Finanza non lo conferma. */
  later_cents: number;
  /** I nomi degli anni dopo, dal primo; solo leggendo un budget con le sue voci. */
  later_years?: string[];
  /** Il fondo o l'area che paga; solo leggendo un budget con le sue voci. */
  payer?: string;
  effective_cents: number;
  /** Tornato libero alla fine del lavoro: non è più nell'approvato. */
  returned_cents: number;
  approval_request_id: string | null;
  approval_status: string | null;
  /** Come si è chiusa l'ultima approvazione di una bozza. */
  last_outcome?: "rejected" | "deferred" | "withdrawn" | null;
  approved_by: string | null;
  approved_at: string | null;
  submitted_at: string | null;
  created_at: string;
  lines?: BudgetLine[];
  can_edit: boolean;
  pending_transfers: boolean;
  /** Nodo dell'albero dei budget da cui attinge (null = nessuno). */
  allocation_id?: string | null;
  /** Il nodo è stato proposto dall'unità richiedente, non scelto a mano. */
  allocation_auto?: boolean;
  waiting?: BudgetWaiting;
  /** L'importo presentato, se l'ultima firma lo ha ridotto. */
  presented_cents?: number | null;
  /** L'importo più basso indicato da chi sta per dare l'ultima firma. */
  approved_target_cents?: number | null;
  /** Perché si approva meno del presentato. */
  reduction_reason?: string | null;
};
export type LineInput = {
  cost_category_id: string;
  org_unit_id?: string | null;
  funding_source_id?: string | null;
  period?: string | null;
  amount_cents: number;
  note?: string | null;
};
export type Transfer = {
  id: string;
  from_line_id: string;
  to_line_id: string;
  from_element: string;
  to_element: string;
  /** Budget di un elemento riservato che chi guarda non vede. */
  from_restricted?: boolean;
  to_restricted?: boolean;
  from_category: string;
  to_category: string;
  fiscal_year: string;
  amount_cents: number;
  reason: string;
  status: "pending" | "approved" | "rejected";
  approval_request_id: string | null;
  created_by: string | null;
  created_at: string;
  decided_by: string | null;
  decided_at: string | null;
  decision_note: string | null;
};
/** Speso e impegnato oltre il budget approvato di una richiesta o di un progetto. */
export type BudgetOverrun = {
  element_id: string;
  element_key: string;
  element_title: string;
  currency: string;
  approved_cents: number;
  exposure_cents: number;
  over_cents: number;
  restricted?: boolean;
};
export type CostEntry = {
  /** Solo nella risposta alla creazione: con questa voce speso e impegnato superano il budget approvato. */
  budget_overrun?: BudgetOverrun;
  id: string;
  element_id: string;
  element_key: string;
  element_title: string;
  /** Riguarda un elemento riservato che chi guarda non vede: chiave, titolo e testi arrivano vuoti, gli importi no. */
  restricted?: boolean;
  cost_category_id: string;
  category: string;
  nature: string;
  org_unit: string | null;
  source: string;
  source_ref: string | null;
  entry_date: string;
  kind: "actual" | "committed";
  amount_cents: number;
  currency: string;
  amount_base_cents: number;
  fx_rate: number;
  capitalizable: boolean;
  description: string;
  supplier: string | null;
  member: string | null;
  hours: number | null;
  hourly_cents: number | null;
  import_run_id: string | null;
  created_at: string;
  /** Di una fattura: l'ordine che salda. */
  order_id: string | null;
  order_ref: string | null;
  order_supplier: string | null;
  /** Di un ordine: chiuso, già fatturato, ancora da fatturare. */
  order_closed: boolean;
  invoiced_base_cents: number;
  open_base_cents: number;
};
/** I soldi di un lavoro (richiesta e progetto insieme) in un esercizio. */
export type WorkMoney = {
  element_id: string;
  element_key: string;
  element_title: string;
  restricted?: boolean;
  is_project: boolean;
  /** La richiesta (o il progetto) su cui si chiede il budget. */
  budget_key: string;
  /** 0 = nessuna stima. */
  estimate_low_cents: number;
  estimate_high_cents: number;
  approved_cents: number;
  /** Tornato libero alla fine del lavoro: non è più nell'approvato. */
  returned_cents: number;
  pending_cents: number;
  ordered_cents: number;
  spent_cents: number;
  /** Negativo se il lavoro è oltre il suo budget. */
  left_cents: number;
  areas: string;
};
export type YearMoney = {
  fiscal_year_id: string;
  fiscal_year: string;
  currency: string;
  envelope_cents: number | null;
  spent_cents: number;
  ordered_cents: number;
  to_spend_cents: number;
  pending_cents: number;
  free_cents: number | null;
  works: WorkMoney[];
};
export type CostPage = {
  items: CostEntry[];
  next?: string;
  total_base_cents: number;
  count: number;
  actual_base_cents: number;
  committed_base_cents: number;
};
export type CostFilter = {
  element?: string;
  category?: string;
  kind?: string;
  source?: string;
  from?: string;
  to?: string;
  q?: string;
  /** Ordini con qualcosa da fatturare, o spese senza ordine. */
  view?: "open_orders" | "no_order";
  /** Le fatture di questi ordini (id separati da virgola). */
  orders?: string;
};
export type CostInput = {
  /** Con un ordine non servono: il lavoro e la categoria sono i suoi. */
  element?: string;
  cost_category_id?: string;
  order_id?: string | null;
  source?: string;
  source_ref?: string | null;
  entry_date: string;
  kind?: string;
  amount_cents: number;
  currency?: string;
  capitalizable?: boolean;
  description?: string;
  supplier?: string | null;
};
export type Rate = {
  id: string;
  member_id: string | null;
  member: string | null;
  role_key: string | null;
  hourly_cents: number;
  currency: string;
  valid_from: string;
  valid_to: string | null;
  note: string;
  uses: number;
};
export type RateInput = {
  member_id?: string | null;
  role_key?: string | null;
  hourly_cents: number;
  currency?: string;
  valid_from: string;
  valid_to?: string | null;
  note?: string;
};
export type WorkLog = {
  id: string;
  element_id: string;
  element_key: string;
  /** Riguarda un elemento riservato che chi guarda non vede: chiave, titolo e testi arrivano vuoti, gli importi no. */
  restricted?: boolean;
  member_id: string;
  member: string;
  work_date: string;
  hours: number;
  role_key: string | null;
  capitalizable: boolean;
  text: string | null;
  cost_base_cents: number | null;
  rate_kind: "member" | "role" | null;
  hourly_cents: number | null;
  rate_currency: string | null;
  fx_rate: number | null;
};
export type WorkLogInput = {
  element: string;
  member_id?: string;
  work_date: string;
  hours: number;
  role_key?: string | null;
  capitalizable?: boolean;
  text?: string | null;
};
export type ExchangeRate = { currency: string; valid_on: string; rate_to_base: number };
export type ImportMapping = {
  columns: Record<string, string>;
  delimiter?: string;
  date_format?: string;
  decimal?: string;
  defaults?: Record<string, string>;
};
export type ImportTarget = "cost_entries" | "work_logs";
export type ImportProfile = { id: string; name: string; target: string; mapping: ImportMapping; updated_at: string };
export type ImportRowError = { row: number; field?: string; message: string };
export type ImportPreviewRow = {
  row: number;
  element_key: string;
  entry_date: string;
  amount_cents: number;
  currency: string;
  amount_base_cents: number;
  category: string;
  kind: string;
  description: string;
  source_ref: string;
  duplicate: boolean;
  /** Il numero dell'ordine che la riga scala. */
  order_ref?: string;
  // Solo per le ore (target work_logs).
  person?: string;
  minutes?: number;
  activity_type?: string;
};
export type ImportRun = {
  id: string;
  target: ImportTarget;
  profile_id: string | null;
  profile: string | null;
  file_name: string;
  status: "preview" | "done" | "rolled_back" | "failed";
  rows_total: number;
  rows_ok: number;
  rows_error: number;
  rows_duplicate: number;
  errors: ImportRowError[];
  preview: ImportPreviewRow[];
  dry_run: boolean;
  created_by: string | null;
  created_at: string;
  finished_at: string | null;
  /** Che cosa toglie annullarla: solo nell'elenco, per chi può farlo. */
  undo?: {
    rows: number;
    amount_cents: number;
    first_day: string;
    last_day: string;
    closed_periods: string[];
    blocked: boolean;
  };
};
/** Che cosa cambia ricalcolando il costo delle ore, o eliminando una tariffa. */
export type RecostPreview = {
  changed_hours: number;
  uncosted_hours: number;
  before_cents: number;
  after_cents: number;
  closed_periods: string[];
};
export type FinTotals = {
  currency: string;
  estimate_low_cents: number | null;
  estimate_high_cents: number | null;
  estimate_currency: string;
  approved_cents: number | null;
  /** Tornato libero alla fine del lavoro: non è più nell'approvato. */
  returned_cents: number;
  pending_cents: number | null;
  actual_cents: number;
  committed_cents: number;
  capex_actual_cents: number;
  forecast_cents: number | null;
  forecast_source: "forecast" | "eac" | null;
  consumption_pct: number | null;
  /** (consuntivo + impegnato) sul budget approvato, in %; overrun_cents: di quanto insieme lo superano. */
  exposure_pct: number | null;
  overrun_cents: number | null;
  alert_thresholds: number[];
  by_category: {
    cost_category_id: string;
    category: string;
    nature: string;
    budget_cents: number;
    actual_cents: number;
    committed_cents: number;
  }[];
  by_month: { month: string; actual_cents: number; committed_cents: number }[];
  budgets: {
    id: string;
    fiscal_year: string;
    kind: BudgetKind;
    version: number;
    status: string;
    total_cents: number;
  }[];
  ev_enabled: boolean;
  can_see_details: boolean;
  can_edit: boolean;
};
export type EVSnapshot = {
  period_end: string;
  bac_cents: number;
  pv_cents: number;
  ev_cents: number;
  ac_cents: number;
  percent_complete: number;
  cpi: number | null;
  spi: number | null;
  eac_cents: number | null;
  vac_cents: number | null;
  manual: boolean;
  computed_at: string;
};
export type EVProject = {
  element_id: string;
  key: string;
  title: string;
  ev_enabled: boolean;
  ev_method: "percent_complete" | "milestones" | "work_packages" | null;
  percent_complete: number;
  baseline_budget_id: string | null;
  bac_cents: number;
  plan_start: string | null;
  plan_end: string | null;
  latest: EVSnapshot | null;
  snapshots?: EVSnapshot[];
  curve?: { date: string; pv_cents: number }[];
  can_edit: boolean;
};

const qs = (o: Record<string, string | undefined>) =>
  Object.entries(o)
    .filter(([, v]) => v)
    .map(([k, v]) => `${k}=${q(v!)}`)
    .join("&");

export const financeApi = {
  totals: (ref: string) => call<FinTotals>("GET", `/demand/requests/${q(ref)}/finance`),
  project: (ref: string) => call<EVProject>("GET", `/demand/requests/${q(ref)}/ev`),
  saveProject: (
    ref: string,
    p: { ev_enabled?: boolean; ev_method?: string; percent_complete?: number; baseline_budget_id?: string },
  ) => call<EVProject>("PUT", `/demand/requests/${q(ref)}/ev`, p),

  overview: () => call<FinOverview>("GET", "/finance/overview"),
  saveSettings: (s: Partial<FinSettings> & { clear_portfolio?: boolean }) =>
    call<FinSettings>("PUT", "/finance/settings", s),
  createFiscalYear: (f: { name: string; start_date: string; end_date: string; envelope_cents?: number | null }) =>
    call<FiscalYear>("POST", "/finance/fiscal-years", f),
  updateFiscalYear: (
    id: string,
    f: {
      name?: string;
      start_date?: string;
      end_date?: string;
      status?: string;
      envelope_cents?: number | null;
      clear_envelope?: boolean;
    },
  ) => call<FiscalYear>("PATCH", `/finance/fiscal-years/${q(id)}`, f),
  createCategory: (c: { name: string; code?: string; nature: string; sourcing: string }) =>
    call<CostCategory>("POST", "/finance/categories", c),
  updateCategory: (id: string, c: Partial<Omit<CostCategory, "id">>) =>
    call<CostCategory>("PATCH", `/finance/categories/${q(id)}`, c),
  createFundingSource: (name: string, code?: string) =>
    call<FundingSource>("POST", "/finance/funding-sources", { name, code }),
  /** Rinomina, ricodifica, disattiva o riattiva una fonte. */
  updateFundingSource: (id: string, p: { name?: string; code?: string; active?: boolean }) =>
    call<FundingSource>("PATCH", `/finance/funding-sources/${q(id)}`, p),
  exchangeRates: () => call<{ items: ExchangeRate[] }>("GET", "/finance/exchange-rates"),
  setExchangeRate: (x: ExchangeRate) => call<ExchangeRate>("PUT", "/finance/exchange-rates", x),
  deleteExchangeRate: (x: ExchangeRate) =>
    call<void>("DELETE", `/finance/exchange-rates/${q(x.currency)}/${q(x.valid_on)}`),

  budgets: (f: { fiscal_year?: string; element?: string; all?: boolean }) =>
    call<{ items: Budget[] }>(
      "GET",
      `/finance/budgets?${qs({ fiscal_year: f.fiscal_year, element: f.element, all: f.all ? "true" : undefined })}`,
    ),
  budget: (id: string) => call<Budget>("GET", `/finance/budgets/${q(id)}`),
  createBudget: (b: {
    element: string;
    fiscal_year_id: string;
    kind: BudgetKind;
    note?: string;
    lines?: LineInput[];
    allocation_id?: string | null;
  }) => call<Budget>("POST", "/finance/budgets", b),
  saveLines: (id: string, lines: LineInput[], note?: string) =>
    call<Budget>("PUT", `/finance/budgets/${q(id)}/lines`, { lines, note }),
  submitBudget: (id: string) => call<Budget>("POST", `/finance/budgets/${q(id)}/submit`),
  deleteBudget: (id: string) => call<void>("DELETE", `/finance/budgets/${q(id)}`),
  transfers: (fiscal_year?: string) => call<{ items: Transfer[] }>("GET", `/finance/transfers?${qs({ fiscal_year })}`),
  createTransfer: (t: { from_line_id: string; to_line_id: string; amount_cents: number; reason: string }) =>
    call<Transfer>("POST", "/finance/transfers", t),

  costs: (f: CostFilter, cursor?: string) => call<CostPage>("GET", `/finance/costs?${qs({ ...f, cursor })}`),
  createCost: (c: CostInput) => call<CostEntry>("POST", "/finance/costs", c),
  updateCost: (id: string, c: CostInput) => call<CostEntry>("PUT", `/finance/costs/${q(id)}`, c),
  /** Chiude un ordine che non riceverà altre fatture, o lo riapre. */
  setOrderClosed: (id: string, closed: boolean) => call<CostEntry>("PUT", `/finance/costs/${q(id)}/closed`, { closed }),
  works: (fiscal_year?: string, element?: string) =>
    call<YearMoney>("GET", `/finance/works?${qs({ fiscal_year, element })}`),
  deleteCost: (id: string) => call<void>("DELETE", `/finance/costs/${q(id)}`),
  workLogs: (element?: string) => call<{ items: WorkLog[] }>("GET", `/finance/work-logs?${qs({ element })}`),
  createWorkLog: (w: WorkLogInput) => call<WorkLog>("POST", "/finance/work-logs", w),
  deleteWorkLog: (id: string) => call<void>("DELETE", `/finance/work-logs/${q(id)}`),
  recompute: () => call<{ costed: number; without_rate: number }>("POST", "/finance/work-logs/recompute"),
  recomputePreview: (without_rate?: string) =>
    call<RecostPreview>("GET", `/finance/work-logs/recompute?${qs({ without_rate })}`),
  rates: () => call<{ items: Rate[] }>("GET", "/finance/rates"),
  createRate: (r: RateInput) => call<Rate>("POST", "/finance/rates", r),
  updateRate: (id: string, r: RateInput) => call<Rate>("PATCH", `/finance/rates/${q(id)}`, r),
  deleteRate: (id: string) => call<void>("DELETE", `/finance/rates/${q(id)}`),

  profiles: (target: ImportTarget = "cost_entries") =>
    call<{ items: ImportProfile[]; fields: Record<string, string> }>(
      "GET",
      `/finance/import-profiles?target=${target}`,
    ),
  saveProfile: (id: string | null, name: string, mapping: ImportMapping, target: ImportTarget = "cost_entries") =>
    id
      ? call<ImportProfile>("PUT", `/finance/import-profiles/${q(id)}`, { name, mapping })
      : call<ImportProfile>("POST", "/finance/import-profiles", { name, mapping, target }),
  deleteProfile: (id: string) => call<void>("DELETE", `/finance/import-profiles/${q(id)}`),
  imports: (target: ImportTarget = "cost_entries") =>
    call<{ items: ImportRun[] }>("GET", `/finance/imports?target=${target}`),
  importRun: (id: string) => call<ImportRun>("GET", `/finance/imports/${q(id)}`),
  previewImport: (i: { profile_id?: string; mapping?: ImportMapping; file_name: string; csv: string }) =>
    call<ImportRun>("POST", "/finance/imports", i),
  /** Le righe di un foglio Excel, senza salvarle. */
  readSheet: (file: File) => {
    const body = new FormData();
    body.append("file", file);
    return call<{ rows: string[][] }>("POST", "/finance/imports/sheet", body);
  },
  confirmImport: (id: string, csv: string, skip_errors: boolean) =>
    call<ImportRun>("POST", `/finance/imports/${q(id)}/confirm`, { csv, skip_errors }),
  rollbackImport: (id: string) => call<ImportRun>("POST", `/finance/imports/${q(id)}/rollback`),
};
// Valutazioni con questionari (piano, passo 4): tipi, modelli
// versionati, valutazioni di richieste e impatti, compilazione ed esame.
// ---------------------------------------------------------------------

export type ReviewOutcome = { key: string; label: string; polarity: "positive" | "conditional" | "negative" };
/** Ambito di un tipo di valutazione: la richiesta o ogni impatto, il progetto o ogni work package. */
export type ReviewScope = "request" | "impact" | "project" | "work_package";
/** Una voce dei campi di uscita: da dove si prende il valore, in quale campo si scrive, come si traduce. */
export type ReviewOutputField = { source: string; field: string; map?: Record<string, string> };
export type ReviewType = {
  id: string;
  key: string;
  name: string;
  description: string;
  /** L'unità dell'albero che valuta (di solito un team). */
  unit_id: string;
  /** Codice dell'unità, o il suo id se non ne ha. */
  unit_key: string;
  unit: string;
  unit_lead: string | null;
  unit_members: number;
  scope: ReviewScope;
  template_key: string;
  template: string | null;
  template_version: number | null;
  mandatory: boolean;
  outcomes: ReviewOutcome[];
  deciders: "team" | "lead";
  owner_roles: string[];
  /** Giorni lavorativi per esaminare, per il sollecito e per l'escalation (nessuna se vuoto). */
  sla_days: number;
  reminder_days: number;
  escalation_days: number | null;
  /** Giorni lavorativi di chi compila, dall'apertura; vuoto = nessun termine. */
  compile_days: number | null;
  /** Dopo quanti giorni lavorativi di ritardo si avvisano anche i ruoli di watch_roles; vuoto = nessuno in più. */
  watch_days: number | null;
  watch_roles: string[];
  /** Cosa scrive la valutazione sull'elemento quando si conclude (internal/modules/reviews/exits.go). */
  output_fields: ReviewOutputField[];
  archived: boolean;
  /** La persona può modificare questo tipo (permesso, responsabile dell'area o del team). */
  can_edit?: boolean;
};
export type TemplateVersion = {
  id: string;
  key: string;
  version: number;
  status: "draft" | "published" | "superseded";
  name: string;
  notes: string;
  created_at: string;
  published_at: string | null;
  published_by: string | null;
  reviews: number;
  definition?: QDefinition;
};
export type QTemplate = {
  key: string;
  name: string;
  current: TemplateVersion | null;
  draft: TemplateVersion | null;
  draft_problems?: Problem[];
  versions: TemplateVersion[];
  can_edit: boolean;
};
/** Regola di un processo che apre un tipo di valutazione («Quando si apre»). */
export type ReviewTrigger = {
  review_type: string;
  process_key: string;
  process_name: string;
  item_type: string;
  rule_key: string;
  rule_name: string;
  on: string;
  when?: string;
  action_when?: string;
};
export type ReviewConfig = {
  types: ReviewType[];
  triggers?: ReviewTrigger[];
  templates: QTemplate[];
  outcomes_default: ReviewOutcome[];
  can_edit: boolean;
};
export type ReviewSummary = {
  dispute_open?: boolean;
  id: string;
  key: string;
  title: string;
  type_key: string;
  type_name: string;
  scope: ReviewScope;
  mandatory: boolean;
  team: string;
  stage: string;
  state: string;
  state_category: string;
  request_key: string;
  request_title: string;
  impact_key: string | null;
  application: string | null;
  due_on: string | null;
  paused: boolean;
  late_days: number;
  outcome_label: string | null;
  outcome_polarity: ReviewOutcome["polarity"] | null;
  required_total: number;
  required_missing: number;
  superseded: boolean;
  created_at: string;
  role?: "compile" | "team" | "dispute";
  /** Valutazione di un progetto: request_* sono il progetto, impact_key il work package. */
  on_project?: boolean;
};
export type ElementReviews = {
  items: ReviewSummary[];
  types: { key: string; name: string; scope: ReviewScope; team: string; mandatory: boolean }[];
  impacts: { id: string; key: string; application: string }[];
  facts: Record<string, unknown>;
};
export type ReviewPrescription = {
  id: string;
  source: "rule" | "manual";
  rule_key: string | null;
  text: string;
  category: string;
  status: "proposed" | "accepted" | "rejected";
  created_by: string | null;
  created_at: string;
  decided_by: string | null;
};
/** Requisito proposto da una regola del questionario; diventa un requisito alla chiusura della valutazione. */
export type ReviewRequirementProposal = {
  rule_key: string;
  title: string;
  text: string;
  category: string;
  method: "manual" | "evidence" | "pentest" | "audit";
  check: string | null;
  /** Chiave del requisito creato (vuota finché la valutazione non si chiude). */
  requirement: string | null;
};
export type ReviewAnswer = {
  value: unknown;
  by: string | null;
  at: string;
  source: "manual" | "prefill" | "ai";
  ai?: { proposal: string; edited?: boolean };
};
/** Fonte di una proposta dell'AI per una risposta (internal/modules/reviews/ai_proposals.go). */
export type ReviewAISource = {
  kind: "answer" | "similar" | "page" | "fact" | "attachment";
  key?: string;
  title?: string;
  question?: string;
  detail?: string;
};
export type ReviewAIConfidence = "alta" | "media" | "bassa" | "nessuna";
/** Proposta dell'AI in attesa: la vede solo chi l'ha chiesta. value null = nessuna fonte. */
export type ReviewAIProposal = {
  id: string;
  question: string;
  value: unknown;
  sources: ReviewAISource[];
  reason: string;
  confidence: ReviewAIConfidence;
  created_at: string;
};
export type ReviewDossierEntry = {
  key: string;
  name: string;
  source: "project" | "work_package" | "request" | "impact" | "application" | "none";
  ref?: { key: string; title?: string } | null;
  value: unknown;
  empty: boolean;
  writable: boolean;
  differs: boolean;
  fill: boolean;
};
export type ReviewView = {
  review: {
    id: string;
    key: string;
    title: string;
    type_key: string;
    type_name: string;
    scope: ReviewScope;
    mandatory: boolean;
    team_id: string;
    team: string;
    deciders: "team" | "lead";
    stage: string;
    request: { id: string; key: string; title: string };
    impact: { id: string; key: string; title: string } | null;
    /** Valutazione di un progetto: request è il progetto, impact il work package. */
    on_project?: boolean;
    application: string | null;
    submitted_at: string | null;
    due_on: string | null;
    paused: boolean;
    late_days: number;
    outcome: string | null;
    outcome_label: string | null;
    outcome_polarity: ReviewOutcome["polarity"] | null;
    decision_note: string;
    decided_at: string | null;
    decided_by: string | null;
    superseded_by: string | null;
    opened_by_rule: string | null;
    template_key: string;
    template_version: number;
    template_current_version: number | null;
  };
  element: Element;
  transitions: TransitionView[];
  phases: State[];
  process: ProcessRef | null;
  stakeholders: Stakeholder[];
  template: QDefinition;
  answers: Record<string, ReviewAnswer>;
  facts: Record<string, unknown[]>;
  evaluation: QEvaluation;
  assignments: { section: string; member_id: string; name: string }[];
  prescriptions: ReviewPrescription[];
  requirement_proposals: ReviewRequirementProposal[];
  catalog_proposals: { rule_key: string; catalog: string; baselines: string[]; items: string[] }[];
  dossier: Record<string, ReviewDossierEntry>;
  revisit: {
    at: string;
    reasons: {
      key: string;
      name: string;
      question: string;
      element: string;
      before: unknown;
      after: unknown;
      at: string;
    }[];
  } | null;
  /** Il disaccordo sull'esito, aperto o deciso (internal/modules/reviews/disagreement.go). */
  dispute: {
    at: string;
    by: string | null;
    note: string;
    open: boolean;
    who?: string;
    by_admin?: boolean;
    decision?: "confirmed" | "changed";
    decision_note?: string;
    decided_at?: string | null;
    decided_by?: string | null;
    previous_label?: string;
  } | null;
  outcomes: ReviewOutcome[];
  attachments: { id: string; name: string; size: number }[];
  can: {
    clear_revisit?: boolean;
    dispute?: boolean;
    decide_dispute?: boolean;
    answer_all: boolean;
    sections: string[];
    assign: boolean;
    prescribe: boolean;
    decide: boolean;
    conflict?: boolean;
    is_team: boolean;
    is_owner: boolean;
    read_only_reason?: string;
    /** Chi agisce nello stadio («il team Sicurezza: Giulia Sala»), per chi non può agire. */
    who?: string;
    /** Chi guarda agisce solo d'ufficio, da amministratore (internal/modules/reviews/gate_summary.go). */
    by_admin?: boolean;
    /** Il team che esamina e decide, in parole. */
    team_who?: string;
  };
  /** Domande da guardare con attenzione: score (cambiano il punteggio), rules (generano prescrizioni o requisiti). */
  highlights?: Record<string, ("score" | "rules")[]>;
  ai_proposals?: ReviewAIProposal[];
};
export type AnswerHistory = {
  id: number;
  question: string;
  value: unknown;
  source: string;
  ai_edited?: boolean;
  by: string | null;
  at: string;
};
export type ReviewTypeInput = Partial<{
  key: string;
  name: string;
  description: string;
  unit_id: string;
  scope: string;
  template_key: string;
  mandatory: boolean;
  sla_days: number;
  reminder_days: number;
  escalation_days: number;
  outcomes: ReviewOutcome[];
  deciders: string;
  owner_roles: string[];
  output_fields: ReviewOutputField[];
  archived: boolean;
}>;

/** Conteggio della inbox delle valutazioni per il menu; il resto dell API delle valutazioni è in reviewsApi.ts (caricato con le pagine). */
export const reviewInbox = (limit?: number) =>
  call<{ compile: ReviewSummary[]; team: ReviewSummary[]; dispute?: ReviewSummary[]; more: boolean }>(
    "GET",
    `/reviews/inbox${limit ? `?limit=${limit}` : ""}`,
  );

// Requisiti: celle da verificare per il numero nel menu; il resto
// dell'API dei requisiti è in requirementsApi.ts (caricato con le pagine).
export type VerifyItem = {
  requirement_id: string;
  requirement_key: string;
  title: string;
  category: string;
  scope: "project" | "application";
  impact_key: string;
  application: string;
  team: string;
  request_key: string;
  request_title: string;
  implemented_by: string | null;
  since: string;
};
export const requirementInbox = (limit?: number) =>
  call<{ items: VerifyItem[]; more: boolean }>("GET", `/requirements/inbox${limit ? `?limit=${limit}` : ""}`);
// Linguaggio di query: autocompletamento e campi (piano, passo 16)
// ---------------------------------------------------------------------

export type QueryErrorInfo = { message: string; pos: number; end: number };
export type Suggestion = {
  kind: "field" | "value" | "keyword" | "operator" | "sort" | "direction";
  label: string;
  insert: string;
  detail?: string;
};
export type Suggestions = {
  from: number;
  to: number;
  context: "field" | "value" | "sort" | "direction";
  field?: string;
  items: Suggestion[];
  error?: QueryErrorInfo;
};
export type QueryField = {
  key: string;
  name: string;
  label: string;
  kind: string;
  source: "system" | "module" | "custom";
  data_type?: string;
  sortable: boolean;
  multi?: boolean;
  options?: { id: string; name: string; color?: string }[];
  /** Tipi a cui il campo si applica (assente = tutti). */
  types?: string[];
};

export const queryApi = {
  suggest: (query: string, pos: number, signal?: AbortSignal) =>
    fetch(`/api/v1/query/suggest?q=${q(query)}&pos=${pos}`, { credentials: "same-origin", signal }).then(
      async (res) => {
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new ApiError(res.status, data.code ?? "unknown", data.detail ?? res.statusText);
        const out = data as Suggestions;
        return { ...out, items: out.items ?? [] }; // un server vecchio può mandare null
      },
    ),
  fields: () => call<{ items: QueryField[] }>("GET", "/query/fields"),
};

// ---------------------------------------------------------------------
// Editor visuale dei processi: metadati, catalogo, validazione dal vivo.
// ---------------------------------------------------------------------

export type FactInfo = {
  /** L’elenco suggerisce valori comuni ma sono ammessi anche nomi personalizzati. */
  openValues?: boolean;
  key: string;
  name: string;
  kind: "text" | "number" | "bool" | "date" | "presence";
  example?: string;
  values?: string[];
  /** Nome leggibile dei valori che sono codici (codice → nome), nella lingua di chi legge. */
  value_names?: Record<string, string>;
  /** Altri modi di scrivere un valore che il server riconosce oltre a `values`: non si propongono. */
  aliases?: string[];
  source: "base" | "module" | "field" | "role" | "element" | "question";
  /** Fuori contesto (es. un ruolo che nessun elemento del tipo usa): si vede in modalità avanzata. */
  advanced?: boolean;
  /** Lo scrive una persona: si può chiedere come obbligatorio. */
  input?: boolean;
  /** Lo alimenta un modulo spento. */
  off?: boolean;
};
export type ActionField = { key: string; name: string; kind: string; required?: boolean; help?: string };
export type ActionSchema = {
  kind: string;
  name: string;
  description?: string;
  fields: ActionField[];
  one_of?: string[];
  /** È di un modulo spento: non ha effetto. */
  off?: boolean;
};
export type NamedKey = { key: string; name: string };
export type PolicyInfo = { id: string; name: string; stage: string; type?: string; outcomes: Record<string, string> };
export type ProcessMeta = {
  type: NamedKey;
  module: string;
  roles: NamedKey[];
  groups: NamedKey[];
  checks: string[];
  policies: PolicyInfo[];
  facts: FactInfo[];
  sample?: string;
  actions: ActionSchema[];
  /** Automazioni: campi del tipo (eventi «change:», azione set_field); kind = tipo di dato (string, date, enum…). */
  fields?: MetaField[];
  /** Date dell'elemento per gli eventi «at:<data>:<±giorni>» (es. «scadenza», «campo.fine»). */
  dates?: DateSourceInfo[];
  /** Tipi di elemento e relazioni (azione create_linked; name = nome in avanti). */
  types?: NamedKey[];
  relations?: NamedKey[];
  /** Nomi dei webhook configurati (azione webhook). */
  webhooks?: string[];
  spaces?: NamedKey[];
  /** Segnaposto fissi dei modelli di testo ({{titolo}}, {{chiave}}…). */
  templates?: string[];
  /** Che cosa può essere una fase di questo tipo per il programma; names = nomi di fase da cui si ricava se nessuna lo dichiara. */
  meanings?: { key: string; names: string[] }[];
  /** Fasi che il programma cerca per nome: non si rinominano e non si tolgono. */
  fixed_phases?: string[];
};
export type MetaField = { key: string; name: string; kind: string; multi?: boolean };
export type DateSourceInfo = { key: string; name: string; source: "base" | "field" | "module" };
/** Anteprima di una regola: per «at:» i prossimi `days` giorni, per «every:» il prossimo giro, per gli altri eventi oggi. */
export type RulePreview = {
  ok: boolean;
  error?: string;
  matched: number;
  total: number;
  truncated?: boolean;
  items: { key: string; title: string }[];
  event: { kind: string; phase?: string; field?: string; date?: string; offset?: number; weekday?: number };
  /** Finestra dell'anteprima (giorni AAAA-MM-GG nel fuso del tenant). */
  from?: string;
  to?: string;
};
export type RuleRunItem = {
  element_key: string;
  element_title: string;
  occurrence: string;
  version: number;
  status: "ok" | "error" | "skipped";
  note?: string;
  fired_at: string;
};
export type AutomationSettings = { enabled: boolean; run_hour: number; max_per_run: number };
/** Esito di un'esecuzione nel registro delle automazioni. */
export type AutomationOutcome = "applied" | "not_applied" | "error";
/** Una riga del registro delle esecuzioni delle automazioni (docs/development/automations.md). */
export type AutomationRun = {
  id: number;
  at: string;
  rule_key: string;
  rule_name: string;
  event: string;
  process_key?: string;
  process_name?: string;
  version?: number;
  element_key: string;
  element_title: string;
  occurrence?: string;
  status: AutomationOutcome;
  note?: string;
  system: boolean;
  actor?: string;
};
export type AutomationRunFilter = {
  status?: AutomationOutcome | "problems";
  process?: string;
  days?: number;
  before?: number;
  limit?: number;
};
export type ProcessBundle = {
  format: string;
  key: string;
  name: string;
  description?: string;
  type: string;
  priority: number;
  applies_when?: string;
  notes?: string;
  definition: Definition;
};
export type CatalogType = { key: string; name: string; module: string; processes: number };
export type ProcessCatalog = { types: CatalogType[]; starters: ProcessBundle[] };
export type NewProcess = {
  key: string;
  name: string;
  type: string;
  description?: string;
  priority?: number;
  applies_when?: string;
  copy_from?: string;
};

export const processEditorApi = {
  meta: (ref: string) => call<ProcessMeta>("GET", `/processes/${q(ref)}/meta`),
  rulePreview: (p: { type: string; on: string; condition: string; days: number }) =>
    call<RulePreview>("POST", "/rules/preview", p),
  ruleRuns: (ref: string, rule: string, limit = 50) =>
    call<{ items: RuleRunItem[] }>("GET", `/processes/${q(ref)}/rules/${q(rule)}/runs?limit=${limit}`),
  automationSettings: () => call<AutomationSettings>("GET", "/automation/settings"),
  setAutomationSettings: (s: AutomationSettings) => call<AutomationSettings>("PUT", "/automation/settings", s),
  automationRuns: (f: AutomationRunFilter = {}) => {
    const qs = new URLSearchParams();
    for (const [k, v] of Object.entries(f)) if (v !== undefined && v !== "" && v !== 0) qs.set(k, String(v));
    const tail = qs.toString();
    return call<{ items: AutomationRun[]; more: boolean }>("GET", `/automation/runs${tail ? `?${tail}` : ""}`);
  },
  catalog: () => call<ProcessCatalog>("GET", "/process-catalog"),
  check: (ref: string, definition: Definition) =>
    call<{ problems: Problem[]; moving?: PhaseMove[] }>("POST", `/processes/${q(ref)}/check`, { definition }),
  create: (p: NewProcess) => call<ProcessInfo>("POST", "/processes", p),
};

// ---------------------------------------------------------------------
// Organizzazione e budget gerarchico (docs/budget-api.md). Solo tipi e chiamate:
// le pagine arrivano a parte. Gli importi sono centesimi nella valuta base.
// ---------------------------------------------------------------------
export type OrgRole = "manager" | "finance_ref" | "member";
export type OrgKind = "company" | "division" | "department" | "team" | "program" | "supplier";

export type OrgUnitNode = {
  id: string;
  name: string;
  parent_id: string | null;
  kind: OrgKind;
  code: string | null;
  manager_id: string | null;
  manager_name: string | null;
  archived: boolean;
  /** Profondità nell'albero (0 = in cima); l'elenco è già in ordine di visita. */
  depth: number;
  /** Solo per i programmi: dopo questa data il programma si chiude. */
  expires_on: string | null;
  /** «Società › Divisione › Reparto». */
  path: string;
  members: number;
  children: number;
  /** Chi non ha incarichi sull'unità: niente, la sintesi pubblicata o tutto in lettura. */
  visibility: UnitVisibility;
  /** Ruolo di chi fa parte dell'unità (anche sulle sotto-unità); null = nessuno. */
  member_role_id: string | null;
  member_role_name: string | null;
};
export type UnitVisibility = "restricted" | "summary" | "open";
export type OrgUnitInput = {
  name?: string;
  parent_id?: string;
  kind?: OrgKind;
  /** Stringa vuota = toglie il codice. */
  code?: string;
  /** Stringa vuota = toglie il responsabile. */
  manager_id?: string;
  /** Solo per i programmi; stringa vuota = senza scadenza. */
  expires_on?: string;
  archived?: boolean;
  visibility?: UnitVisibility;
  /** Stringa vuota = nessun ruolo d'appartenenza. */
  member_role_id?: string;
};
/** Che cosa contiene un'unità, da leggere prima di archiviarla; budgets è vuoto per chi non legge i conti. */
export type UnitContents = {
  children: string[];
  open_work: number;
  budgets: { period: string; amount_cents: number }[];
};
export type OrgMember = { member_id: string; name: string; email: string; role: OrgRole };
export type OrgPerson = {
  member_id: string;
  name: string;
  email: string;
  units: { unit_id: string; name: string; path: string; role: OrgRole }[];
};
export type OrgImportRow = {
  line: number;
  action: "create" | "update" | "unchanged" | "error";
  code: string;
  name: string;
  parent: string;
  message?: string;
};
export type OrgImportReport = {
  sha256: string;
  rows: OrgImportRow[];
  create: number;
  update: number;
  unchanged: number;
  errors: number;
  applied: boolean;
};

export type BudgetGranularity = "year" | "semester" | "quarter" | "month";
export type EndPolicy = "return" | "carry" | "lapse";
export type BudgetSettings = {
  period_granularity: BudgetGranularity;
  end_policy: EndPolicy;
  /** null = nessuna soglia: gli spostamenti della finanza valgono subito, per qualunque importo. */
  transfer_threshold_cents: number | null;
  transfer_body_kind: "investment_committee" | "steering" | "architecture_board" | "cab" | "other" | "finance";
  free_allocation: boolean;
  warn_days: number;
};
export type BudgetSettingsInput = Partial<Omit<BudgetSettings, "transfer_threshold_cents">> & {
  transfer_threshold_cents?: number;
  clear_threshold?: boolean;
};

export type PeriodStatus = "planning" | "open" | "closing" | "closed";
export type BudgetPeriod = {
  id: string;
  fiscal_year_id: string;
  fiscal_year: string;
  name: string;
  ordinal: number;
  start_date: string;
  end_date: string;
  status: PeriodStatus;
  closed_at: string | null;
  /** Giorni alla fine; null se il periodo è chiuso o già finito. */
  days_to_close: number | null;
  /** Id della radice (il plafond del periodo): solo la finanza la vede. */
  root_id: string | null;
};

export type AllocationNumbers = {
  allocated_cents: number;
  distributed_cents: number;
  reserve_cents: number;
  /** Budget approvati; `committed_cents` conta in più le spese che nessun budget copre. */
  approved_cents: number;
  committed_cents: number;
  orders_cents: number;
  spent_cents: number;
  residual_cents: number;
  forecast_cents: number;
  /** Budget mandati in approvazione e non ancora decisi. */
  pending_cents: number;
  /** Già promessi per questo periodo a lavori degli anni prima, da confermare. */
  promised_cents: number;
};
export type AllocationNode = AllocationNumbers & {
  id: string;
  period_id: string;
  parent_id: string | null;
  kind: "root" | "unit" | "fund" | "element";
  org_unit_id: string | null;
  fund_id: string | null;
  element_id: string | null;
  label: string;
  unit_code: string | null;
  manager_name: string | null;
  nature: "capex" | "opex" | null;
  funding_source_id: string | null;
  cost_category_id: string | null;
  end_policy: EndPolicy | null;
  note: string;
  archived: boolean;
  depth: number;
  children: number;
  can_allocate: boolean;
  can_edit: boolean;
  /** Stanziamento di una richiesta riservata che chi guarda non vede. */
  restricted?: boolean;
  budgets?: NodeBudget[];
};
/** Budget di progetto che attinge da un nodo: `committed_cents` è il totale se approvato (non previsione), altrimenti 0. */
export type NodeBudget = {
  id: string;
  kind: BudgetKind;
  version: number;
  status: string;
  total_cents: number;
  element_key: string;
  element_title: string;
  /** Riguarda un elemento riservato che chi guarda non vede: chiave, titolo e testi arrivano vuoti, gli importi no. */
  restricted?: boolean;
  committed_cents: number;
};
/** Un budget approvato che nessuna area paga ancora. */
export type UnassignedBudget = {
  id: string;
  kind: BudgetKind;
  version: number;
  element_key: string;
  element_title: string;
  restricted?: boolean;
  total_cents: number;
};
export type BudgetTree = {
  periods: BudgetPeriod[];
  period_id?: string;
  items: AllocationNode[];
  /** I totali dell'esercizio: solo per chi legge la finanza. */
  year?: { unassigned_cents: number; unassigned: UnassignedBudget[] } | null;
};
/** L'importo di un'area o di un fondo: lo stanziamento se c'è già, altrimenti l'unità o il fondo. */
export type AreaAmountInput = {
  fund_id?: string;
  allocation_id: string;
  org_unit_id: string;
  amount_cents: number;
  nature: "" | "capex" | "opex";
};
export type AreasResult = { period: BudgetPeriod; notified: string[]; without_manager: string[] };
export type AllocationMovement = {
  id: string;
  kind: "initial" | "allocate" | "transfer" | "return" | "carry" | "lapse" | "adjust";
  /** Con segno: effetto sullo stanziato del nodo. */
  amount_cents: number;
  counterpart_id: string | null;
  counterpart: string | null;
  batch_id: string;
  closure_id: string | null;
  transfer_id: string | null;
  approval_request_id: string | null;
  reason: string;
  created_by: string | null;
  created_at: string;
  /** Stanziato del nodo dopo il movimento. */
  balance_cents: number;
};

export type ClosureLine = {
  allocation_id: string;
  label: string;
  depth: number;
  kind: "root" | "unit" | "element";
  policy: EndPolicy;
  policy_source: "tenant" | "node";
  allocated_cents: number;
  committed_cents: number;
  remainder_cents: number;
  return_cents: number;
  carry_cents: number;
  lapse_cents: number;
  /** Ordini ancora da fatturare e soldi oltre il budget: la chiusura non li tocca. */
  open_orders_cents: number;
  over_cents: number;
};
export type ClosurePreview = {
  period_id: string;
  next_period_id: string | null;
  next_period: string | null;
  default_policy: EndPolicy;
  lines: ClosureLine[];
  return_cents: number;
  carry_cents: number;
  lapse_cents: number;
  open_commitments: number;
  /** Ci sono soldi da passare al periodo dopo, ma il periodo dopo non c'è. */
  next_period_missing: boolean;
  /** C'è un riporto: la conferma richiede approve_carry. */
  needs_approval: boolean;
  can_confirm: boolean;
  /** Le decisioni sui soldi del periodo che la chiusura lascia a metà. */
  open_decisions: OpenDecision[];
};
/** Budget o spostamento in approvazione, o promessa di un anno prima da confermare. */
export type OpenDecision = {
  kind: "budget" | "transfer" | "promise";
  work: string;
  /** L'area o il fondo che paga; `towards` chi riceve, per gli spostamenti. */
  place: string;
  towards: string;
  amount_cents: number;
};
export type PeriodClosure = {
  id: string;
  period_id: string;
  next_period_id: string | null;
  status: "confirmed" | "undone";
  return_cents: number;
  carry_cents: number;
  lapse_cents: number;
  created_at: string;
  undone_at: string | null;
  /** Il codice del motivo per cui non si annulla più; vuoto se si può. */
  undo_blocked: "" | "validation.finance.next_period_closed" | "validation.finance.next_period_has_allocations";
};

export type AllocationTransfer = {
  id: string;
  period_id: string;
  from_allocation_id: string;
  to_allocation_id: string;
  from: string;
  to: string;
  amount_cents: number;
  reason: string;
  status: "pending" | "approved" | "rejected" | "cancelled";
  approval_kind: "none" | "manager" | "body";
  approver_member_id: string | null;
  approval_request_id: string | null;
  /** L'elemento su cui si decide l'approvazione, se sposta soldi da o verso una richiesta o un progetto. */
  approval_element: string | null;
  /** Tra due aree, in attesa: chi decide e cosa può fare chi guarda (si decide nel budget per area). */
  approval?: ApprovalRequest & { can_withdraw?: boolean; can_remind?: boolean };
  created_by: string | null;
  created_at: string;
  decided_at: string | null;
  decision_note: string | null;
};
export type ElementAllocation = {
  id: string;
  period_id: string;
  period: string;
  allocated_cents: number;
  fiscal_year: string;
  fiscal_year_id: string;
  period_status: PeriodStatus;
  start_date: string;
  end_date: string;
  /** Nodi sopra, dalla radice, tra quelli che chi chiama vede. */
  path: string[];
  others_cents: number;
  /** Stanziato meno ciò che impegnano gli altri budget approvati (può essere negativo). */
  available_cents: number;
  /** Totale del budget indicato nel periodo del nodo (0 senza budget). */
  mine_cents: number;
  linked: boolean;
  /** «element»: il nodo del progetto; «unit»: il nodo di un'unità (proposto dall'unità richiedente). */
  kind: "element" | "unit";
  /** Nome dell'unità, per i nodi di unità. */
  label: string;
  /** Quanto del nodo è già dato ai nodi sotto (non resta ai budget diretti). */
  distributed_cents: number;
  /** È il nodo che si propone: l'unità richiedente, o la prima sopra di lei che ne ha uno. */
  proposed: boolean;
};
export type ElementAllocations = {
  items: ElementAllocation[];
  linked_id: string | null;
  linked_hidden: boolean;
  /** Perché non c'è un nodo proposto: la richiesta non ha unità, nessun nodo adatto, o il nodo non ha abbastanza residuo. */
  auto_reason: "" | "no_unit" | "no_node" | "no_room";
  /** Il nodo collegato è stato proposto dall'unità richiedente. */
  auto: boolean;
};

export const orgApi = {
  units: (f: { q?: string; limit?: number; archived?: boolean } = {}) =>
    call<{ items: OrgUnitNode[] }>(
      "GET",
      `/org/units?${qs({ q: f.q, limit: f.limit ? String(f.limit) : undefined, archived: f.archived ? "1" : undefined })}`,
    ),
  createUnit: (u: OrgUnitInput) => call<OrgUnitNode>("POST", "/org/units", u),
  updateUnit: (id: string, u: OrgUnitInput) => call<OrgUnitNode>("PATCH", `/org/units/${q(id)}`, u),
  /** parent_id vuoto = in cima. */
  moveUnit: (id: string, parent_id: string) => call<OrgUnitNode>("POST", `/org/units/${q(id)}/move`, { parent_id }),
  members: (id: string) => call<{ items: OrgMember[] }>("GET", `/org/units/${q(id)}/members`),
  contents: (id: string) => call<UnitContents>("GET", `/org/units/${q(id)}/contents`),
  setMember: (unit: string, member: string, role: OrgRole) =>
    call<{ items: OrgMember[] }>("PUT", `/org/units/${q(unit)}/members/${q(member)}`, { role }),
  removeMember: (unit: string, member: string) => call<void>("DELETE", `/org/units/${q(unit)}/members/${q(member)}`),
  people: (f: { q?: string; limit?: number } = {}) =>
    call<{ items: OrgPerson[] }>("GET", `/org/people?${qs({ q: f.q, limit: f.limit ? String(f.limit) : undefined })}`),
  importPreview: (csv: string, delimiter?: string) =>
    call<OrgImportReport>("POST", "/org/import/preview", { csv, delimiter }),
  importConfirm: (csv: string, sha256: string, delimiter?: string) =>
    call<OrgImportReport>("POST", "/org/import/confirm", { csv, sha256, delimiter }),
};

export const budgetApi = {
  settings: () => call<BudgetSettings>("GET", "/budget/settings"),
  saveSettings: (s: BudgetSettingsInput) => call<BudgetSettings>("PUT", "/budget/settings", s),
  periods: (fiscal_year_id?: string) =>
    call<{ items: BudgetPeriod[] }>("GET", `/budget/periods?${qs({ fiscal_year_id })}`),
  generatePeriods: (fiscal_year_id: string, granularity?: BudgetGranularity) =>
    call<{ items: BudgetPeriod[] }>(
      "POST",
      `/budget/fiscal-years/${q(fiscal_year_id)}/periods`,
      granularity ? { granularity } : undefined,
    ),
  /** Budget dell'anno e importi delle aree insieme; `assign` apre il periodo e avvisa chi guida le aree. */
  /** `redivide`: rifà la divisione di un anno assegnato che nessuno ha ancora usato, senza la soglia degli spostamenti. */
  saveAreas: (
    period_id: string,
    a: { envelope_cents?: number; areas: AreaAmountInput[]; assign?: boolean; redivide?: boolean },
  ) => call<AreasResult>("PUT", `/budget/periods/${q(period_id)}/areas`, a),
  /** Altri soldi per un'area, a chi sta sopra: valgono dopo il suo sì. */
  askMoney: (allocation_id: string, amount_cents: number, reason: string) =>
    call<AllocationTransfer>("POST", `/budget/allocations/${q(allocation_id)}/ask`, { amount_cents, reason }),
  closePreview: (period_id: string) => call<ClosurePreview>("GET", `/budget/periods/${q(period_id)}/close-preview`),
  startClosing: (period_id: string) => call<BudgetPeriod>("POST", `/budget/periods/${q(period_id)}/start-closing`),
  closePeriod: (period_id: string, approve_carry = false) =>
    call<PeriodClosure>("POST", `/budget/periods/${q(period_id)}/close`, { approve_carry }),
  undoClose: (period_id: string) => call<BudgetPeriod>("POST", `/budget/periods/${q(period_id)}/undo-close`),
  closures: (period_id: string) => call<{ items: PeriodClosure[] }>("GET", `/budget/periods/${q(period_id)}/closures`),

  tree: (period_id?: string) => call<BudgetTree>("GET", `/budget/tree?${qs({ period_id })}`),
  node: (id: string) => call<AllocationNode>("GET", `/budget/allocations/${q(id)}`),
  patchNode: (
    id: string,
    p: { end_policy?: EndPolicy | ""; note?: string; archived?: boolean; cost_category_id?: string },
  ) => call<AllocationNode>("PATCH", `/budget/allocations/${q(id)}`, p),
  movements: (id: string) => call<{ items: AllocationMovement[] }>("GET", `/budget/allocations/${q(id)}/movements`),

  transfers: (period_id?: string) =>
    call<{ items: AllocationTransfer[] }>("GET", `/budget/transfers?${qs({ period_id })}`),
  requestTransfer: (t: {
    from_allocation_id: string;
    to_allocation_id?: string;
    /** Al posto di `to_allocation_id`: un fondo che in questo periodo non ha ancora soldi. */
    to_fund_id?: string;
    amount_cents: number;
    /** Obbligatorio solo se qualcuno deve decidere. */
    reason?: string;
  }) => call<AllocationTransfer>("POST", "/budget/transfers", t),
  /** Nodi compatibili: per un elemento (id o chiave) e un esercizio, oppure per un budget (`budget_id`). */
  elementAllocations: (f: { element_id?: string; fiscal_year_id?: string; budget_id?: string }) =>
    call<ElementAllocations>("GET", `/budget/element-allocations?${qs(f)}`),
  /** Collega (o scollega con null) un budget di progetto a uno stanziamento: serve finance.write. */
  linkBudget: (budget_id: string, allocation_id: string | null) =>
    call<Budget & { allocation_id: string | null }>("PUT", `/finance/budgets/${q(budget_id)}/allocation`, {
      allocation_id,
    }),
};

/** Risposta di GET /finance/overview con le aggiunte del budget gerarchico. */
export type FinOverviewBudget = FinOverview & { budget_settings: BudgetSettings; periods: BudgetPeriod[] };
/** Budget di progetto con il collegamento allo stanziamento (campo presente in tutte le risposte dei budget). */
export type BudgetLinked = Budget & { allocation_id: string | null };
