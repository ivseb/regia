// «Chi approva»: politiche di approvazione modificabili (internal/api/approvals/approval_policies.go,
// docs/development/who-approves.md).
import { call } from "./";

/** Condizione di una regola. Importi in centesimi; il rischio è un punteggio; `if` è la condizione libera sui dati dell'elemento. */
export type When = {
  amount_lte?: number;
  amount_gt?: number;
  driver?: string;
  risk_lte?: number;
  risk_gt?: number;
  if?: string;
};
/** Un approvatore: ruolo sull'oggetto, organo di governance (il suo id o, nelle politiche di prima, il tipo), gruppo o persona precisa. */
export type Approver = { role?: string; body?: string; member?: string; group?: string };
/** «all»: devono firmare tutti; «any»: ne basta uno. Senza scelta vale «tutti». */
export type StepMode = "all" | "any";
/** Gli approvatori di un passo decidono insieme; i passi vanno uno dopo l'altro. */
export type Step = { approvers: Approver[]; mode?: StepMode; independent?: boolean };
/** automatic: la scelta «nessuna firma» dei cancelli di fase; la regola non ha passi e il cancello si apre da solo. */
export type Rule = { when: When; steps: Step[]; automatic?: boolean };
export type Outcomes = { approve: string; reject: string; defer: string };
/** due_days: giorni lavorativi per decidere, 0 o assente = nessuna scadenza (approval/reminders.go). */
export type Rules = { outcomes: Outcomes; rules: Rule[]; due_days?: number };

export type Area =
  | "process"
  | "kb_document"
  | "budget"
  | "budget_transfer"
  | "risk_acceptance"
  | "exception"
  | "vuln_exception"
  | "gate_override"
  | "test_acceptance"
  | "project_gate"
  | "change_request"
  | "other";

export type Thresholds = "amount" | "risk" | "none" | "any";

export type PolicySummary = {
  id: string;
  name: string;
  stage: string;
  type: string;
  area: Area;
  processes: { key: string; name: string; phase: string }[];
  thresholds: Thresholds;
  /** Tipo i cui dati si usano nella condizione libera; vuoto = la condizione libera qui non si scrive. */
  fact_type?: string;
  /** Politiche senza tipo unico (budget, trasferimenti): i tipi coinvolti, di cui si usano i dati comuni. */
  fact_types?: string[] | null;
  needs_steps: boolean;
  has_outcomes: boolean;
  version: number;
  updated_at: string | null;
  updated_by: string | null;
  can_edit: boolean;
  perm: string;
  /** I responsabili veri (owner) o, se non ce ne sono, i ruoli e i gruppi che hanno il permesso d'area. */
  managed_by: { kind: "role" | "group" | "person"; name: string; owner?: boolean; people?: number }[];
  open_requests: number;
};

export type PolicyDetail = PolicySummary & {
  rules: Rules;
  /** "role:<chiave>", "body:<id dell'organo o tipo>", "group:<id>", "member:<id>" → nome. */
  names: Record<string, string>;
  /** "body:<tipo>" → gli organi di quel tipo quando sono più d'uno: va scelto quello preciso. */
  ambiguous?: Record<string, Choice[]>;
  phases: string[];
};

export type ChangeCode =
  | "rule_added"
  | "rule_removed"
  | "threshold_changed"
  | "steps_changed"
  | "signature_dropped"
  | "signature_required"
  | "outcome_changed"
  | "open_requests"
  | "none"
  | "due_days_changed"
  | "role_missing_open"
  | "step_without_people"
  | "step_mode_changed"
  | "step_independence_changed";
export type PolicyChange = { code: ChangeCode; params?: Record<string, unknown> };
export type PolicyPreview = { changes: PolicyChange[]; open_requests: number; version: number };

export type PolicyVersion = {
  version: number;
  current: boolean;
  by: string | null;
  at: string | null;
  replaced_by: string | null;
  replaced_at: string | null;
  rules: Rules;
};

export type Choice = { key: string; name: string };

export type PolicyFilter = { process?: string; stage?: string; area?: Area };

export const whoApprovesApi = {
  list: (f: PolicyFilter) => {
    const q = new URLSearchParams(Object.entries(f).filter(([, v]) => v) as [string, string][]).toString();
    return call<{ items: PolicySummary[] }>("GET", `/approval-policies${q ? `?${q}` : ""}`);
  },
  get: (id: string) => call<PolicyDetail>("GET", `/approval-policies/${id}`),
  history: (id: string) => call<{ items: PolicyVersion[] }>("GET", `/approval-policies/${id}/history`),
  preview: (id: string, rules: Rules) => call<PolicyPreview>("POST", `/approval-policies/${id}/preview`, { rules }),
  /** `restoredFrom`: la versione da cui si è partiti con «Torna a questa versione» (finisce nell'audit). */
  save: (id: string, version: number, rules: Rules, restoredFrom?: number) =>
    call<PolicyDetail>("PUT", `/approval-policies/${id}`, {
      version,
      rules,
      ...(restoredFrom ? { restored_from_version: restoredFrom } : {}),
    }),
  create: (stage: string, rules: Rules) => call<PolicyDetail>("POST", "/approval-policies", { stage, rules }),
  approvers: () => call<{ roles: Choice[]; bodies: Choice[]; groups: Choice[] }>("GET", "/approval-policies/approvers"),
};
