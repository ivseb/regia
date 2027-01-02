// Progetti: client delle API /projects, /plan-items,
// /plan-phases, /plan-baselines, /change-requests, /progress-claims, /deliverables e /programs. Il progetto è un elemento di tipo «project» dello spazio PRJ; il piano ha fasi,
// work package (agile, a cascata o fornitore), attività dei work package a cascata, milestone e
// dipendenze fs/ss/ff con ritardo in giorni lavorativi. I numeri (avanzamento pesato, ritardi,
// dipendenze bloccate, budget, scostamenti dalla baseline) li calcola il server con una sola
// funzione: qui si mostrano. La baseline è immutabile: la prima la fissa il PM, le altre nascono
// da una change request approvata.
import type { PlanMoney } from "./planMoney";
import { api, call, type Element, q } from "./";
import { queryString } from "../http";
import { tr } from "../i18n/core";

/** Chiave del modello di piano: i quattro di sistema o uno dell'organizzazione (Configurazione → Modelli di piano). */
export type SystemTemplate = "agile" | "waterfall" | "mixed" | "contract";
export type Template = SystemTemplate | (string & {});
export type DeliveryMode = "agile" | "waterfall" | "supplier";
export type ItemKind = "work_package" | "plan_activity" | "milestone";
export type DepKind = "fs" | "ss" | "ff";
export type Signal = "green" | "amber" | "red" | "none";
export type GateStatus = "open" | "pending" | "approved" | "rejected";

export type Ref = { id: string; key: string; title: string };
/** carries_scope: il progetto porta budget e interventi della richiesta. */
export type RequestRef = Ref & { state: string; carries_scope: boolean; restricted?: boolean };
export type RequestProjectRef = Ref & { cancelled: boolean };
export type RequestProjects = {
  project: RequestProjectRef | null;
  projects: RequestProjectRef[];
  approved: boolean;
  cancelled: boolean;
  can_create: boolean;
  can_add: boolean;
};

export type ProjectHead = {
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  template: Template;
  start: string | null;
  end: string | null;
  requests: RequestRef[];
  /** Scadenza scritta sul progetto; null se vale quella delle richieste. */
  deadline: string | null;
  /** La scadenza che vale: quella del progetto o, senza, la normativa (o la data desiderata) più vicina delle richieste. */
  target: string | null;
  target_kind: "project" | "regulatory" | "desired" | "";
  /** La scadenza che verrebbe dalle richieste, anche quando il progetto ne ha una sua. */
  request_target: string | null;
  request_target_kind: "regulatory" | "desired" | "";
  program: Ref | null;
};

/** Ciò che non torna tra progetto, work package, richieste e date. */
export type CoherenceCode =
  | "wp_started_project_planning"
  | "open_wps_project_closed"
  | "request_behind"
  | "request_open_project_closed"
  | "request_open_project_cancelled"
  | "request_closed_project_open"
  | "items_outside_dates"
  | "deadline_after_regulatory";
export type Coherence = { code: CoherenceCode; count: number; ref?: Ref; state?: string; date?: string };

/** Richiesta approvata senza progetto, da collegare. */
export type RequestCandidate = { id: string; key: string; title: string; state: string };

/** Un documento richiesto e non ancora approvato, con la sua pagina. */
export type MissingDoc = { name: string; author?: string; page_key?: string };

/** Un cancello senza firma: aspetta una fase prima, i documenti, il lavoro della fase, una persona (fase vuota) o niente. */
export type AutoGate = { waits: "previous" | "documents" | "work" | "check" | "nothing"; missing?: MissingDoc[] };

export type Phase = {
  id: string;
  name: string;
  ordinal: number;
  gate_enabled: boolean;
  gate_status: GateStatus;
  gate_request_id: string | null;
  /** In approvazione: chi deve decidere (persone, gruppi, organi). */
  gate_deciders?: string[];
  /** Approvato o respinto: chi ha deciso, quando e con quale commento. */
  gate_decided_by?: string | null;
  gate_decided_at?: string | null;
  gate_comment?: string;
  /** Da chiedere (o respinto): lo sponsor del progetto, che di norma decide. */
  gate_sponsors?: string[];
  structure_locked?: boolean;
  frozen?: boolean;
  no_mandate?: boolean;
  administrative?: boolean;
  waiver?: string;
  route?: DecisionRoute;
  /** Approvato senza firma, perché non mancava più niente: `gate_decided_at` dice quando. */
  gate_opened_alone?: boolean;
  /** Il cancello non chiede firme ed è ancora chiuso: che cosa aspetta. */
  auto_gate?: AutoGate;
  /** Cancello previsto dal modello del piano: per spegnerlo serve una motivazione. */
  gate_context?: string;
  change_authorized?: boolean;
  gate_step?: number;
  gate_steps?: number;
  gate_from_model?: boolean;
  /** In approvazione: da quando aspetta, l'organo che decide con i suoi membri e la prossima seduta in cui il progetto è all'ordine del giorno. */
  gate_since?: string;
  gate_body?: string;
  gate_body_members?: string[];
  gate_meeting_at?: string;
  start: string | null;
  end: string | null;
  progress: number;
};

export type Dep = { id: string; kind: DepKind; lag: number };

export type PlanItem = {
  id: string;
  key: string;
  title: string;
  kind: ItemKind;
  phase_id: string | null;
  /** Work package dell'attività (o della milestone legata a un work package). */
  parent_id: string | null;
  state: string;
  state_category: string;
  /** La variazione che chiede di togliere la voce: finché non è decisa la voce resta nel piano. */
  removal_asked?: string;
  /** Work package non ancora accettato: da proporre a chi lo realizza, o già proposto. */
  offer?: "to_propose" | "proposed";
  start: string | null;
  end: string | null;
  delivery_mode: DeliveryMode | null;
  team_id: string | null;
  team: string | null;
  application_id: string | null;
  application: string | null;
  supplier_id: string | null;
  supplier: string | null;
  assignee_id: string | null;
  assignee: string | null;
  estimate_effort_days: number | null;
  weight: number | null;
  contractual: boolean;
  /** Impatto della richiesta da cui nasce il work package. */
  impact: Ref | null;
  /** Epic dei team (work package agile). */
  epics: Ref[];
  deps: Dep[];
  /** 0..100. */
  progress: number;
  progress_source: "epics" | "activities" | "claims" | "deliverables" | "declared" | "state" | "none";
  team_capacity: number;
  /** Baseline in vigore: la voce c'era? Date e scostamento della fine (giorni lavorativi, + = più tardi). */
  in_baseline: boolean;
  baseline_start: string | null;
  baseline_end: string | null;
  variance_days: number | null;
  /** Fornitore (passo 4): il contatto del fornitore dichiara i SAL; SAL da accettare; deliverable non annullati e accettati. */
  supplier_updates: boolean;
  claims_pending: number;
  deliverables: number;
  deliverables_accepted: number;
  /** Work package: altri progetti sulla stessa applicazione nello stesso periodo. */
  conflicts?: Conflict[];
  /** L'attore non può leggere la voce: restano date, avanzamento e dipendenze. */
  restricted?: boolean;
};

/** Un altro work package che tocca la stessa applicazione nello stesso periodo. project e
 * work_package sono null se l'attore non li legge (restricted: «un altro progetto»). */
export type Conflict = {
  item_id: string;
  application_id: string;
  application: string;
  project: Ref | null;
  work_package: Ref | null;
  start: string | null;
  end: string | null;
  restricted?: boolean;
};

export type BaselineHead = {
  id: string;
  number: number;
  start: string | null;
  end: string | null;
  created_at: string;
  created_by: string | null;
};
export type Tolerance = { days: number; budget_pct: number };

export type ProjectPlan = {
  project: ProjectHead;
  phases: Phase[];
  items: PlanItem[];
  can_edit: boolean;
  /** Chi pianifica il progetto e chi segue una delle sue parti può chiedere una variazione. */
  can_ask_change: boolean;
  progress_method: "weighted_estimate" | "equal";
  /** Baseline in vigore (null se non è ancora fissata) e tolleranze del progetto. */
  baseline: BaselineHead | null;
  tolerance: Tolerance;
  /** Tolleranze proprie del progetto (null = quella del tenant) e se l'attore può cambiarle (passo 5). */
  project_tolerance: { days: number | null; budget_pct: number | null };
  can_edit_tolerance: boolean;
  /** Dipendenze tra progetti (passo 6): da milestone di altri progetti e di altri progetti da queste milestone. */
  external: CrossDep[];
  dependents: CrossDep[];
};

/** Dipendenza tra progetti (passo 6): project/item dipendono dalla milestone di milestone_project.
 * Le parti che l'attore non legge sono null (restricted). late_days > 0: la milestone va oltre need_by. */
export type CrossDep = {
  id: string;
  project: Ref | null;
  item_id: string | null;
  item: Ref | null;
  milestone_id: string;
  milestone: Ref | null;
  milestone_project: Ref | null;
  milestone_date: string | null;
  milestone_baseline: string | null;
  milestone_state_category: string;
  need_by: string | null;
  need_by_set: string | null;
  note: string;
  late_days: number;
  restricted?: boolean;
};

export type DepCandidate = {
  milestone: Ref;
  project: Ref;
  date: string | null;
  state_category: string;
  same_program: boolean;
};

export type ItemRef = {
  id: string;
  key: string;
  title: string;
  kind: ItemKind | "risk";
  date: string | null;
  days_late: number;
  team: string | null;
  progress: number;
  state: string;
  restricted?: boolean;
  /** Per un rischio: il progetto o la richiesta a cui è collegato. */
  via?: string;
  /** Per un rischio: il collegamento al progetto l'ha messo chi guarda. */
  own_link?: boolean;
  /** Per un rischio: si vede in breve, ma chi guarda non può aprirlo (lettura per modulo). */
  no_access?: boolean;
};

export type Blocked = { item: ItemRef; waits_on: ItemRef; reason: "waiting" | "violated"; dep_kind: DepKind };

/** Una versione di budget che concorre al budget del progetto: del progetto o di una sua richiesta. */
export type BudgetRef = {
  id: string;
  element_key: string;
  fiscal_year: string;
  kind: "requested" | "approved" | "revised" | "forecast";
  version: number;
  status: "draft" | "submitted" | "approved" | "superseded";
  total_cents: number;
};

/** Budget del progetto (passo 5): previsto (approvato), in lavorazione, impegnato, speso, previsione a finire. */
export type Budget = {
  currency: string;
  /** La stima data dalle richieste, prima di decidere il budget. */
  estimate_low_cents?: number | null;
  estimate_high_cents?: number | null;
  approved_cents: number | null;
  /** Tornato libero alla fine del lavoro: non è più nell'approvato. */
  returned_cents?: number;
  /** Con il budget a tranche: quanto dell'approvato è sbloccato (trancheApi.ts). */
  unlocked_cents?: number | null;
  pending_cents?: number | null;
  spent_cents: number;
  committed_cents: number;
  forecast_cents: number | null;
  consumption_pct?: number | null;
  /** (speso + impegnato) sul previsto, in %; overrun_cents: di quanto insieme lo superano. */
  exposure_pct?: number | null;
  overrun_cents?: number | null;
  budgets?: BudgetRef[];
};

/** Codici del semaforo: milestone_late, past_target, over_tolerance, budget_over_tolerance, budget_overrun (rosso);
 * work_package_late, blocked, conflicts, scope_changed, missing_roles, spend_ahead, plan_over_budget (giallo). */
export type Reason =
  | "milestone_late"
  | "past_target"
  | "over_tolerance"
  | "budget_over_tolerance"
  | "budget_overrun"
  | "work_package_late"
  | "blocked"
  | "waiting_gate"
  | "conflicts"
  | "scope_changed"
  | "missing_roles"
  | "spend_ahead"
  | "plan_over_budget"
  | "external_late";

export type Numbers = {
  progress: number;
  start: string | null;
  end: string | null;
  baseline_start: string | null;
  baseline_end: string | null;
  /** Numero della baseline in vigore; scostamento della fine in giorni lavorativi e in % della durata. */
  baseline: number | null;
  variance_days: number | null;
  variance_pct: number | null;
  tolerance: Tolerance;
  /** Milestone oltre la tolleranza (days_late è lo scostamento dalla baseline). */
  over_tolerance: ItemRef[];
  end_over_tolerance: boolean;
  /** Costo previsto rispetto alla baseline (%), solo a chi vede il budget. */
  budget_variance_pct: number | null;
  budget_over_tolerance: boolean;
  actual_start: string | null;
  actual_end: string | null;
  target: string | null;
  target_kind: "project" | "regulatory" | "desired" | "";
  /** Giorni lavorativi di margine sulla scadenza (negativo = oltre). */
  margin_days: number | null;
  work_packages: number;
  work_packages_done: number;
  milestones: number;
  milestones_done: number;
  by_mode: { mode: DeliveryMode; count: number; progress: number }[];
  next_milestone: ItemRef | null;
  late: ItemRef[];
  blocked: Blocked[];
  /** SAL dichiarati dai fornitori e da accettare; conflitti con altri progetti sulle stesse applicazioni. */
  claims_pending: number;
  conflicts: Conflict[];
  /** Change request da inviare o in approvazione. */
  open_change_requests: number;
  risks: ItemRef[];
  missing_roles: { key: string; name: string }[];
  /** Perimetro (passo 5): work package e milestone aggiunti dopo la baseline o tolti. */
  scope_added: ItemRef[];
  scope_removed: ItemRef[];
  /** Dipendenze da milestone di altri progetti oltre la data che serve (passo 6). */
  external_late: CrossDep[];
  /** Budget del progetto (null per chi non lo vede o se non c'è); budget_visible anche se è vuoto. */
  budget: Budget | null;
  budget_visible: boolean;
  /** Le percentuali del motivo «spend_ahead»: budget speso e lavoro fatto. */
  plan_money?: PlanMoney;
  spend_ahead?: { consumption_pct: number; progress_pct: number } | null;
  signal: Signal;
  reasons: Reason[];
  /** Solo nella Panoramica. */
  coherence?: Coherence[];
};

export type Overview = {
  numbers: Numbers;
  project: ProjectHead;
  phases: Phase[];
  can_edit: boolean;
  can_link_risks: boolean;
};

export type ProjectSummary = {
  coordinators?: string;
  gate_held?: boolean;
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  template: Template;
  project_manager: string | null;
  requests: number;
  progress: number;
  signal: Signal;
  start: string | null;
  end: string | null;
  work_packages: number;
  next_milestone: ItemRef | null;
  late: number;
  /** Cancelli di fase in approvazione: quanti e da quanti giorni aspetta il più vecchio. */
  gates_waiting?: number;
  gate_waiting_days?: number;
  /** Il semaforo dell'ultimo status report inviato: green, amber, red. */
  report?: string;
};

/** Il cruscotto della parte: conti nel tempo, ore per persona, rischi collegati. */
export type PartBoard = {
  months: { period: string; actual_cents: number; committed_cents: number }[];
  people: { name: string; minutes: number }[];
  risks: ItemRef[];
  can_see_money: boolean;
  can_link_risk: boolean;
};

/** Una parte che chi guarda segue, su un progetto aperto. */
export type MyPart = Part & {
  project: Ref;
  project_state: string;
  progress: number;
  start: string | null;
  end: string | null;
  variance_days: number | null;
  next_milestone: ItemRef | null;
  open_risks: number;
};
export type MyParts = { currency: string; parts: MyPart[] };

export type PlanItemView = PlanItem & {
  project: Ref;
  phase: string | null;
  can_edit: boolean;
  /** Il responsabile della voce aggiorna avanzamento e date del suo perimetro. */
  can_update: boolean;
  /** Chi guarda pianifica dentro la parte (attività, milestone, stima) anche senza pianificare il progetto. */
  can_plan_part: boolean;
  /** Id delle epic che hanno il work package come genitore: sono quelle che si staccano a mano. */
  own_epics: string[];
  /** Work package: priorità per il business, dal posto dell'area toccata da cui nasce; null = nessuna. */
  business_priority: number | null;
  /** Il work package aspetta che il responsabile lo accetti: chi (nomi) e di quale team. */
  awaiting?: { who: string[]; team: string | null } | null;
};

export type Change = { id: string; key: string; start: string; end: string; cause: "moved" | "cascade" | "auto" };

/** Un ruolo che segue la parte del progetto, con chi lo ha. */
export type PartRole = { key: string; name: string; holders: string[] };
/** La parte del progetto (work package) vista da chi ne tiene i conti (modules/projects/plan/part.go). */
export type Part = {
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  team: string | null;
  accepted: boolean;
  roles: PartRole[];
  /** Stima di costo: quella scritta sulla parte; se manca, quella dell'area toccata da cui nasce. */
  estimate_cost_cents: number | null;
  estimate_from_area: boolean;
  budget_cents: number | null;
  actual_cents: number;
  committed_cents: number;
  milestones: number;
  can_plan: boolean;
  /** Posto, nell'ordine di priorità della richiesta, dell'area toccata da cui la parte nasce; null = nessuno. */
  priority: number | null;
};
export type Parts = {
  project: Ref;
  currency: string;
  parts: Part[];
  budget_cents: number;
  estimate_cents: number;
  actual_cents: number;
  approved_cents: number | null;
  /** Con il budget a tranche: quanto dell'approvato è sbloccato; le quote stanno lì dentro. */
  unlocked_cents?: number | null;
  to_accept: number;
  started: boolean;
  /** Chi guarda assegna le quote (pianifica il progetto). */
  can_assign: boolean;
  can_see_money: boolean;
};
export type PartMoney = {
  estimate_cost_cents?: number;
  budget_cents?: number;
  clear?: ("estimate_cost_cents" | "budget_cents")[];
};

export type ProgressEntry = {
  id: string;
  date: string;
  percent: number;
  note: string;
  member: string | null;
  created_at: string;
};

export type ProjectRole = { key: string; name: string; required: boolean; inherit_from_request: boolean };

export type ProjectSettings = {
  default_template: Template;
  auto_from_request: boolean;
  programs_enabled: boolean;
  progress_method: "weighted_estimate" | "equal";
  /** Oltre queste tolleranze una modifica del piano apre una change request. */
  tolerance_days: number;
  tolerance_budget_pct: number;
  /** Budget a tranche: il budget approvato di un progetto lo sblocca a mano chi governa il budget. */
  budget_tranches: boolean;
  roles: ProjectRole[];
  available_roles: { key: string; name: string }[];
  can_edit: boolean;
};

export type BaselineItem = {
  id: string;
  kind: ItemKind;
  key: string;
  title: string;
  phase_id: string | null;
  phase: string | null;
  start: string | null;
  end: string | null;
  estimate_effort_days: number | null;
  restricted?: boolean;
};

export type Baseline = BaselineHead & {
  note: string;
  change_request: Ref | null;
  budget: Budget | null;
  items?: BaselineItem[];
  current: boolean;
  /** Nata dalla firma di un nuovo budget: stesso piano, soldi nuovi. */
  from_budget: boolean;
};

export type CRStatus = "draft" | "pending" | "approved" | "rejected" | "withdrawn";

export type Deviation = {
  id: string;
  /** milestone, project (fine del progetto), scope_added/scope_removed (perimetro), budget (passo 5). */
  kind: "milestone" | "project" | "scope_added" | "scope_removed" | "budget";
  key: string;
  title: string;
  baseline_end: string | null;
  end: string | null;
  days: number;
  pct?: number | null;
  restricted?: boolean;
};

export type ChangeRequest = {
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  status: CRStatus;
  origin: "tolerance" | "manual";
  reason: string;
  baseline: number | null;
  new_baseline: number | null;
  new_baseline_id: string | null;
  approval_request_id: string | null;
  /** Perché l'approvazione non è partita: codice di errore (errors.<code>) e parametri. */
  blocked: { code: string; params?: Record<string, unknown> } | null;
  deviations: Deviation[];
  budget_pct: number | null;
  tolerance: Tolerance;
  created_at: string;
  created_by: string | null;
  decided_at: string | null;
  can_submit: boolean;
  /** Chi pianifica ritira la change request da inviare o in approvazione (passo 5). */
  can_withdraw: boolean;
  /** Nuova scadenza chiesta (diventa quella del progetto all'approvazione) e quella in vigore alla nascita. */
  proposed_end?: string | null;
  current_target?: string | null;
  /** Nuovo budget chiesto, in tutto e su tutti gli anni, e quello in vigore; solo a chi vede il budget. */
  proposed_budget_cents?: number | null;
  current_budget_cents?: number | null;
};

// ---- Fornitori (passo 4): contratto, SAL e deliverable del work package in modo «fornitore».

export type ClaimStatus = "submitted" | "accepted" | "rejected" | "withdrawn";

/** SAL: percentuale complessiva raggiunta e/o importo del periodo. value è l'avanzamento che porta. */
export type Claim = {
  id: string;
  key: string;
  number: number;
  period_end: string | null;
  percent: number | null;
  /** null per chi non vede gli importi. */
  amount_cents: number | null;
  status: ClaimStatus;
  state: string;
  note: string;
  submitted_by: string | null;
  submitted_at: string;
  decided_by: string | null;
  decided_at: string | null;
  decision_note: string;
  /** Accettazione annullata: chi, quando, perché. */
  revoked_by: string | null;
  revoked_at: string | null;
  revoke_note: string;
  value: number | null;
};

export type DeliverableStatus = "pending" | "delivered" | "accepted" | "rejected" | "cancelled";

export type Deliverable = {
  id: string;
  key: string;
  title: string;
  status: DeliverableStatus;
  state: string;
  due: string | null;
  milestone_id: string | null;
  milestone: string | null;
  delivered_by: string | null;
  delivered_at: string | null;
  delivery_note: string;
  decided_by: string | null;
  decided_at: string | null;
  decision_note: string;
  /** Accettazione annullata: chi, quando, perché. */
  revoked_by: string | null;
  revoked_at: string | null;
  revoke_note: string;
  restricted?: boolean;
};

export type SupplierView = {
  item_id: string;
  delivery_mode: DeliveryMode;
  supplier_id: string | null;
  supplier: string | null;
  /** Il contatto del fornitore dichiara i SAL e consegna i deliverable (altrimenti solo il PM). */
  supplier_updates: boolean;
  /** invited: invitato, non ha ancora accettato l'invito. */
  contacts: { id: string; name: string; invited: boolean }[];
  /** ref, amount_cents e currency valgono: quelli del work package o, dove mancano, del contratto collegato.
   * own_* sono quelli scritti sul work package; gli importi sono null per chi non li vede. */
  contract: {
    ref: string | null;
    amount_cents: number | null;
    currency: string;
    own_ref: string | null;
    own_amount_cents: number | null;
    linked: LinkedContract | null;
  };
  claims: Claim[];
  deliverables: Deliverable[];
  progress: number;
  progress_source: PlanItem["progress_source"];
  /** Somma degli importi dei SAL accettati (null per chi non vede gli importi). */
  accepted_cents: number | null;
  amounts_visible: boolean;
  /** Contratto, contatto, nuovi deliverable. */
  can_edit: boolean;
  /** Accettare o respingere SAL e deliverable: PM e PMO del progetto. */
  can_decide: boolean;
  /** Annullare un'accettazione data per errore: chi decide e la finanza. */
  can_revoke: boolean;
  /** Dichiarare un SAL, consegnare un deliverable. */
  can_declare: boolean;
  /** Parte non affidata a un fornitore: chi la segue aggiunge i deliverable e li consegna. */
  can_add_deliverable: boolean;
  can_deliver: boolean;
};

/** contact_id "" toglie il contatto; clear_amount toglie l'importo del contratto. */
export type SupplierPatch = Partial<{
  supplier_updates: boolean;
  contract_ref: string;
  contract_amount_cents: number;
  clear_amount: boolean;
  contract_currency: string;
  contact_id: string;
  /** Contratto del registro ICT (passo 6); "" scollega. */
  contract_id: string;
}>;

/** Contratto del registro ICT collegato al work package del fornitore (passo 6). */
export type LinkedContract = {
  id: string;
  reference: string;
  provider_id: string;
  provider: string;
  service_type: string;
  start_date: string | null;
  end_date: string | null;
  annual_cost_cents: number | null;
  currency: string | null;
  expired: boolean;
};
export type ContractOption = Omit<LinkedContract, "annual_cost_cents" | "currency">;

export type NewClaim = {
  percent?: number;
  amount_cents?: number;
  period_end?: string;
  note?: string;
  accept?: boolean;
};
export type Decision = { outcome: "accepted" | "rejected"; note?: string };

// ---- Programmi (passo 4): progetti con un obiettivo comune, numeri aggregati e roadmap.

export type RoadmapMilestone = {
  id: string;
  key: string;
  title: string;
  date: string | null;
  baseline_date: string | null;
  state_category: string;
  contractual: boolean;
  days_late: number;
  restricted?: boolean;
};

export type ProgramProject = {
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  project_manager: string | null;
  /** Chi legge è project manager di questo progetto. */
  mine?: boolean;
  progress: number;
  signal: Signal;
  reasons: Reason[];
  start: string | null;
  end: string | null;
  baseline_start: string | null;
  baseline_end: string | null;
  variance_days: number | null;
  work_packages: number;
  late: number;
  conflicts: number;
  claims_pending: number;
  milestones: RoadmapMilestone[];
  /** Budget del progetto, solo a chi lo vede (passo 5). */
  budget: Budget | null;
  /** Dipendenze da milestone di altri progetti (passo 6). */
  external: CrossDep[];
};

// ---- Passo 6: mappa dei semafori del portafoglio e applicazione nel tempo.

export type AreaSignal = Signal | "hidden";
export type Signals = {
  schedule: AreaSignal;
  budget: AreaSignal;
  scope: AreaSignal;
  risk: AreaSignal;
  conflicts: AreaSignal;
};
export type PortfolioProject = ProgramProject & { program: Ref | null; template: Template; signals: Signals };
export type Portfolio = { projects: PortfolioProject[]; programs: Ref[] };

export type AppWork = {
  id: string;
  work_package: Ref | null;
  project: Ref | null;
  phase: string | null;
  delivery_mode: DeliveryMode | null;
  team: string | null;
  start: string | null;
  end: string | null;
  state: string;
  state_category: string;
  open: boolean;
  restricted?: boolean;
};
export type AppProjects = {
  application: Ref;
  items: AppWork[];
  conflicts: { a: string; b: string; from: string | null; until: string | null }[];
};

/** Pagina del programma: numbers sono quelli di computeNumbers su tutte le voci dei progetti. */
export type ProgramView = {
  program: Ref;
  state: string;
  numbers: Numbers;
  projects: ProgramProject[];
  can_edit: boolean;
};

export type ProgramSummary = {
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  projects: number;
  progress: number;
  signal: Signal;
  start: string | null;
  end: string | null;
  next_milestone: ItemRef | null;
  late: number;
};

export type NewProject = {
  title: string;
  body_text?: string;
  template?: Template;
  start?: string;
  end?: string;
  deadline?: string;
  program_id?: string;
  no_phases?: boolean;
  manager_id?: string;
  unit_id?: string;
};

export type DepInput = { ref: string; kind?: DepKind; lag?: number };

export type NewItem = {
  kind: ItemKind;
  title: string;
  body_text?: string;
  phase_id?: string;
  /** Work package dell'attività (chiave o id). */
  parent_id?: string;
  delivery_mode?: DeliveryMode;
  team_id?: string;
  application_id?: string;
  supplier_id?: string;
  assignee_id?: string;
  estimate_effort_days?: number;
  weight?: number;
  contractual?: boolean;
  start?: string;
  end?: string;
  /** Milestone. */
  date?: string;
  depends_on?: DepInput[];
};

/** "" toglie team, applicazione, fornitore, fase o assegnatario; weight 0 torna alla stima. */
export type ItemPatch = Partial<{
  title: string;
  phase_id: string;
  delivery_mode: DeliveryMode;
  team_id: string;
  application_id: string;
  supplier_id: string;
  assignee_id: string;
  estimate_effort_days: number;
  weight: number;
  contractual: boolean;
  /** I dati da svuotare, per nome: una stima che manca dalla modifica resta com'è. */
  clear: "estimate_effort_days"[];
}>;

// Le voci che l'attore non può leggere arrivano senza titolo: qui prendono un'etichetta.
function veil<T extends { title: string; restricted?: boolean }>(x: T): T {
  return x.restricted ? { ...x, title: tr("projects.restricted") } : x;
}
const veilHead = (h: ProjectHead): ProjectHead => ({ ...h, requests: h.requests.map(veil) });
const veilCR = (c: ChangeRequest): ChangeRequest => ({ ...c, deviations: c.deviations.map(veil) });
const veilConflict = (c: Conflict): Conflict =>
  c.restricted ? { ...c, project: { id: "", key: "", title: tr("projects.restricted") } } : c;
const veilItem = (it: PlanItem): PlanItem => ({
  ...veil(it),
  ...(it.conflicts ? { conflicts: it.conflicts.map(veilConflict) } : {}),
});
const veilSupplier = (v: SupplierView): SupplierView => ({ ...v, deliverables: v.deliverables.map(veil) });
const veilRoadmap = <T extends ProgramProject>(p: T): T => ({
  ...p,
  milestones: p.milestones.map(veil),
  external: p.external ?? [],
});
const veilNumbers = (n: Numbers): Numbers => ({
  ...n,
  late: n.late.map(veil),
  blocked: n.blocked.map((b) => ({ ...b, item: veil(b.item), waits_on: veil(b.waits_on) })),
  next_milestone: n.next_milestone && veil(n.next_milestone),
  over_tolerance: n.over_tolerance.map(veil),
  conflicts: (n.conflicts ?? []).map(veilConflict),
  scope_added: (n.scope_added ?? []).map(veil),
  scope_removed: (n.scope_removed ?? []).map(veil),
  external_late: n.external_late ?? [],
});

/** I filtri dell'elenco dei progetti: il server li applica tutti prima di tagliare la pagina. */
export type ProjectListFilter = {
  closed?: boolean;
  q?: string;
  program?: string;
  /** Solo i progetti con il semaforo giallo o rosso. */
  attention?: boolean;
  /** Solo i progetti con parti ferme a un cancello. */
  held?: boolean;
  sort?: string;
  offset?: number;
  limit?: number;
};

export const projectsApi = {
  list: (f: ProjectListFilter) =>
    call<{ items: ProjectSummary[]; more: boolean; total: number }>("GET", `/projects${queryString(f)}`).then((r) => ({
      more: r.more,
      total: r.total,
      items: r.items.map((p) => ({ ...p, next_milestone: p.next_milestone && veil(p.next_milestone) })),
    })),
  create: (p: NewProject) => call<Element>("POST", "/projects", p),
  plan: (ref: string) =>
    call<ProjectPlan>("GET", `/projects/${q(ref)}/plan`).then((p) => ({
      ...p,
      project: veilHead(p.project),
      items: p.items.map(veilItem),
    })),
  overview: (ref: string) =>
    call<Overview>("GET", `/projects/${q(ref)}/overview`).then((o) => ({
      ...o,
      project: veilHead(o.project),
      numbers: veilNumbers(o.numbers),
    })),
  autoPlan: (ref: string, replan = false, from?: string) =>
    call<{ changes: Change[] }>("POST", `/projects/${q(ref)}/plan/auto`, { replan, ...(from ? { from } : {}) }),
  createItem: (ref: string, it: NewItem) => call<PlanItemView>("POST", `/projects/${q(ref)}/items`, it),
  createPhase: (ref: string, p: { name: string; gate_enabled?: boolean; ordinal?: number }) =>
    call<Phase>("POST", `/projects/${q(ref)}/phases`, p),
  /** «Scrivi la scheda di progetto»: pagina dal modello, già collegata al progetto, nello spazio scelto. */
  documentationSheet: (ref: string, space: string) =>
    call<{ page: { key: string; title: string } }>("POST", `/projects/${q(ref)}/documentation-sheet`, { space }),
  attachRequest: (ref: string, request: string) => call<Element>("POST", `/projects/${q(ref)}/requests`, { request }),
  /** Richieste approvate senza progetto che si possono collegare. */
  requestCandidates: (ref: string, search = "") =>
    call<{ items: RequestCandidate[] }>(
      "GET",
      `/projects/${q(ref)}/request-candidates${search ? `?q=${q(search)}` : ""}`,
    ),
  /** Scadenza del progetto ("" la toglie: torna a valere quella delle richieste). */
  setDeadline: (ref: string, deadline: string) =>
    call<ProjectPlan>("PUT", `/projects/${q(ref)}/deadline`, { deadline }),

  item: (id: string) => call<PlanItemView>("GET", `/plan-items/${q(id)}`).then((it) => ({ ...it, ...veilItem(it) })),
  updateItem: (id: string, p: ItemPatch) => call<PlanItemView>("PATCH", `/plan-items/${q(id)}`, p),
  /** Se la voce è un impegno approvato resta nel piano: la risposta dice quale variazione chiede di toglierla. */
  deleteItem: (id: string) => call<{ change_request: string } | undefined>("DELETE", `/plan-items/${q(id)}`),
  /** Le parti del progetto con stime, quote e consumato. */
  parts: (ref: string) => call<Parts>("GET", `/projects/${q(ref)}/parts`),
  part: (id: string) => call<Parts>("GET", `/plan-items/${q(id)}/part`),
  setPart: (id: string, m: PartMoney) => call<Parts>("PUT", `/plan-items/${q(id)}/part`, m),
  partBoard: (id: string) => call<PartBoard>("GET", `/plan-items/${q(id)}/part/board`),
  myParts: () => call<MyParts>("GET", "/project-parts/mine"),
  schedule: (id: string, start: string, end: string, cascade = true) =>
    call<{ changes: Change[] }>("PUT", `/plan-items/${q(id)}/schedule`, { start, end, cascade }),
  setDeps: (id: string, deps: DepInput[]) =>
    call<PlanItemView>("PUT", `/plan-items/${q(id)}/dependencies`, { depends_on: deps }),
  progress: (id: string) => call<{ items: ProgressEntry[] }>("GET", `/plan-items/${q(id)}/progress`),
  recordProgress: (id: string, percent: number, note = "", date?: string) =>
    call<PlanItemView>("POST", `/plan-items/${q(id)}/progress`, { percent, note, ...(date ? { date } : {}) }),
  /** Crea (se manca) l'epic del work package agile sulla board del team. */
  createEpic: (id: string) => call<Element>("POST", `/plan-items/${q(id)}/epic`),
  /** Collega un'epic che c'è già al work package agile; la stacca. */
  linkEpic: (id: string, epic: string) => call<PlanItemView>("POST", `/plan-items/${q(id)}/epics`, { epic }),
  unlinkEpic: (id: string, epic: string) => call<PlanItemView>("DELETE", `/plan-items/${q(id)}/epics/${q(epic)}`),
  /** Toglie la richiesta dal progetto. */
  detachRequest: (ref: string, request: string) => call<void>("DELETE", `/projects/${q(ref)}/requests/${q(request)}`),
  /** Titolo, scadenza e milestone di un deliverable ancora da consegnare ("" toglie scadenza e milestone). */
  updateDeliverable: (id: string, d: { title?: string; due?: string; milestone_id?: string }) =>
    call<SupplierView>("PATCH", `/deliverables/${q(id)}`, d).then(veilSupplier),

  updatePhase: (id: string, p: { name?: string; gate_enabled?: boolean; ordinal?: number; reason?: string }) =>
    call<Phase>("PATCH", `/plan-phases/${q(id)}`, p),
  deletePhase: (id: string) => call<void>("DELETE", `/plan-phases/${q(id)}`),
  /** Chiede l'approvazione del cancello della fase (motore delle approvazioni). */
  requestWaiver: (id: string, reason: string) => call<Phase>("POST", `/plan-phases/${q(id)}/waiver`, { reason }),
  requestGate: (id: string) => call<Phase>("POST", `/plan-phases/${q(id)}/gate`),

  baselines: (ref: string) => call<{ items: Baseline[] }>("GET", `/projects/${q(ref)}/baselines`),
  baseline: (id: string) =>
    call<Baseline>("GET", `/plan-baselines/${q(id)}`).then((b) => ({ ...b, items: b.items?.map(veil) })),
  /** Fissa la prima baseline (le altre nascono dalle change request approvate). */
  createBaseline: (ref: string, note = "") => call<Baseline>("POST", `/projects/${q(ref)}/baselines`, { note }),
  changeRequests: (ref: string) =>
    call<{ items: ChangeRequest[]; budget_in_force_cents: number | null }>(
      "GET",
      `/projects/${q(ref)}/change-requests`,
    ).then((r) => ({
      ...r,
      items: r.items.map(veilCR),
    })),
  createChangeRequest: (
    ref: string,
    c: { title?: string; reason: string; proposed_end?: string; proposed_budget_cents?: number },
  ) => call<ChangeRequest>("POST", `/projects/${q(ref)}/change-requests`, c),
  submitChangeRequest: (id: string, reason = "") =>
    call<ChangeRequest>("POST", `/change-requests/${q(id)}/submit`, { reason }),
  withdrawChangeRequest: (id: string) => call<ChangeRequest>("POST", `/change-requests/${q(id)}/withdraw`, {}),

  // Fornitori (passo 4).
  supplier: (id: string) => call<SupplierView>("GET", `/plan-items/${q(id)}/supplier`).then(veilSupplier),
  updateSupplier: (id: string, p: SupplierPatch) =>
    call<SupplierView>("PUT", `/plan-items/${q(id)}/supplier`, p).then(veilSupplier),
  createClaim: (id: string, c: NewClaim) =>
    call<SupplierView>("POST", `/plan-items/${q(id)}/claims`, c).then(veilSupplier),
  decideClaim: (claimId: string, d: Decision) =>
    call<SupplierView>("POST", `/progress-claims/${q(claimId)}/decision`, d).then(veilSupplier),
  createDeliverable: (id: string, d: { title: string; due?: string; milestone_id?: string }) =>
    call<SupplierView>("POST", `/plan-items/${q(id)}/deliverables`, d).then(veilSupplier),
  deliver: (deliverableId: string, note = "") =>
    call<SupplierView>("POST", `/deliverables/${q(deliverableId)}/deliver`, { note }).then(veilSupplier),
  decideDeliverable: (deliverableId: string, d: Decision) =>
    call<SupplierView>("POST", `/deliverables/${q(deliverableId)}/decision`, d).then(veilSupplier),
  /** Annulla l'accettazione: il SAL torna respinto, il deliverable da consegnare. */
  revokeClaim: (claimId: string, note: string) =>
    call<SupplierView>("POST", `/progress-claims/${q(claimId)}/revoke`, { note }).then(veilSupplier),
  revokeDeliverable: (deliverableId: string, note: string) =>
    call<SupplierView>("POST", `/deliverables/${q(deliverableId)}/revoke`, { note }).then(veilSupplier),
  /** Invita il contatto del fornitore: solo il ruolo sul work package; emailed dice se l'invito è partito per email. */
  inviteContact: (id: string, p: { email: string; display_name: string }) =>
    call<{ supplier: SupplierView; invited: boolean; emailed: boolean }>(
      "POST",
      `/plan-items/${q(id)}/supplier/contact-invite`,
      p,
    ).then((r) => ({ ...r, supplier: veilSupplier(r.supplier) })),

  // Programmi (passo 4).
  programs: (closed = false) =>
    call<{ items: ProgramSummary[] }>("GET", `/programs${closed ? "?closed=true" : ""}`).then((r) => ({
      items: r.items.map((p) => ({ ...p, next_milestone: p.next_milestone && veil(p.next_milestone) })),
    })),
  createProgram: (p: { title: string; body_text?: string; unit_id?: string }) => call<Element>("POST", "/programs", p),
  program: (ref: string) =>
    call<ProgramView>("GET", `/programs/${q(ref)}`).then((v) => ({
      ...v,
      numbers: veilNumbers(v.numbers),
      projects: v.projects.map(veilRoadmap),
    })),
  // Passo 6.
  portfolio: (closed = false) =>
    call<Portfolio>("GET", `/projects/portfolio${closed ? "?closed=true" : ""}`).then((r) => ({
      ...r,
      projects: r.projects.map(veilRoadmap),
    })),
  applicationProjects: (app: string) => call<AppProjects>("GET", `/projects/by-application?app=${q(app)}`),
  dependencyCandidates: (ref: string) =>
    call<{ items: DepCandidate[] }>("GET", `/projects/${q(ref)}/dependency-candidates`),
  createCrossDep: (ref: string, d: { milestone_id: string; item_id?: string; need_by?: string; note?: string }) =>
    call<ProjectPlan>("POST", `/projects/${q(ref)}/dependencies`, d),
  deleteCrossDep: (ref: string, id: string) => call<ProjectPlan>("DELETE", `/projects/${q(ref)}/dependencies/${q(id)}`),
  contractOptions: (id: string) => call<{ items: ContractOption[] }>("GET", `/plan-items/${q(id)}/contracts`),
  /** Mette il progetto in un programma ("" lo toglie). */
  setProgram: (ref: string, program: string) =>
    call<{ program: Ref | null }>("PUT", `/projects/${q(ref)}/program`, { program }),

  /** Tolleranze del singolo progetto (null torna a quella del tenant). */
  setTolerance: (ref: string, t: { days: number | null; budget_pct: number | null }) =>
    call<ProjectPlan>("PUT", `/projects/${q(ref)}/tolerance`, t).then((p) => ({
      ...p,
      project: veilHead(p.project),
      items: p.items.map(veilItem),
    })),
  /** «In arrivo dai progetti»: il lavoro pianificato sul team nelle prossime settimane. */
  incoming: (f: { team?: string; space?: string; weeks?: number }) => {
    const p = new URLSearchParams();
    if (f.team) p.set("team", f.team);
    if (f.space) p.set("space", f.space);
    if (f.weeks) p.set("weeks", String(f.weeks));
    return call<Incoming>("GET", `/projects/incoming?${p.toString()}`);
  },

  settings: () => call<ProjectSettings>("GET", "/projects/settings"),
  saveSettings: (s: Partial<Omit<ProjectSettings, "available_roles" | "can_edit">>) =>
    call<ProjectSettings>("PUT", "/projects/settings", s),

  /** I progetti della richiesta che si possono leggere (project è il primo) e che cosa si può fare. */
  ofRequest: (ref: string) => call<RequestProjects>("GET", `/demand/requests/${q(ref)}/project`),
  /** «Crea il progetto»: la richiesta approvata diventa il progetto (o restituisce quello che ha già). */
  fromRequest: (ref: string) =>
    call<{ project: Element; created: boolean }>("POST", `/demand/requests/${q(ref)}/project`),
};

/** Una voce di un progetto pianificata sul team (work package o attività). */
export type IncomingItem = {
  id: string;
  key: string;
  title: string;
  kind: "work_package" | "plan_activity";
  project: Ref;
  phase: string | null;
  work_package: Ref | null;
  delivery_mode: DeliveryMode | null;
  team: string;
  state: string;
  state_category: string;
  start: string | null;
  end: string | null;
  estimate_effort_days: number | null;
  /** Work package da accettare. */
  proposed: boolean;
  epics: Ref[];
};
export type Incoming = {
  teams: Ref[];
  from: string;
  to: string;
  weeks: number;
  items: IncomingItem[];
  restricted: number;
};

/** Chiavi di React Query condivise dalle schede del progetto. */
export const projectKeys = {
  list: ["projects"] as const,
  plan: (ref: string) => ["project-plan", ref] as const,
  overview: (ref: string) => ["project-overview", ref] as const,
  item: (id: string) => ["plan-item", id] as const,
  parts: (ref: string) => ["project-parts", ref] as const,
  part: (id: string) => ["plan-item-part", id] as const,
  partBoard: (id: string) => ["plan-item-part-board", id] as const,
  myParts: ["project-parts-mine"] as const,
  baselines: (ref: string) => ["project-baselines", ref] as const,
  changeRequests: (ref: string) => ["project-change-requests", ref] as const,
  ofRequest: (ref: string) => ["request-project", ref] as const,
  supplier: (id: string) => ["plan-item-supplier", id] as const,
  // Non «programs»: quella chiave è del riepilogo del perimetro (programsApi.overview), con un'altra forma.
  programs: ["project-programs"] as const,
  program: (ref: string) => ["program", ref] as const,
  portfolio: (closed: boolean) => ["projects-portfolio", closed] as const,
  application: (ref: string) => ["application-projects", ref] as const,
  candidates: (ref: string) => ["project-dep-candidates", ref] as const,
  contracts: (id: string) => ["plan-item-contracts", id] as const,
  incoming: (space: string, weeks: number) => ["projects-incoming", space, weeks] as const,
};

export type DecisionRoute = {
  /** La regola non chiede firme: l'elenco è vuoto per scelta. */
  automatic?: boolean;
  limit?: number;
  gap: boolean;
  entries: {
    step: number;
    role?: string;
    kind: "role" | "member" | "group" | "body";
    label: string;
    mode: string;
    names: string[];
    substitutes: string[];
    independent?: boolean;
    contributors?: number;
    excluded: number;
    quorum?: number;
    gap: boolean;
  }[];
};

/** Propone un work package a chi lo realizza: il passaggio in avanti del suo processo, comunque si chiami. */
export async function propose(id: string) {
  const { transitions } = await api.element(id);
  const next = transitions.find((x) => x.forward) ?? transitions[0];
  if (!next) throw new Error(tr("projects.piano.proposeNo"));
  return api.transition(id, next.to);
}
