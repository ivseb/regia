import { type QDefinition } from "../lib/condition";
import { type Problem } from "./processTypes";

// Valutazioni con questionari: tipi, modelli
// versionati, valutazioni di richieste e impatti, compilazione ed esame.

export type ReviewOutcome = { key: string; label: string; polarity: "positive" | "conditional" | "negative" };
/** Ambito di un tipo di valutazione: la richiesta o ogni impatto, il progetto o ogni work package. */
export type ReviewScope = "request" | "impact" | "project" | "work_package";
/** Chi decide l'esito: il team, il suo responsabile, oppure nessuno (vale quello calcolato dalle risposte). */
export type ReviewDeciders = "team" | "lead" | "answers";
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
  deciders: ReviewDeciders;
  /** Nessuno decide, e il modello non porta sempre a un esito: perché (internal/modules/reviews/answers_gap.go). */
  answers_gap?: "unpublished" | "no_score" | "unknown_outcome" | "low_scores" | "directives";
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
