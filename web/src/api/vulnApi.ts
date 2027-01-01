import type { WindowParams } from "../components/HistoryPages";
// API delle vulnerabilità governate: cruscotto,
// elenco con azioni in blocco, eccezioni, politica di SLA e di escalation con l'anteprima.
// Modulo a parte, caricato con le sue pagine: il bundle iniziale non cresce.
import type { ManualInfo } from "./findingsApi";
import { call, q, queryString } from "./";
import { tr } from "../i18n/core";
import { critLabel } from "../lib/criticality";
import type { OpItem } from "./vulnOpsApi";

export type Sev = "critical" | "high" | "medium" | "low";
export type Crit = "critical" | "high" | "medium" | "low" | "none";
export const SEVERITIES: Sev[] = ["critical", "high", "medium", "low"];
export const CRITICALITIES: Crit[] = ["critical", "high", "medium", "low", "none"];
export const SEV_NAME: Record<string, string> = {
  get critical() {
    return tr("governance.vulnapi.critica");
  },
  get high() {
    return tr("governance.vulnapi.alta");
  },
  get medium() {
    return tr("governance.vulnapi.media");
  },
  get low() {
    return tr("governance.vulnapi.bassa");
  },
  get info() {
    return tr("governance.vulnapi.info");
  },
};
export const CRIT_NAME: Record<Crit, string> = {
  get critical() {
    return critLabel("critical", tr("governance.vulnapi.critica"));
  },
  get high() {
    return critLabel("high", tr("governance.vulnapi.alta"));
  },
  get medium() {
    return critLabel("medium", tr("governance.vulnapi.media"));
  },
  get low() {
    return critLabel("low", tr("governance.vulnapi.bassa"));
  },
  get none() {
    return tr("governance.vulnapi.unclassified");
  },
};
export const STAGE_NAME: Record<string, string> = {
  get open() {
    return tr("governance.vulnapi.aperta");
  },
  get taken() {
    return tr("governance.vulnerabilities.presa_in_carico");
  },
  get in_progress() {
    return tr("governance.vulnapi.in_fix");
  },
  get exception() {
    return tr("governance.vulnapi.eccezione");
  },
  get resolved() {
    return tr("governance.vulnapi.risolta");
  },
  get closed() {
    return tr("governance.vulnapi.closed_automatically");
  },
  get false_positive() {
    return tr("governance.vulnapi.false_positive");
  },
  get not_affected() {
    return tr("vulnerabilities.stadio.not_affected");
  },
};

export type Esc = { name: string; days: number; to: string[] };
export type Policy = {
  matrix: Record<Sev, Record<Crit, number | null>>;
  dora_percent: number;
  exposed_percent: number;
  exposure_field: string;
  exposure_values: string[];
  soon_days: number;
  auto_assign: boolean;
  exception_notice_days: number;
  max_exception_days: number;
  escalation: Esc[];
  /** Da quale gravità «non ci riguarda» e «falso positivo» aspettano una seconda persona. */
  second_person: "off" | "critical" | "high";
  /** Giorni per i problemi già usati in attacchi; null = vale la tabella. */
  exploited_days: number | null;
  /** Regia guarda da sola gli elenchi pubblici dei problemi usati in attacchi. */
  public_lists: boolean;
  /** Giorni per revocare un segreto ancora valido; null = vale la tabella. */
  secret_days: number | null;
  /** Un segreto ancora valido si può mettere in eccezione. */
  valid_secret_waivers: boolean;
  updated_at: string | null;
  default: boolean;
};

export type Rule = {
  when: { risk_lte?: number; risk_gt?: number };
  steps: { approvers: { role?: string; body?: string; member?: string }[] }[];
};
export type IDName = { id: string; key?: string; name: string };
/** A che punto è un elenco pubblico; problem è il motivo per cui l'ultima lettura non è riuscita. */
export type PublicList = {
  name: "exploited" | "scores";
  tried_at: string | null;
  read_at: string | null;
  entries: number;
  problem: "" | "network" | "answer" | "content";
};
export type Config = {
  policy: Policy;
  exception_policy: { id: string; rules: Rule[] };
  teams: IDName[];
  groups: IDName[];
  members: IDName[];
  roles: IDName[];
  bodies: IDName[];
  fields: IDName[];
  public_lists: PublicList[];
  can_edit: boolean;
};

export type PreviewCell = { severity: Sev; criticality: Crit; open: number; overdue: number; soon: number };
export type Totals = { open: number; no_sla: number; overdue: number; soon: number };
export type Preview = {
  cells: PreviewCell[];
  proposed: Totals;
  current: Totals;
  apps: { key: string; name: string; overdue: number; now: number }[];
};

export type FindingKind = "library" | "image" | "secret" | "code" | "config" | "license" | "manual";

export type Filters = {
  /** Il tipo di problema; «all» tutti, vuoto solo librerie e immagini. */
  category?: FindingKind | "all" | "";
  team?: string;
  application?: string;
  severity?: string;
  stage?: string;
  due?: string;
  q?: string;
  mine?: boolean;
  /** Solo le vulnerabilità usate in attacchi nel mondo (catalogo KEV). */
  kev?: boolean;
  /** L'ambiente guardato (nome), «*» tutti gli ambienti; vuoto: le aperte secondo la produzione. */
  env?: string;
  /** Solo le applicazioni di terze parti (third_party) o solo quelle sviluppate da noi (internal); vuoto: tutte. */
  origin?: string;
  sort?: string;
  limit?: number;
  offset?: number;
};

export type Item = {
  id: string;
  cve: string;
  severity: Sev | "info";
  package: string | null;
  version: string | null;
  fixed_in: string | null;
  layer: string | null;
  url: string | null;
  /** Il titolo o il riassunto dell'avviso, se lo scanner lo ha riportato. */
  description?: string | null;
  stage: string;
  stage_name: string;
  first_seen: string;
  due_at: string | null;
  sla_days: number | null;
  days_left: number | null;
  overdue: boolean;
  service_id: string | null;
  service: string | null;
  application_id: string | null;
  application_key: string | null;
  application: string | null;
  /** internal o third_party. */
  application_origin?: string;
  criticality: string | null;
  dora: boolean;
  team_id: string | null;
  team: string | null;
  team_manual: boolean;
  assignee_id: string | null;
  assignee: string | null;
  exception: string | null;
  exception_status: string | null;
  exception_until: string | null;
  closed_at: string | null;
  closed_reason: string | null;
  /** Nel catalogo KEV: usata in attacchi nel mondo. */
  kev: boolean;
  /** Probabilità di attacco nei prossimi 30 giorni (EPSS), da 0 a 1. */
  epss: number | null;
  /** La dichiarazione di triage che la riguarda (VEX-n) e la sua risposta. */
  statement: string | null;
  statement_status: "not_affected" | "affected" | null;
  /** Per le chiuse da sole (solo nei dettagli): la versione in produzione alla chiusura e il change che l'ha portata. */
  closed_version?: string;
  closed_change?: string;
  /** Gli ambienti in cui gira adesso una versione del servizio che la contiene (solo nell'elenco). */
  where?: { environment: string; version: string; production: boolean }[];
  /** vulnerability, secret, code, config, license. Ciò che segue dipende dal tipo. */
  category?: string;
  file?: string;
  line?: number;
  validity?: string;
  base_image?: string;
  image_files?: string[];
  expected?: string;
  actual?: string;
  platform?: string;
  group?: string;
  test?: boolean;
  tool_state?: string;
  /** Gli aggiornamenti delle dipendenze aperti sullo stesso servizio che toccano il suo pacchetto (solo nell'elenco):
   *  ref è il riferimento della pull request, to la versione verso cui porta il pacchetto (se nota). */
  updates?: { ref: string; title: string; url: string | null; to: string }[];
};

export type VEvent = {
  at: string;
  kind: string;
  from: string | null;
  to: string | null;
  note: string;
  actor: string | null;
};
export type Exception = {
  id: string;
  key: string;
  application_id: string;
  application_key: string;
  application: string;
  reason: string;
  compensating: string;
  until: string;
  days_left: number;
  status: "pending" | "approved" | "rejected" | "expired" | "revoked";
  risk_score: number;
  risk_key: string | null;
  risk_title: string | null;
  findings: number;
  worst: string;
  requested_by: string | null;
  requested_at: string;
  decided_at: string | null;
  waiting: string[];
  kind?: "exception" | "remediation_plan";
  steps?: PlanStep[] | null;
  class_key?: string | null;
  class_name?: string | null;
  renewal_count?: number;
  max_renewals?: number | null;
  renewal_of?: string | null;
};
export type PlanStep = {
  id: string;
  ordinal: number;
  action: string;
  due: string;
  days_left: number;
  late: boolean;
  owner: string | null;
  done: boolean;
  note: string;
};
/** Il tempo di una vulnerabilità per fase, in ore (GET …/vuln/items/{id}, campo phases). */
export type PhaseHours = {
  triage_hours: number;
  fix_hours: number;
  approval_hours: number;
  release_hours: number;
  /** triage, fix, approval, exception (orologio fermo), release o done. */
  current: string;
};

export type Detail = Item & {
  event_page?: { total: number };
  /** Un segreto che funziona ancora, con regole che non ammettono un'eccezione. */
  must_revoke?: boolean;
  aliases: string[];
  events: VEvent[];
  exceptions: Exception[];
  others: Item[];
  phases?: PhaseHours;
  fixes?: FixItem[];
  path?: DepPath | null;
  manual?: ManualInfo;
};

export type KPIs = {
  open: number;
  overdue: number;
  soon: number;
  no_sla: number;
  exceptions: number;
  exceptions_pending: number;
  resolved_30d: number;
  mttr_days: number | null;
  avg_age_days: number | null;
  soon_days: number;
  critical_open: number;
  critical_prod?: number;
  /** Da correggere e usate in attacchi nel mondo (KEV). */
  kev_open?: number;
  /** Da correggere senza un team owner. */
  ownerless?: number;
  /** Da correggere senza una dichiarazione di triage. */
  untriaged?: number;
  /** Dichiarate «non ci riguarda» e ancora nei report. */
  not_affected?: number;
};
export type Aging = { severity: Sev; buckets: [number, number, number, number]; overdue: number; total: number };
export type Group = {
  id: string;
  key?: string;
  name: string;
  team?: string | null;
  criticality?: string | null;
  dora?: boolean;
  /** internal o third_party (solo per le applicazioni). */
  origin?: string;
  open: number;
  overdue: number;
  soon: number;
  critical: number;
  exceptions: number;
  oldest_overdue_days: number;
};
export type TrendPoint = { at: string; open: number; overdue: number; opened: number; closed: number };
/** Il software di terze parti da correggere, contato a prescindere dal filtro di origine. */
export type ThirdParties = { open: number; critical: number; high: number };
export type Dashboard = {
  third_party?: ThirdParties;
  kpis: KPIs;
  aging: Aging[];
  teams: Group[];
  applications: Group[];
  trend: TrendPoint[];
  /** Applicazioni con vulnerabilità da correggere e nessun team owner. */
  ownerless?: Group[];
  /** Mediane per fase (ore) delle vulnerabilità chiuse negli ultimi phase_days giorni. */
  phases?: PhaseStats;
  phase_teams?: PhaseStats[];
  phase_days?: number;
  /** Le correzioni giudicate (passo 3): totali sugli ultimi 90 giorni, da firmare e override da togliere. */
  fixes?: FixStats;
  filters: { teams: IDName[]; applications: IDName[] };
  can_act: boolean;
  can_configure: boolean;
  /** Chiude le critiche e segna i falsi positivi su ogni applicazione (permesso «Gestire le vulnerabilità»). */
  can_secure?: boolean;
};

export type PhaseStats = {
  id?: string;
  name?: string;
  count: number;
  triage_hours: number | null;
  fix_hours: number | null;
  approval_hours: number | null;
  release_hours: number | null;
  critical: number;
  critical_within_48h: number;
};

// ---------------------------------------------------------------------
// Triage (dichiarazioni VEX) e vista per CVE

/** closed: niente di aperto, nessun triage da fare. */
export type Triage = "none" | "partial" | "affected" | "not_affected" | "closed";
export type CVERow = {
  cve: string;
  severity: Sev | "info";
  kev: boolean;
  epss: number | null;
  applications: number;
  open: number;
  overdue: number;
  not_affected: number;
  exception: number;
  closed: number;
  total: number;
  due_at: string | null;
  first_seen: string;
  packages: string[];
  fixed_in: string | null;
  triage: Triage;
  statements: number;
  /** Tra quelle aperte, quante sono già corrette in una versione pronta e aspettano solo il rilascio. */
  ready?: number;
};
export type Statement = {
  id: string;
  number: number;
  code: string;
  cve: string;
  package: string | null;
  application_id: string | null;
  application_key: string | null;
  application: string | null;
  status: "not_affected" | "affected";
  justification: string | null;
  note: string;
  until: string;
  created_by: string | null;
  created_at: string;
  revoked_at: string | null;
  revoked_by: string | null;
  revoke_note: string;
  state: "active" | "expired" | "revoked";
  findings: number;
  can_revoke: boolean;
};
export type Handoff = {
  owner: string;
  backup: string;
  ticket: string;
  change: string;
  next: string;
  revision: number;
  owner_name: string;
  backup_name: string;
  owner_active: boolean;
  backup_active: boolean;
  by: string;
  at: string;
};
type HandoffInput = Pick<Handoff, "revision" | "owner" | "backup" | "ticket" | "change" | "next"> & {
  previous: string;
};
export type CVEDetail = Omit<CVERow, "statements"> & {
  statement_page?: { total: number };
  page?: { total: number };
  services: string[];
  advisory?: string;
  urls: string[];
  can_assign: boolean;
  handoffs: Record<string, Handoff>;
  campaign_references?: Record<string, { at: string; due_at: string; rule: "sla" | "sample48" | "planning" }>;
  aliases: string[];
  items: Item[];
  statements: Statement[];
  can_declare_all: boolean;
  declarable_applications: IDName[];
  justifications: string[];
  max_days: number;
  /** Le correzioni che la dichiarano corretta, in qualunque servizio, e le ultime richieste «Prepara la correzione». */
  fixes: FixItem[];
  operations: OpItem[];
};
export type CVEFilters = Filters & {
  stage?: "" | "all" | "untriaged";
  due?: "" | "overdue";
  sort?: "" | "applications" | "age" | "epss";
};
export type StatementBody = {
  cve: string;
  package?: string;
  application?: string;
  status: string;
  justification?: string;
  note: string;
  until: string;
};
export type StatementResult = { statement: Statement; applied: number; ended: number; waiting: number };

// ---------------------------------------------------------------------
// Correzioni giudicate (passo 3; internal/modules/devsecops/metrics/fixes.go e remedy/fixview.go)

export type Verdict = "green" | "yellow" | "red";
export type FixStatus = "proposed" | "ready" | "merged" | "released" | "failed" | "abandoned" | "withdrawn";
export type FixItem = {
  id: string;
  number: number;
  /** FX-n */
  code: string;
  service_id: string;
  service: string;
  application_id: string | null;
  application_key: string | null;
  application: string | null;
  criticality: string | null;
  ref: string;
  base_version: string;
  version: string;
  status: FixStatus;
  engine: string;
  url: string | null;
  strategy: "none" | "update" | "major" | "override";
  verdict: Verdict;
  recheck: "pending" | "ok" | "mismatch" | "na";
  fixed: string[];
  first_at: string;
  updated_at: string;
  released_at: string | null;
  withdrawn_at: string | null;
  /** none: verde o già firmata; pending: aspetta una firma; rejected: respinta. */
  approval: "none" | "pending" | "rejected";
  approved_level: string;
  approval_asked_at: string | null;
  approvals: number;
  approvals_needed: number;
  /** Chi firma: security, o security_or_lead per il giallo. */
  sign_by?: "security" | "security_or_lead";
};
export type FixChange = { package: string; from: string; to: string; strategy: string; parent: string; layer: string };
export type FixCheck = { name: string; before: string; after: string };
export type FixReason = { level: Verdict; code: string; text: string };
export type FixDecision = {
  member: string | null;
  decision: "approved" | "rejected";
  level: string;
  note: string;
  at: string;
};
export type FixStep = { at: string | null; kind: string; text: string; done: boolean };
export type FixDetail = FixItem & {
  branch: string;
  summary: string;
  changes: FixChange[];
  checks: FixCheck[] | null;
  tests_before: number | null;
  tests_after: number | null;
  coverage_before: number | null;
  coverage_after: number | null;
  code_files: number | null;
  code_lines: number | null;
  remaining: string[];
  overrides: string[];
  reasons: FixReason[];
  decisions: FixDecision[];
  findings: Item[];
  timeline: FixStep[];
  withdrawn_by: string | null;
  withdraw_note: string;
  can_decide: boolean;
  can_withdraw: boolean;
  clean: boolean;
};
export type FixStats = {
  total: number;
  green: number;
  yellow: number;
  red: number;
  withdrawn: number;
  pending: number;
  override_debts: number;
};
export type OverrideDebt = {
  service: string;
  service_id: string;
  application_key: string | null;
  application: string | null;
  package: string;
  fix: string | null;
  opened_at: string;
  days: number;
};
export type FixClass = "update" | "major" | "override";
export type FixCrit = "low" | "medium" | "high" | "critical";
export type FixPolicy = {
  matrix: Record<FixClass, Record<FixCrit, Verdict>>;
  max_coverage_drop: number;
  max_code_lines_green: number;
  require_tests: boolean;
  approvers: "security" | "security_or_lead";
  red_two_people: boolean;
};
export type FixPolicyView = {
  policy: FixPolicy;
  default: boolean;
  can_configure: boolean;
  strategies: string[];
  classes: string[];
  criticalities: string[];
};
export type FixFilters = {
  status?: "" | "open" | "pending" | "withdrawn" | "all";
  verdict?: string;
  application?: string;
  service?: string;
  q?: string;
  limit?: number;
  offset?: number;
};

// ---------------------------------------------------------------------
// Azioni in blocco

/** Come il pacchetto arriva nel servizio: direct, transitive, o unknown (lo SBOM non lo dice). */
export type DepPath = { kind: "direct" | "transitive" | "unknown"; via: string[]; scope: string; reason?: string };
export type BulkBody = { ids: string[]; action: string; team?: string; assignee?: string; note?: string };
/** reserved: quante, tra le saltate, chiude solo chi fa sicurezza o il referente del team owner. */
export type BulkResult = { changed: number; skipped: number; notes: string[]; reserved?: number; waiting?: number };
export type ExceptionBody = {
  ids: string[];
  reason: string;
  until: string;
  compensating?: string;
  risk?: string;
  kind?: "exception" | "remediation_plan";
  steps?: { action: string; due: string }[];
};

const qs = (f: Parameters<typeof queryString>[0]) => queryString(f, "1");

export const vulnApi = {
  dashboard: (f: Filters) => call<Dashboard>("GET", `/devsecops/vuln/dashboard${qs(f)}`),
  items: (f: Filters) =>
    call<{ items: Item[]; total: number; distinct: number }>("GET", `/devsecops/vuln/items${qs(f)}`),
  item: (id: string, page: WindowParams) => call<Detail>("GET", `/devsecops/vuln/items/${q(id)}${qs(page)}`),
  handoff: (id: string, input: HandoffInput) => call<void>("PUT", `/devsecops/vuln/items/${q(id)}/handoff`, input),
  bulk: (b: BulkBody) => call<BulkResult>("POST", "/devsecops/vuln/bulk", b),
  exceptions: (status: string, page: WindowParams) =>
    call<{ items: Exception[]; page: { total: number } }>(
      "GET",
      `/devsecops/vuln/exceptions${qs({ status, ...page })}`,
    ),
  requestException: (b: ExceptionBody) => call<{ items: Exception[] }>("POST", "/devsecops/vuln/exceptions", b),
  setRisk: (id: string, risk: string) => call<Exception>("PATCH", `/devsecops/vuln/exceptions/${q(id)}`, { risk }),
  revoke: (id: string, comment: string) =>
    call<Exception>("POST", `/devsecops/vuln/exceptions/${q(id)}/revoke`, { comment }),
  risks: (text = "") => call<{ items: IDName[] }>("GET", `/devsecops/vuln/risks?q=${q(text)}`),
  config: () => call<Config>("GET", "/devsecops/vuln/config"),
  cves: (f: CVEFilters) => call<{ items: CVERow[]; total: number }>("GET", `/devsecops/vuln/cves${qs(f)}`),
  cve: (cve: string, f: Filters & { search?: string; rows?: boolean } = {}) =>
    call<CVEDetail>("GET", `/devsecops/vuln/cves/${q(cve)}${qs(f)}`),
  statements: (state: string, page: WindowParams & { search?: string }, cve = "") =>
    call<{ items: Statement[]; page: { total: number } }>(
      "GET",
      `/devsecops/vuln/statements${qs({ state, ...page, cve, related: !!cve })}`,
    ),
  createStatement: (b: StatementBody) => call<StatementResult>("POST", "/devsecops/vuln/statements", b),
  revokeStatement: (id: string, note: string) =>
    call<StatementResult>("POST", `/devsecops/vuln/statements/${q(id)}/revoke`, { note }),
  fixes: (f: FixFilters) => call<{ items: FixItem[]; total: number }>("GET", `/devsecops/vuln/fixes${qs(f)}`),
  fix: (id: string) => call<FixDetail>("GET", `/devsecops/vuln/fixes/${q(id)}`),
  decideFix: (id: string, decision: "approved" | "rejected", note: string) =>
    call<FixDetail>("POST", `/devsecops/vuln/fixes/${q(id)}/decision`, { decision, note }),
  withdrawFix: (id: string, note: string) =>
    call<FixDetail>("POST", `/devsecops/vuln/fixes/${q(id)}/withdraw`, { note }),
  overrideDebts: (page: WindowParams & { search: string }) =>
    call<{ items: OverrideDebt[]; page: { total: number } }>("GET", `/devsecops/vuln/override-debts${qs({ ...page })}`),
  fixPolicy: () => call<FixPolicyView>("GET", "/devsecops/vuln/config/fix-policy"),
  saveFixPolicy: (p: FixPolicy) =>
    call<{ policy: FixPolicyView; recomputed: number }>("PUT", "/devsecops/vuln/config/fix-policy", p),
  savePolicy: (p: Policy) => call<{ policy: Policy; recomputed: number }>("PUT", "/devsecops/vuln/config/policy", p),
  previewPolicy: (p: Policy) => call<Preview>("POST", "/devsecops/vuln/config/policy/preview", p),
  saveExceptionPolicy: (rules: Rule[]) =>
    call<{ id: string; rules: Rule[] }>("PUT", "/devsecops/vuln/config/exception-policy", { rules }),
};

// ---------------------------------------------------------------------
// Utilità condivise dalle due pagine

/** Giorni effettivi di una casella con i fattori DORA ed esposizione (come il server: arrotondati, almeno 1). */
export function effectiveDays(
  base: number | null,
  dora: boolean,
  exposed: boolean,
  p: Pick<Policy, "dora_percent" | "exposed_percent">,
): number | null {
  if (base == null) return null;
  const v = base * (dora ? p.dora_percent / 100 : 1) * (exposed ? p.exposed_percent / 100 : 1);
  return Math.max(1, Math.round(v));
}
