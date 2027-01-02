// Client della gestione dei test (docs/development/test-management.md): piano dei test con casi,
// passi versionati, cartelle e copertura di story, epic, bug e requisiti.
import { call, q, queryString } from "./";

const B = "/testing";

export type Can = { write: boolean; execute: boolean; admin: boolean };
export type Ref = { id: string; key: string; title: string };
export type Step = { action: string; expected: string; data: string };
export type Outcome = "passed" | "failed" | "blocked" | "not_completed" | "no_run" | "na";

export type TestSpace = { id: string; key: string; name: string; cases: number; write: boolean };
export type Folder = { id: string; parent_id: string | null; name: string; position: number; cases: number };

export type CaseBrief = {
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  kind: "manual" | "automated";
  folder_id: string | null;
  steps: number;
  application: Ref | null;
  covers: number;
  last_outcome: Outcome | null;
  last_run_at: string | null;
};

export type Cover = {
  id: string;
  key: string;
  title: string;
  type: string;
  type_name: string;
  state: string;
  state_category: string;
};

export type CaseView = CaseBrief & {
  space_key: string;
  folder: Folder | null;
  folder_path: string;
  automation_key: string;
  preconditions: string;
  step_list: Step[];
  steps_version: number;
  imported: boolean;
  links: AttachmentLink[];
  verifies: Cover[];
  /** Il responsabile del caso. */
  assignee: { id: string; name: string } | null;
  can: { edit: boolean };
};

export type CaseVersion = {
  version: number;
  preconditions: string;
  steps: Step[];
  created_by: string;
  created_at: string;
};

export type Plan = { space: TestSpace; folders: Folder[]; items: CaseBrief[]; total: number; can: Can };
export type PlanFilter = {
  space: string;
  folder?: string;
  deep?: boolean;
  q?: string;
  kind?: string;
  state?: string;
  limit?: number;
  offset?: number;
};

export type CaseInput = {
  space: string;
  folder_id?: string;
  title: string;
  description?: string;
  kind?: "manual" | "automated";
  application?: string;
  automation_key?: string;
  preconditions?: string;
  steps?: Step[];
  verifies?: string[];
};

export type CaseUpdate = {
  folder_id?: string;
  kind?: "manual" | "automated";
  application?: string;
  automation_key?: string;
  preconditions?: string;
  steps?: Step[];
  steps_version?: number;
  /** Id della persona; vuoto = nessuno. */
  assignee?: string;
};

export type CoveredCase = CaseBrief & { via: Cover | null };
export type Coverage = {
  element: Cover;
  cases: CoveredCase[];
  summary: { cases: number; passed: number; failed: number; not_run: number };
  can: Can;
};

// Casi di test proposti dall'AI per una story (funzione «test_cases»).
export type AICaseProposal = {
  id: string;
  title: string;
  preconditions: string;
  steps: Step[];
  reason: string;
  confidence: "high" | "medium" | "low";
  status: string;
  /** Origine: «regia» (il modello di Regia) o «mcp» (scritta dall'assistente di un client MCP). */
  origin?: "regia" | "mcp";
  created_at: string;
};
export type AICaseProposals = {
  story: string;
  story_id: string;
  space_key: string;
  existing?: number;
  skipped?: number;
  proposals: AICaseProposal[];
};
// Regressione per rischio di un ciclo (funzione «regression», AI facoltativa).
export type RiskReason = {
  kind: "changed" | "files" | "failed" | "bugs" | "dependent" | "application";
  points: number;
  ref?: string;
  title?: string;
  path?: string;
  more?: number;
  at?: string;
  via?: string;
  level?: number;
};
export type RegressionProposal = {
  id: string;
  case_id: string;
  case_key: string;
  case_title: string;
  score: number;
  reasons: RiskReason[];
  ai: boolean;
  ai_reason: string;
  status: string;
  created_at: string;
};
export type ServiceChanges = {
  service_id: string;
  service: string;
  basis: "release" | "unreleased";
  from: string | null;
  to: string;
  commits: number;
};
export type RegressionView = {
  proposals: RegressionProposal[];
  ai_ready: boolean;
  ai: boolean;
  ai_error?: string;
  services?: ServiceChanges[];
  changed?: number;
  files?: number;
  dependents?: number;
};
export type RegressionDecided = {
  added: string[];
  failed: { id: string; case_key: string; error: string }[];
  discarded: number;
  proposals: RegressionProposal[];
};

export type AICaseAccept = { id: string; title?: string; preconditions?: string; steps?: Step[] };
export type AICaseDecision = {
  element: string;
  space?: string;
  folder_id?: string;
  accept?: AICaseAccept[];
  discard?: string[];
};
export type AICaseDecided = {
  created: { id: string; case_id: string; case_key: string; title: string; edited: boolean }[];
  failed: { id: string; title: string; error: string }[];
  discarded: number;
  proposals: AICaseProposal[];
};

export type Counts = {
  planned: number;
  passed: number;
  failed: number;
  blocked: number;
  not_completed: number;
  no_run: number;
  na: number;
};
export type CycleBrief = {
  id: string;
  name: string;
  origin: "native" | "import";
  status: "open" | "closed";
  application: Ref | null;
  version: string;
  environment: string;
  change_number: string;
  starts_on: string | null;
  ends_on: string | null;
  counts: Counts;
  mine: number;
  /** Tipo del ciclo (null = «senza tipo»: cicli importati o di prima) e progetto a cui appartiene. */
  kind: CycleKind | null;
  project: Ref | null;
  acceptance_status: AcceptanceStatus;
};
export const CYCLE_KINDS = ["system", "integration", "acceptance", "regression", "performance", "security"] as const;
export type CycleKind = (typeof CYCLE_KINDS)[number];
export type AcceptanceStatus = "none" | "requested" | "signed" | "rejected";
export type DefectLimits = { critical?: number; high?: number; medium?: number };
/** Criteri di uscita: i campi assenti seguono i predefiniti del tipo. */
export type ExitCriteria = {
  min_executed_pct?: number;
  max_failed?: number;
  max_blocked?: number;
  max_open_defects?: DefectLimits;
  requirements_covered?: boolean;
};
export type ExitLine = {
  key: string;
  want: number;
  got: number;
  total: number;
  ok: boolean;
  items: string[];
  text: string;
};
export type ExitResult = { met: boolean; kind: string; criteria: ExitCriteria; lines: ExitLine[] };
export type AcceptanceView = {
  status: AcceptanceStatus;
  signed_by: string | null;
  signed_at: string | null;
  note: string;
  request_id: string | null;
  can_request: boolean;
  /** Perché non si può chiedere: kind, requested, signed, empty, results, permission, context, policy, signer, self. */
  why?: string;
  /** Ciclo senza progetto: chi firmerà e dove è indicato, oppure il ruolo che manca e l'applicazione su cui indicarlo. */
  signer?: { names: string[]; kind: "change" | "request" | "application"; on: Ref };
  missing?: { role: string; application?: Ref };
  step_id?: string;
};
export type CycleItem = {
  case_state?: string;
  revision?: number;
  tested_revision?: number;
  variant?: string;
  id: string;
  case_id: string | null;
  case_key: string;
  case_title: string;
  kind: "manual" | "automated";
  steps: number;
  status: Outcome;
  assignee_id: string | null;
  assignee: string;
  last_run_at: string | null;
  open_run_id: string | null;
  last_run_id: string | null;
  defects: number;
  folder_path: string;
};
export type DefectBrief = {
  id: string;
  key: string;
  summary: string;
  status: string;
  open: boolean;
  severity: string;
  url: string;
  element_key: string | null;
};
export type CycleView = CycleBrief & {
  description: string;
  items: CycleItem[];
  defects: DefectBrief[];
  /** classify: di un ciclo importato si indicano tipo, criteri e consegna; il resto viene dallo strumento di origine. */
  can: { edit: boolean; execute: boolean; classify?: boolean };
  /** Chi concede i ruoli dei test (amministratori), per chi non può eseguire o modificare il ciclo. */
  access_from?: string[];
  exit?: ExitResult;
  exit_criteria?: ExitCriteria;
  acceptance?: AcceptanceView;
  suggested_project?: Ref;
};
export type CycleInput = Partial<{
  name: string;
  application: string;
  version: string;
  environment: string;
  change_number: string;
  starts_on: string;
  ends_on: string;
  description: string;
  status: "open" | "closed";
  /** «» toglie il tipo o il progetto. */
  kind: CycleKind | "";
  project: string;
  exit_criteria: ExitCriteria;
}>;
export type CycleFilter = {
  application?: string;
  status?: string;
  mine?: boolean;
  q?: string;
  kind?: string;
  project?: string;
};

/** Ciò che si firma dal passo: il riepilogo del ciclo di accettazione o la versione di un documento controllato. */
export type AcceptanceReview = {
  obligations?: { name: string; mandatory: boolean; signer: string; status: string }[];
  conditions?: {
    ref: string;
    owner: string;
    verifier: string;
    rationale: string;
    workaround: string;
    target_version: string;
    due_on: string;
  }[];
  cycle: CycleBrief;
  project: Ref;
  exit: ExitResult;
  cases: {
    key: string;
    title: string;
    status: Outcome;
    defects: number;
    revision?: number;
    library_revision?: number;
    case_state?: string;
  }[];
  defects: { key: string; summary: string; severity: string }[];
  matrix: { rows: TraceRow[]; kinds: string[]; total: number; shown: number; uncovered: number };
  status: AcceptanceStatus;
  note: string;
  /** Quando sono stati fotografati i dati mostrati (alla richiesta della firma) e se da allora sono cambiati. */
  snapshot_at?: string;
  changed?: boolean;
};
export type PageToSign = {
  key: string;
  title: string;
  space: string;
  version: number;
  author: string;
  note: string;
  created_at: string;
  body: string;
  stage: string;
};
/** La decisione già presa sul passo: la pagina la mostra invece dei pulsanti. */
export type StepDecided = { outcome: string; by: string; at: string; note: string; mine?: boolean };
export type StepSign = ({ kind: "test_acceptance"; review: AcceptanceReview } | { kind: "page"; page: PageToSign }) & {
  decided?: StepDecided | null;
  /** Chi ha chiesto la firma, per fargli una domanda prima di decidere. */
  asked?: { by: string; email?: string; at: string } | null;
};

export type TraceRow = {
  source_key?: string;
  verification_method?: "manual" | "evidence" | "audit" | "pentest";
  business: Ref | null;
  element: Ref;
  type: string;
  type_name: string;
  state: string;
  cases: { id: string; key: string; title: string; outcome: string }[];
  outcomes: Record<string, string>;
  open_defects: Ref[];
  covered: boolean;
};
export type TraceMatrix = {
  truncated: boolean;
  project: Ref;
  kinds: string[];
  rows: TraceRow[];
  summary: { total: number; uncovered: number; with_defects: number };
};

export type StepStatus = "passed" | "failed" | "blocked" | "na" | "no_run";
export type RunStep = {
  position: number;
  action: string;
  expected: string;
  data: string;
  status: StepStatus;
  actual: string;
  bug: Ref | null;
  executed_at: string | null;
};
export type CycleRef = {
  id: string;
  name: string;
  version: string;
  environment: string;
  change_number: string;
  application: string;
};
export type RunView = {
  variant?: string;
  id: string;
  origin: string;
  status: Outcome;
  in_progress: boolean;
  case: Ref | null;
  case_version: number | null;
  preconditions: string;
  cycle: CycleRef | null;
  item_id: string | null;
  tester: string;
  started_at: string | null;
  executed_at: string | null;
  duration_seconds: number | null;
  notes: string;
  url: string;
  links: AttachmentLink[];
  steps: RunStep[];
  bug_spaces: string[];
  bug_priorities: string[];
  can: { execute: boolean; bug: boolean };
};
export type CaseRun = {
  variant?: string;
  id: string;
  origin: string;
  status: Outcome;
  in_progress: boolean;
  cycle: string;
  cycle_id: string | null;
  version: string;
  environment: string;
  tester: string;
  executed_at: string | null;
  case_version: number | null;
};
export type MyItem = CycleItem & { cycle: CycleRef };

export type AttachmentLink = { name: string; size: number; url: string };

export type ImportOptions = {
  history_from?: string;
  runs: boolean;
  run_steps: boolean;
  defects: boolean;
  users: Record<string, string>;
};
export type ImportInput = {
  integration: string;
  project: string;
  space?: string;
  application?: string;
  options: ImportOptions;
};
export type ImportView = {
  id: string;
  integration_id: string;
  domain: string;
  project: string;
  space: string;
  application: Ref | null;
  options: ImportOptions;
  status: "queued" | "running" | "done" | "failed" | "cancelled" | "rolled_back";
  phase: string;
  counts: Record<string, number>;
  error: string;
  created_by: string;
  created_at: string;
  started_at: string | null;
  finished_at: string | null;
};
export type ImportSource = { id: string; name: string; projects: string[] };
export type ImportPreview = {
  counts: Record<string, number>;
  users: { login: string; runs: number; member_id: string | null; member_name: string }[];
  existing: Record<string, number>;
};

export type TestSource = "alm" | "native" | "both";
export type TestSettings = {
  source: TestSource;
  junit_space: string | null;
  applications: { application: Ref; source: TestSource; updated_at: string }[];
  alm: { integrations: number; test_sets: number };
  native: { cases: number; cycles: number };
  updated_at: string | null;
  can: Can;
  /** Criteri di uscita in vigore per tipo di ciclo. */
  exit_defaults?: Record<string, ExitCriteria>;
};

export const testingApi = {
  setup: () => call<{ ready: true }>("POST", `${B}/setup`),
  spaces: () => call<{ items: TestSpace[] }>("GET", `${B}/spaces`),
  plan: (f: PlanFilter) => call<Plan>("GET", `${B}/plan${queryString(f)}`),
  createFolder: (space: string, name: string, parent_id?: string | null) =>
    call<Folder>("POST", `${B}/folders`, { space, name, parent_id: parent_id ?? null }),
  updateFolder: (id: string, patch: { name?: string; parent_id?: string; position?: number }) =>
    call<Folder>("PUT", `${B}/folders/${q(id)}`, patch),
  deleteFolder: (id: string) => call<void>("DELETE", `${B}/folders/${q(id)}`),
  createCase: (c: CaseInput) => call<CaseView>("POST", `${B}/cases`, c),
  getCase: (ref: string) => call<CaseView>("GET", `${B}/cases/${q(ref)}`),
  updateCase: (ref: string, u: CaseUpdate) => call<CaseView>("PUT", `${B}/cases/${q(ref)}`, u),
  versions: (ref: string) => call<{ items: CaseVersion[] }>("GET", `${B}/cases/${q(ref)}/versions`),
  link: (ref: string, target: string) => call<Cover>("POST", `${B}/cases/${q(ref)}/verifies`, { target }),
  unlink: (ref: string, target: string) => call<void>("DELETE", `${B}/cases/${q(ref)}/verifies?target=${q(target)}`),
  coverage: (ref: string) => call<Coverage>("GET", `${B}/coverage/${q(ref)}`),
  aiOpen: (story: string) => call<AICaseProposals>("GET", `${B}/ai/proposals?element=${q(story)}`),
  aiPropose: (story: string) => call<AICaseProposals>("POST", `${B}/ai/proposals`, { element: story }),
  aiDecide: (d: AICaseDecision) => call<AICaseDecided>("POST", `${B}/ai/proposals/decide`, d),
  regressionOpen: (cycle: string) => call<RegressionView>("GET", `${B}/cycles/${q(cycle)}/regression`),
  regressionPropose: (cycle: string) => call<RegressionView>("POST", `${B}/cycles/${q(cycle)}/regression`),
  regressionDecide: (cycle: string, d: { accept?: string[]; discard?: string[] }) =>
    call<RegressionDecided>("POST", `${B}/cycles/${q(cycle)}/regression/decide`, d),
  caseRuns: (ref: string, page: { limit: number; offset: number }) =>
    call<{ items: CaseRun[]; total: number }>("GET", `${B}/cases/${q(ref)}/runs${queryString(page)}`),

  cycles: (f: CycleFilter = {}) => call<{ items: CycleBrief[] }>("GET", `${B}/cycles${queryString(f)}`),
  createCycle: (c: CycleInput) => call<CycleView>("POST", `${B}/cycles`, c),
  cycle: (id: string) => call<CycleView>("GET", `${B}/cycles/${q(id)}`),
  updateCycle: (id: string, c: CycleInput) => call<CycleView>("PUT", `${B}/cycles/${q(id)}`, c),
  requestAcceptance: (id: string) => call<CycleView>("POST", `${B}/cycles/${q(id)}/acceptance`),
  stepSign: (step: string) => call<StepSign>("GET", `/approvals/steps/${q(step)}/signature`),
  traceability: (project: string, f: { uncovered?: boolean; defects?: boolean } = {}) =>
    call<TraceMatrix>(
      "GET",
      `/projects/${q(project)}/traceability${queryString({ uncovered: f.uncovered, defects: f.defects })}`,
    ),
  traceabilityCsv: (project: string) => `/api/v1/projects/${q(project)}/traceability.csv`,
  planCases: (
    id: string,
    p: {
      from_cycle?: string;
      variants?: string[];
      cases?: string[];
      folder?: string;
      deep?: boolean;
      assignee?: string;
    },
  ) => call<{ added: number; skipped: number }>("POST", `${B}/cycles/${q(id)}/items`, p),
  assignItem: (id: string, assignee: string) => call<void>("PUT", `${B}/items/${q(id)}`, { assignee }),
  removeItem: (id: string) => call<void>("DELETE", `${B}/items/${q(id)}`),
  startRun: (itemId: string) => call<RunView>("POST", `${B}/items/${q(itemId)}/runs`),
  mine: () => call<{ items: MyItem[] }>("GET", `${B}/mine`),
  run: (id: string) => call<RunView>("GET", `${B}/runs/${q(id)}`),
  recordStep: (id: string, n: number, s: { status?: StepStatus; actual?: string }) =>
    call<RunView>("PUT", `${B}/runs/${q(id)}/steps/${n}`, s),
  bugFromStep: (
    id: string,
    n: number,
    b: { severity?: string; space?: string; title?: string; priority?: string; notes?: string },
  ) => call<RunView>("POST", `${B}/runs/${q(id)}/steps/${n}/bug`, b),
  /** Collega al passo un bug che c'è già (anche a esecuzione conclusa). */
  linkBug: (id: string, n: number, bug: string) => call<RunView>("PUT", `${B}/runs/${q(id)}/steps/${n}/bug`, { bug }),
  /** Stacca dal passo il bug collegato. */
  unlinkBug: (id: string, n: number) => call<RunView>("DELETE", `${B}/runs/${q(id)}/steps/${n}/bug`),
  finishRun: (id: string, f: { status?: string; notes?: string } = {}) =>
    call<RunView>("POST", `${B}/runs/${q(id)}/finish`, f),
  abortRun: (id: string) => call<void>("DELETE", `${B}/runs/${q(id)}`),
  settings: () => call<TestSettings>("GET", `${B}/settings`),
  saveSettings: (p: { source?: TestSource; junit_space?: string; exit_defaults?: Record<string, ExitCriteria> }) =>
    call<TestSettings>("PUT", `${B}/settings`, p),
  setAppSource: (app: string, source: TestSource | "") =>
    call<TestSettings>("PUT", `${B}/settings/applications/${q(app)}`, { source }),
  imports: () => call<{ items: ImportView[] }>("GET", `${B}/alm-imports`),
  importSources: () => call<{ items: ImportSource[] }>("GET", `${B}/alm-imports/sources`),
  importPreview: (i: ImportInput) => call<ImportPreview>("POST", `${B}/alm-imports/preview`, i),
  startImport: (i: ImportInput) => call<ImportView>("POST", `${B}/alm-imports`, i),
  importAction: (id: string, action: "cancel" | "retry" | "rollback") =>
    call<ImportView>("POST", `${B}/alm-imports/${q(id)}/${action}`),
};

export { executedPct } from "../pages/test/context";

/** Esito che i passi danno all'esecuzione (come il server): un fallito vince, poi un bloccato. */
export function runOutcome(steps: RunStep[]): Outcome {
  if (steps.some((s) => s.status === "failed")) return "failed";
  if (steps.some((s) => s.status === "blocked")) return "blocked";
  if (steps.length > 0 && steps.every((s) => s.status === "na")) return "na";
  if (steps.length > 0 && steps.every((s) => s.status === "passed" || s.status === "na")) return "passed";
  return "not_completed";
}

/** Albero delle cartelle: figli per genitore (null = radice), nell'ordine dato dal server. */
export function folderChildren(folders: Folder[]): Map<string | null, Folder[]> {
  const m = new Map<string | null, Folder[]>();
  for (const f of folders) {
    const k = f.parent_id ?? null;
    (m.get(k) ?? m.set(k, []).get(k)!).push(f);
  }
  return m;
}

/** Casi nella cartella e nelle sue sottocartelle. */
export function folderTotal(id: string, children: Map<string | null, Folder[]>, byId: Map<string, Folder>): number {
  let n = byId.get(id)?.cases ?? 0;
  for (const c of children.get(id) ?? []) n += folderTotal(c.id, children, byId);
  return n;
}

/** Percorso «A / B» di una cartella. */
export function folderPathOf(id: string | null, byId: Map<string, Folder>): string {
  const parts: string[] = [];
  let cur = id ? byId.get(id) : undefined;
  for (let i = 0; cur && i < 50; i++) {
    parts.unshift(cur.name);
    cur = cur.parent_id ? byId.get(cur.parent_id) : undefined;
  }
  return parts.join(" / ");
}

/** Passi da salvare: senza le righe del tutto vuote. */
export function cleanSteps(steps: Step[]): Step[] {
  return steps
    .map((s) => ({ action: s.action.trim(), expected: s.expected.trim(), data: s.data.trim() }))
    .filter((s) => s.action || s.expected || s.data);
}
