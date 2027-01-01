// Client di «Da fare»: la pagina unica con decisioni, valutazioni, verifiche,
// impatti del team, tempo e menzioni, e il numero per il campanello. Le azioni usano le API già
// esistenti (decisione del passo, passaggio di fase, stima dell'impatto, timesheet).
import { call, type GateResult, type InboxItem, type Notification, q } from "./";
import type { Proposal } from "../lib/fourEyesModel";
import { cleanConditions, type ConditionInput, type ConditionTodo } from "./committeesApi";
import type { AgendaTodo } from "./agendaApi";
import type { ConfirmKind } from "./goBackApi";
import type { Remedy } from "../components/Remedy";
import type { Decisione } from "./panelsApi";

export type DecisionRace = {
  campaign: string;
  open: boolean;
  inside: boolean;
  amount_cents: number;
  asked_cents: number;
  note?: string;
};
export type TodoDecision = InboxItem & {
  subject: string;
  type: string;
  body?: string;
  is_request: boolean;
  score: number | null;
  position: number | null;
  rank_total: number;
  funded: boolean | null;
  cumulative_cents: number | null;
  budget_cents: number | null;
  mandatory: boolean;
  /** Che cosa ha dato alla richiesta la campagna che decide chi entra. */
  race?: DecisionRace;
  reviews_open: number;
  reviews_mandatory_open: number;
  requirements_to_accept: number;
  /** Fase d'arrivo per esito (vuota: l'esito non sposta la fase). */
  to_approve?: string;
  to_reject?: string;
  to_defer?: string;
  /** Eccezione su vulnerabilità: che cosa si chiede di non correggere, perché e fino a quando. */
  vuln_exception?: {
    code: string;
    reason: string;
    compensating: string;
    until: string;
    requested_by: string;
    total: number;
    findings: { id: string; cve: string; package: string; severity: string }[];
  };
  /** Override del gate e deroghe: i dati per decidere senza aprire altro; per tutti, chi ha chiesto. */
  context?: {
    requested_by?: string;
    application?: string;
    environment?: string;
    version?: string;
    hours?: number;
    requirement?: string;
    reason?: string;
    compensating?: string;
    until?: string;
    /** Cancello di fase: la fase, quella che segue e i documenti che il piano chiede in questa. */
    phase?: string;
    next_phase?: string;
    documents?: { title: string; approved: boolean }[];
  };
  /** Le prime righe della descrizione della richiesta. */
  summary?: string;
  /** Change request di progetto: il motivo e che cosa cambia. */
  change?: {
    reason: string;
    proposed_end: string | null;
    current_target: string | null;
    proposed_budget_cents: number | null;
    current_budget_cents: number | null;
  };
};

export type TodoReview = {
  id: string;
  key: string;
  title: string;
  role: "compile" | "team" | "dispute";
  type_name: string;
  team: string;
  request_key: string;
  request_title: string;
  application: string | null;
  stage: string;
  mandatory: boolean;
  due_on: string | null;
  late_days: number;
  required_total: number;
  required_missing: number;
};

export type TodoVerify = {
  requirement_key: string;
  requirement_id: string;
  title: string;
  category: string;
  impact_key: string;
  application: string;
  team: string;
  request_key: string;
  request_title: string;
  implemented_by: string | null;
  since: string;
};

/** Il passaggio di «Da fare» con la conferma e i controlli (non superati con il rimedio, o che chiedono conferma), come nella scheda. */
export type TodoTransition = {
  to: string;
  label: string;
  forward: boolean;
  comment_required: boolean;
  blocked: string[];
  confirm?: ConfirmKind;
  gates?: (GateResult & { warning?: boolean; remedy?: Remedy | null })[];
};

export type TodoImpact = {
  id: string;
  key: string;
  title: string;
  state: string;
  request_key: string;
  request_title: string;
  application: string;
  change_kind: string;
  team_id: string | null;
  team: string | null;
  effort_days: number | null;
  from: string | null;
  to: string | null;
  can_estimate: boolean;
  transitions: TodoTransition[];
  capacity_days: number | null;
  load_days: number | null;
  free_days: number | null;
  weeks: number;
};

/** correction: settimana approvata di cui la persona chiede la correzione (reason): si riapre o si lascia chiusa. */
export type TodoWeek = {
  kind: "submit" | "approve" | "correction";
  week: string;
  minutes: number;
  member_id?: string;
  member?: string;
  days?: number[];
  reason?: string;
};
export type TodoReport = { id: string; key: string; title: string; due: string; late: boolean; draft: boolean };
export type TodoCounts = {
  decisions: number;
  reviews: number;
  verifications: number;
  impacts: number;
  time: number;
  reports: number;
  mentions: number;
  config_changes: number;
  requests: number;
  projects: number;
  tests: number;
  security: number;
  deadlines: number;
  audit: number;
  checks: number;
  readings: number;
  /** Condizioni delle approvazioni da soddisfare. */
  conditions?: number;
  /** Date da promettere ed esiti da consegnare degli organi prenotabili (agenda). */
  agenda?: number;
  /** Verifica per compiti: rischi da valutare o trattare, sedute, richieste dell'auditor seguite (fuori dal totale). */
  risks?: number;
  meetings?: number;
  audit_watch?: number;
  /** Firme e approvazioni chieste da me che aspettano altri (fuori dal totale). */
  waiting?: number;
  total: number;
  more: boolean;
};

export type Todo = {
  counts: TodoCounts;
  decisions: TodoDecision[];
  reviews: TodoReview[];
  verifications: TodoVerify[];
  impacts: TodoImpact[];
  time: TodoWeek[];
  reports: TodoReport[];
  mentions: Notification[];
  config_proposals: Proposal[];
  requests: TodoItem[];
  projects: TodoItem[];
  tests: TodoItem[];
  security: TodoItem[];
  deadlines: TodoItem[];
  audit: TodoItem[];
  checks: TodoItem[];
  readings: TodoItem[];
  /** Verifica per compiti (internal/api/todo/todo_tasks.go). */
  risks?: TodoItem[];
  meetings?: TodoItem[];
  audit_watch?: TodoItem[];
  waiting?: TodoItem[];
  /** Condizioni delle approvazioni da soddisfare (committeesApi.ts). */
  conditions?: ConditionTodo[];
  /** Agenda degli organi: promessa e consegna dell'esito (agendaApi.ts). */
  agenda?: AgendaTodo[];
  next_meeting: { at: string; body: string; title: string } | null;
  /** Finestre di seduta pubblicate, senza prenotazioni e lontane: una riga sola. */
  quiet_windows?: number;
  /** Approvazioni ferme sui miei progetti, in sola lettura. */
  stalled?: TodoItem[];
  /** Rilasci pianificati e oltre la data prevista, per chi li gestisce. */
  releases?: { planned: number; late: number } | null;
  /** Le cose da decidere del DevSecOps (pannello «Da decidere»), per chi gestisce rilasci o DevSecOps. */
  to_decide?: { count: number; products: number; top?: Decisione[] } | null;
  /** Vulnerabilità da correggere senza assegnatario: solo per chi decide da sicurezza. */
  unowned_vulns?: { open: number; critical: number } | null;
  silenced: string[];
  can_time: boolean;
};

/**
 * Voce delle sezioni aggiunte in un secondo tempo (internal/api/todo/todo_sections.go). `kind` dice
 * di che cosa si tratta e quale azione porta:
 * - richieste: take (presa in carico), approval (approvazione da chiedere), start (esecuzione da avviare),
 *   resubmit (rimandata al richiedente);
 * - progetti: claim (SAL), deliverable, wp (work package proposto);
 * - test; vuln (assegnata a me), vuln_team (scaduta senza assegnatario nel team che guido);
 * - notification (alle autorità), breach (violazione GDPR); audit; evidence, document, bia; reading.
 */
export type TodoItemKind =
  | "take"
  | "approval"
  | "start"
  | "resubmit"
  | "claim"
  | "deliverable"
  | "update_asked"
  | "wp"
  | "test"
  | "test_cycle"
  | "project_stalled"
  | "vuln"
  | "vuln_team"
  | "notification"
  | "breach"
  | "audit"
  | "evidence"
  | "document"
  | "bia"
  | "reading"
  | "budget"
  // Il budget ricevuto da chi guida un'area, da dividere tra le unità sotto.
  | "area_budget"
  // La rata di un progetto arrivata al suo giorno e non ancora sbloccata.
  | "installment_due"
  // Verifica per compiti (internal/api/todo/todo_tasks.go): progetto nato da impostare, rischi, sedute,
  // richieste dell'auditor seguite in sola lettura.
  | "project_setup"
  | "project_follow"
  | "project_cancelled"
  // Il progetto aspetta un passaggio che il processo riserva a un ruolo di chi guarda.
  | "project_step"
  // Il progetto ha riportato la richiesta al business: si decide come si prosegue.
  | "return_decide"
  // Chi guida il progetto propone di chiuderlo: decide il business.
  | "close_decide"
  // Soldi dei lavori approvati (internal/api/todo/todo_money.go): chiesti in più e non ancora alla firma, rimasti sulla
  // richiesta di un progetto annullato, giorni in più da mettere nel piano.
  | "money_ask"
  | "money_held"
  | "plan_days"
  | "risk_assess"
  | "risk_treat"
  | "risk_treatment_late"
  | "risk_review"
  | "meeting_agenda"
  | "meeting_convene"
  | "meeting_record"
  | "meeting_minutes"
  | "meeting_approve"
  // Il richiedente chiede di chiuderla e una richiesta proposta a un organo, da mettere in seduta.
  | "close_asked"
  // La stima di una richiesta: da verificare, o proposta da chi la verifica e da decidere.
  | "estimate_verify"
  | "estimate_decide"
  // Le domande aperte di una richiesta affidate a chi guarda.
  | "question_answer"
  | "meeting_proposal"
  | "audit_watch"
  // «In attesa di altri» (internal/api/todo/todo_waiting.go): una richiesta di approvazione che ho chiesto io.
  | "waiting_approval"
  // «Chi fa cosa» (internal/api/responsibilities/who_does_what.go): all'amministratore, azioni che nessuno può fare nei moduli accesi.
  | "coverage"
  // Scadenze di deroghe, eccezioni, piani e tappe (internal/modules/deadlines).
  | "waiver";

export type TodoItem = {
  kind: TodoItemKind;
  id: string;
  key?: string;
  title: string;
  context?: string;
  context_key?: string;
  context_id?: string;
  parent?: string;
  parent_key?: string;
  state?: string;
  /** AAAA-MM-GG o data e ora (RFC 3339). */
  due?: string;
  late: boolean;
  note?: string;
  by?: string;
  since?: string;
  /** Spetta a un gruppo in cui non c'è nessuno: la voce arriva a chi amministra. */
  unattended?: boolean;
  percent?: number;
  amount_cents?: number;
  /** I giorni in più dati dal business (plan_days). */
  days?: number;
  /** Perché la voce è ferma (money_ask): codice di errore e parametri. */
  blocked?: { code: string; params?: Record<string, unknown> };
  severity?: string;
  resume?: boolean;
  step?: TodoTransition;
  /** Prima del budget che manca c'è la stima da chiudere: chi la deve guardare. */
  estimate_waits?: string;
  /** Le domande a cui rispondere (question_answer), con chi le ha fatte. */
  questions?: { question: string; by?: string }[];
  /** A chi è rivolta la richiesta dell'auditor seguita (audit_watch); per waiting_approval, chi deve decidere. */
  assignee?: string;
  /** L'ultimo sollecito (waiting_approval). */
  reminded_at?: string;
  /** La voce arriva all'amministratore perché nessuno ha il ruolo: chiave dell'azione di «Chi fa cosa». */
  fallback?: string;
};

/** SAL o deliverable in attesa di accettazione (Panoramica del progetto). */
export type SupplierWaiting = {
  kind: "claim" | "deliverable";
  id: string;
  key: string;
  title: string;
  number: number;
  percent: number | null;
  amount_cents: number | null;
  project: { id: string; key: string; title: string };
  work_package: { id: string; key: string; title: string };
  by: string | null;
  since: string;
  note: string;
  can_decide: boolean;
};

export type Decision = "approved" | "approved_with_conditions" | "deferred" | "rejected";

export const todoApi = {
  todo: () => call<Todo>("GET", "/todo"),
  count: () => call<TodoCounts>("GET", "/todo/count"),
  /** Con le condizioni una per una (responsabile e scadenza), il testo resta il commento della decisione. */
  decide: (stepId: string, decision: Decision, text: string, conditions?: ConditionInput[]) =>
    call<void>("POST", `/approvals/steps/${q(stepId)}/decision`, {
      decision,
      ...(decision === "approved_with_conditions" && conditions
        ? { comment: text || undefined, condition_items: cleanConditions(conditions) }
        : {
            comment: decision === "approved_with_conditions" ? undefined : text || undefined,
            conditions: decision === "approved_with_conditions" ? text : undefined,
          }),
    }),
  silenced: () => call<{ items: string[] }>("GET", "/me/silenced"),
  silence: (ref: string, on: boolean) => call<void>(on ? "PUT" : "DELETE", `/me/silenced/${q(ref)}`),
  /** «Chi sei per Regia» (internal/api/profile/roles.go): i profili dai ruoli che la persona ha davvero. */
  profile: () => call<MyProfile>("GET", "/me/profile"),
  /** SAL e deliverable in attesa del progetto (Panoramica). */
  supplierWaiting: (ref: string) => call<{ items: SupplierWaiting[] }>("GET", `/projects/${q(ref)}/supplier-waiting`),
  /** Gli epic nati dal work package accettato, con la board (internal/api/todo/todo_tasks.go). */
  bornEpics: (ref: string) => call<{ items: BornEpic[] }>("GET", `/todo/born-epics/${q(ref)}`),
};

export type BornEpic = { key: string; title: string; board: string };

/** Posto in un organo: presidente, segretario o membro. */
export type BodyRole = { id: string; name: string; role: "chair" | "secretary" | "member" };

export type MyProfile = {
  profiles: string[];
  roles: string[];
  object_roles: string[];
  teams: string[];
  bodies?: BodyRole[];
  /** Aree del menu che riguardano la persona (rbac.MenuAreasOf). */
  areas: string[];
};
