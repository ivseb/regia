// I cinque pannelli DevSecOps: Da decidere, Sviluppo, Rilasci e
// certificazioni, Vulnerabilità per intervento, percorso di un'applicazione. La matrice degli
// ambienti sta in environmentsApi.ts. Il server manda codici e numeri; le frasi le compone la pagina.
import { call } from "../http";
import { qs, type MatrixCell, type MatrixFilters, type Origine } from "./environmentsApi";
import type { Cruscotto, Periodo } from "../lib/dashboard";
import type { OpKind } from "../pages/vulnerabilities/vulnOps";

export type Decisione = {
  id: string;
  code:
    | "kev"
    | "late_release"
    | "waiting"
    | "hotfix"
    | "secret"
    | "live_secret"
    | "vendor"
    | "due"
    | "rebuild"
    | "updates"
    | "release"
    | "failed"
    | "blocked"
    | "never_ran"
    | "ready"
    | "new_vulns"
    | "unmerged"
    | "temporary"
    | "never_scanned"
    | "degraded";
  service_id: string;
  service: string;
  application_ref: string | null;
  application: string | null;
  origin: Origine;
  team: string | null;
  supplier: string | null;
  n: number;
  count: number;
  critical: number;
  high: number;
  days: number;
  name: string;
  version: string;
  current: string;
  environment: string;
  due_at: string | null;
  planned_for: string | null;
  since: string | null;
  urgent: boolean;
  action: "" | "assign" | OpKind;
  panel: Panel;
  finding?: string;
  update?: string;
  branch?: string;
  url?: string | null;
  environment_id?: string;
  release?: string;
};
export type Panel = "development" | "releases" | "environments" | "vulnerabilities";
export type Decisioni = { items: Decisione[]; products: number; total: number; soon_days: number };

export type Pipeline = {
  state: "none" | "queued" | "running" | "passed" | "failed";
  stage: string;
  step: number;
  total: number;
  at: string | null;
  url: string | null;
  stages: { name: string; outcome: string }[] | null;
};
export type Comparison = {
  analyzed: boolean;
  /** I numeri sono di questa versione, non del ramo. */
  version: string;
  base: "" | "branch" | "production" | "environment" | "published";
  base_name: string;
  added: number;
  fixed: number;
  critical: number;
  high: number;
  scanned_at: string | null;
};
export type Attention = {
  code: "new_vulns" | "failed" | "blocked" | "ready" | "hotfix" | "unmerged" | "review" | "never_ran" | "never_scanned";
  n: number;
  days: number;
  name: string;
  action: "open" | OpKind;
  update?: string;
};
export type Ramo = {
  id: string;
  service_id: string;
  ref: string;
  kind: "branch" | "pull_request";
  number: number;
  title: string;
  target: string;
  state: "open" | "draft";
  origin: "person" | "bot";
  default: boolean;
  lasting: boolean;
  environment: string;
  ahead: number | null;
  behind: number | null;
  url: string | null;
  opened_at: string | null;
  last_at: string;
  pipeline: Pipeline;
  vulns: Comparison;
  updates: number;
  /** Dove gira una versione di questo ramo; exact: proprio l'ultimo commit. */
  runs: { environment: string; production: boolean; version: string; exact: boolean; temporary: boolean }[];
  /** Solo per il ramo principale: l'ultima versione pubblicata e i commit arrivati dopo. */
  released: string;
  released_at: string | null;
  unreleased: number;
  attention: Attention | null;
  /** Chi deve muoversi; vuoto se è un ramo che resta e sta bene. */
  turn: "" | "broken" | "review" | "fix" | "going";
};
export type ServiceInDevelopment = {
  id: string;
  name: string;
  provider: string;
  application_ref: string | null;
  application: string | null;
  team_id: string | null;
  team: string | null;
  branches: Ramo[];
};
export type Sviluppo = {
  services: ServiceInDevelopment[];
  closed: number;
  stale: number;
  days: number;
  silent: { ref: string; title: string; origin?: Origine }[];
};

export type ServiceUpdates = {
  service_id: string;
  service: string;
  application_ref: string | null;
  engines: string[];
  major: number;
  minor: number;
  open: number;
  pending: number;
  items: {
    id: string;
    title: string;
    ref: string;
    state: string;
    update_type: string;
    days: number;
    url: string | null;
    packages: { name: string; from: string; to: string }[] | null;
  }[];
};
export type Immagine = {
  service_id: string;
  service: string;
  application_ref: string | null;
  version: string;
  built_at: string;
  days: number;
  closes: number;
};
export type Aggiornamenti = { items: ServiceUpdates[]; images: Immagine[] };

export type Componente = {
  replaced?: { environment: string; version: string; since: string; release_id?: string }[];
  service_id: string;
  service: string;
  application_ref: string | null;
  application: string | null;
  release_id: string;
  from: string;
  to: string;
  state: "candidate" | "approved" | "published";
  before: number | null;
  after: number | null;
  proofs: { key: "scan" | "tests" | "quality" | "review"; ok: boolean; state: "passed" | "failed" | "missing" }[];
  installed: string[];
  waiting: string[];
  elsewhere: string[];
  /** La versione prevista dal piano, se ne è arrivata un'altra. */
  planned: string;
  /** La versione è più vecchia di quella che gira in produzione: è un ritorno indietro. */
  downgrade?: boolean;
};
export type Expected = {
  plan_id: string;
  name: string;
  application_ref: string | null;
  application: string | null;
  from: string;
  version: string;
  arrived: boolean;
  installed: boolean;
};
export type Rilascio = {
  key: string;
  title: string;
  change_id: string;
  change: string;
  provisional: boolean;
  request: { key: string; title: string } | null;
  planned_for: string | null;
  at: string;
  components: Componente[];
  /** Gli asset pianificati con questo change, con ciò che resta fuori di proposito. */
  assets: {
    id: string;
    key: string;
    title: string;
    environment: string;
    excluded: { name: string; application_ref: string | null }[];
  }[];
  /** Ciò che è previsto e che la pipeline non ha ancora mandato. */
  expected: Expected[];
  phases: { key: "prepared" | "approved" | "installed"; done: number; at: string | null }[];
  missing: {
    code:
      "expected" | "hotfix" | "provisional" | "scan" | "tests" | "quality" | "review" | "approval" | "install" | "note";
    names: string[];
    text?: string;
  }[];
  done: boolean;
  certified_at: string | null;
  /** Chi ha generato l'ultima certificazione. */
  certified_by?: string | null;
  cert_path: string;
  /** Le versioni che la certificazione copre, e i componenti di oggi che non copre («nome versione»). */
  certified?: { service: string; version: string; planned: boolean }[];
  cert_stale?: string[];
  before: number | null;
  after: number | null;
};
export type Certification = {
  change: string;
  title: string;
  own_version: boolean;
  version: number;
  at: string;
  by: string | null;
  path: string;
  components: { service: string; version: string; planned: boolean }[];
};
export type ReleasesPanel = {
  groups: Rilascio[];
  plans: {
    id: string;
    version: string;
    application: string | null;
    application_key: string | null;
    space: string | null;
    planned_for: string | null;
    environment: string;
  }[];
  unreleased: {
    service_id: string;
    service: string;
    application_ref: string | null;
    version: string;
    commits: number;
    since: string;
  }[];
  certifications: Certification[];
  can_certify: boolean;
  can_plan: boolean;
};

export type InterventionStatus = "todo" | "ready" | "nofix" | "decided";
export type Intervento = {
  priority_distinct?: number;
  /** Le vulnerabilità della riga che nessuno ha in carico, e quelle non già contate in un'altra riga. */
  unowned: number;
  unowned_distinct: number;
  assignees?: string[];
  release_owners?: { environment: string; executor: string; substitute: string }[];
  change?: string;
  critical_since?: string;
  id: string;
  state: InterventionStatus;
  /** Si mostra di partenza: la regola sta nel server, la stessa di «Da fare». */
  important: boolean;
  kind: "library" | "image" | "vendor" | "version" | "secret" | "code" | "config" | "license" | "manual" | "decision";
  service_id: string;
  service: string;
  application_id: string | null;
  application_ref: string | null;
  application: string | null;
  origin: Origine;
  team_id: string | null;
  team: string | null;
  supplier: string | null;
  package: string;
  current: string;
  target: string;
  jump: "" | "patch" | "minor" | "major" | "unknown";
  notes: { kind: string; url: string } | null;
  title: string;
  file: string;
  line: number;
  /** Per un segreto: valid, invalid, unknown. test: sta solo in file di prova. */
  validity?: string;
  test?: boolean;
  /** I punti da correggere: i primi, se sono tanti. */
  places?: { id: string; file: string; line: number; expected?: string; actual?: string }[];
  image?: string;
  image_files?: string[];
  image_fixes?: number;
  count: number;
  /** Quelle non già contate in un'altra riga: si sommano per i totali. */
  distinct: number;
  critical: number;
  high: number;
  kev: boolean;
  max_severity: string;
  due_at: string | null;
  overdue: boolean;
  finding_ids: string[];
  cves: string[];
  cve_count: number;
  update: {
    id: string;
    ref: string;
    state: string;
    url: string | null;
    engine: string;
    packages: number;
    failed: boolean;
    days: number;
  } | null;
  where: string[];
  release: string;
  release_title: string;
  planned_for: string | null;
  until: string | null;
  decision: string;
  path: { kind: string; via: string[] | null; reason?: string; scope: string } | null;
  first_seen: string | null;
  in_progress: boolean;
};
export type Interventions = {
  operations?: import("../pages/vulnerabilities/vulnOperations").CVEOperations;
  items: Intervento[];
  counts: Partial<Record<InterventionStatus, number>>;
  manual: number;
  unowned?: { open: number; critical: number };
};

export type Tappa = {
  kind: "branch" | "environment" | "approval" | "release";
  name: string;
  tone: "good" | "warn" | "bad" | "";
  branch: Ramo | null;
  cell: MatrixCell | null;
  production: boolean;
  version: string;
  at: string | null;
  waiting: boolean;
};
export type DependencyPath = {
  service_id: string;
  service: string;
  application: string | null;
  provider: string;
  repository: string;
  team: string | null;
  supplier: string | null;
  origin: Origine;
  declared: boolean;
  stages: Tappa[];
  branches: Ramo[];
};

export type Signal = { state: "ok" | "missing" | "none"; at: string | null };
export const SEGNALI = ["branches", "pipelines", "scans", "findings", "releases", "installations"] as const;
export type ServiceSignals = {
  intake_owner_id?: string | null;
  intake_owner?: string | null;
  first_seen_at?: string | null;
  last_seen_at?: string | null;
  service_id: string;
  service: string;
  provider: string;
  repository: string;
  application_ref: string | null;
  application: string | null;
  origin: Origine;
} & Record<(typeof SEGNALI)[number], Signal>;

const get = <T>(path: string, f: MatrixFilters & { severity?: string } = {}) =>
  call<T>("GET", `/devsecops/${path}${qs(f)}`);

export const panelsApi = {
  cruscotto: (days: Periodo, f: MatrixFilters = {}) =>
    call<Cruscotto>("GET", `/devsecops/dashboard${qs({ ...f, days: String(days) })}`),
  decisioni: (f?: MatrixFilters) => get<Decisioni>("decisions", f),
  sviluppo: (f?: MatrixFilters) => get<Sviluppo>("development", f),
  aggiornamenti: (f?: MatrixFilters) => get<Aggiornamenti>("development/updates", f),
  rilasci: (f?: MatrixFilters) => get<ReleasesPanel>("release-board", f),
  interventi: (f?: MatrixFilters & { severity?: string }) => get<Interventions>("interventions", f),
  percorsi: (application: string) => get<{ items: DependencyPath[] }>("journeys", { application }),
  segnali: (f?: MatrixFilters) => get<{ items: ServiceSignals[] }>("signals", f),
  certify: (release: string) =>
    call<{ number: string }>("POST", `/devsecops/releases/${encodeURIComponent(release)}/certify`),
  /** Le azioni che chi guarda può avviare adesso, servizio per servizio. */
  readyF: () => call<{ services: Record<string, OpKind[]> }>("GET", "/devsecops/ops/ready"),
};
