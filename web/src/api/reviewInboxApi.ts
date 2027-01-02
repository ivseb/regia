import {
  type ReviewDeciders,
  type ReviewScope,
  type ReviewOutcome,
  type ReviewAnswer,
  type ReviewPrescription,
  type ReviewRequirementProposal,
  type ReviewDossierEntry,
  type ReviewAIProposal,
  type ReviewOutputField,
  type ReviewSummary,
} from "./reviewTypes";
import { type Element, type TransitionView, type State, type ProcessRef, type Stakeholder } from "./elementTypes";
import { type QDefinition, type QEvaluation } from "../lib/condition";
import { call } from "../http";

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
    deciders: ReviewDeciders;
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
  /**
   * Si chiude da sola con l'esito calcolato dalle risposte; null se la decide una persona. Prima dell'invio (send_to, la
   * fase che la invia) dice che cosa succederà: outcome, oppure why, cioè perché la esaminerà il team.
   */
  answers_close: {
    closed: boolean;
    outcome: ReviewOutcome | null;
    why?: "missing" | "no_score" | "no_outcome" | "directives" | "no_directives" | "blocked";
    send_to?: string;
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
  deciders: ReviewDeciders;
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
