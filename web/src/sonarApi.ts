// API del connettore SonarQube Server / SonarQube Cloud (DevSecOps, sola lettura). Rispecchia
// internal/api/devsecops_sonar.go. Regia legge il quality gate e le metriche dei progetti Sonar
// associati alle applicazioni: non scrive mai su Sonar.
import { call } from "./api";
import type { SyncStatus } from "./githubApi";

const q = encodeURIComponent;
const S = "/devsecops/sonar";

export const SONAR_MIN_INTERVAL = 10;

export type SonarConfig = {
  base_url: string;
  /** L'indirizzo è di SonarQube Cloud: serve l'organizzazione. */
  cloud: boolean;
  organization?: string;
  /** Vuoto = tutti i progetti visibili al token. */
  project_keys: string[];
  /** Vuoto = il ramo principale. */
  branch?: string;
  interval_minutes: number;
  private_network?: boolean;
  use_proxy?: boolean;
  ca_certificate?: string;
};

export type SonarIntegration = {
  id: string;
  name: string;
  active: boolean;
  config: SonarConfig;
  has_token: boolean;
  projects: { total: number; confirmed: number; suggested: number; ignored: number };
  /** read: progetti con una lettura del quality gate; failing: con il gate non superato. */
  records: { read: number; failing: number };
  sync: {
    next_run_at: string | null;
    running: boolean;
    last_started_at: string | null;
    last_finished_at: string | null;
    last_status: SyncStatus | null;
    last_error: string | null;
  };
  created_at: string;
  updated_at: string;
};

/** proxy: "" quando l'operatore non ha configurato un proxy in uscita. */
export type SonarIntegrationList = { items: SonarIntegration[]; allow_private: boolean; dev: boolean; proxy: string };

/** Token vuoto = invariato. */
export type SonarIntegrationInput = {
  name: string;
  active?: boolean;
  base_url: string;
  organization: string;
  token?: string;
  project_keys: string[];
  branch: string;
  interval_minutes: number;
  private_network: boolean;
  use_proxy: boolean;
  ca_certificate: string;
};

export type SonarGate = "ok" | "warn" | "error" | "none";

export type SonarProjectTest = { key: string; name: string; readable: boolean; gate?: SonarGate; error?: string };
export type SonarTestResult = {
  ok: boolean;
  message: string;
  version?: string;
  visible: number;
  details: string[];
  warnings: string[];
  projects: SonarProjectTest[];
};

export type SonarAppRef = { id: string; key: string; name: string; code: string };
export type SonarProjectStatus = "none" | "suggested" | "confirmed" | "ignored";
export type SonarProject = {
  id: string;
  key: string;
  name: string;
  missing: boolean;
  status: SonarProjectStatus;
  application: SonarAppRef | null;
  suggestion: { application: SonarAppRef; score: number; reason: string } | null;
  /** null = mai letto. */
  gate: SonarGate | null;
  analysis_at: string | null;
  last_synced_at: string | null;
  last_error: string | null;
  confirmed_at: string | null;
};

export type SonarDiscoverResult = { found: number; new: number; missing: number; suggested: number };

export type SonarRunStats = {
  visible: number;
  new_units: number;
  confirmed: number;
  read: number;
  failing: number;
  no_analysis: number;
  requests: number;
  duration_ms: number;
  errors?: string[];
  warnings?: string[];
};
export type SonarRun = {
  id: string;
  trigger: string;
  scope: string;
  status: SyncStatus;
  stats: SonarRunStats;
  error: string | null;
  started_at: string;
  finished_at: string | null;
};

export type SonarCondition = {
  metric: string;
  status: string;
  comparator?: string;
  threshold?: string;
  actual?: string;
};
export type SonarRating = "" | "A" | "B" | "C" | "D" | "E";
export type SonarQuality = {
  project_id: string;
  key: string;
  name: string;
  /** "" = ramo principale. */
  branch: string;
  gate: SonarGate;
  conditions: SonarCondition[];
  bugs: number | null;
  vulnerabilities: number | null;
  hotspots: number | null;
  code_smells: number | null;
  coverage: number | null;
  duplications: number | null;
  ratings: {
    reliability: SonarRating;
    security: SonarRating;
    maintainability: SonarRating;
    security_review: SonarRating;
  };
  lines_of_code: number | null;
  analysis_at: string | null;
  read_at: string;
  url: string;
  integration: string;
  application: SonarAppRef | null;
};

export type SonarQualityFilter = { application?: string; integration?: string; limit?: number };

function query(f: Record<string, string | number | undefined>): string {
  const s = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) if (v !== undefined && v !== "") s.set(k, String(v));
  return s.size ? `?${s}` : "";
}

export const sonarApi = {
  list: () => call<SonarIntegrationList>("GET", `${S}/integrations`),
  get: (id: string) => call<SonarIntegration>("GET", `${S}/integrations/${q(id)}`),
  create: (i: SonarIntegrationInput) => call<{ id: string }>("POST", `${S}/integrations`, i),
  update: (id: string, i: SonarIntegrationInput) => call<void>("PATCH", `${S}/integrations/${q(id)}`, i),
  remove: (id: string) => call<void>("DELETE", `${S}/integrations/${q(id)}`),
  test: (id: string) => call<SonarTestResult>("POST", `${S}/integrations/${q(id)}/test`),
  projects: (id: string) => call<{ items: SonarProject[] }>("GET", `${S}/integrations/${q(id)}/projects`),
  mapProject: (
    id: string,
    project: string,
    body: { status: "confirmed" | "ignored" | "none"; application_id?: string },
  ) => call<SonarProject>("PUT", `${S}/integrations/${q(id)}/projects/${q(project)}`, body),
  accept: (id: string, ids: string[]) =>
    call<{ confirmed: number }>("POST", `${S}/integrations/${q(id)}/projects/accept`, { ids }),
  discover: (id: string) => call<SonarDiscoverResult>("POST", `${S}/integrations/${q(id)}/discover`),
  sync: (id: string) => call<{ run_id: string }>("POST", `${S}/integrations/${q(id)}/sync`),
  runs: (id: string) => call<{ items: SonarRun[] }>("GET", `${S}/integrations/${q(id)}/runs`),
  quality: (f: SonarQualityFilter = {}) => call<{ items: SonarQuality[] }>("GET", `${S}/quality${query(f)}`),
};
