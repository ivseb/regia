// Pipeline dei servizi di un'applicazione e contesto dell'applicazione (scheda dell'applicazione).
// Server: internal/modules/devsecops/{pipelines,context}.go.
import { call } from "./api";

const q = encodeURIComponent;

export type WorkflowView = {
  name: string;
  path: string;
  state: string;
  url: string;
  triggers: string[];
  jobs: string[];
  updated_at: string | null;
};

export type ObservedCheck = {
  name: string;
  outcome: string;
  summary?: string;
  /** Il link del controllo, se la pipeline lo manda. */
  url?: string;
  at: string;
  ref?: string;
  run_id?: string;
  /** Il link all'esecuzione che l'ha riportato. */
  run_url?: string;
  runs: number;
};

export type ServicePipelines = {
  id: string;
  name: string;
  repository: string | null;
  /** ok: elenco letto; unreadable: il collegamento non lo legge; unknown: nessuno l'ha ancora letto. */
  workflows_status: "ok" | "unreadable" | "unknown";
  workflows_reason?: string;
  workflows_read_at: string | null;
  workflows: WorkflowView[];
  checks: ObservedCheck[];
  last_run: { at: string; commit: string; ref?: string; run_id?: string; url?: string; verdict: string } | null;
  runs: number;
};

export type ApplicationPipelines = { services: ServicePipelines[] };

export type ContextRepo = {
  full_name: string;
  url: string;
  description: string;
  default_branch: string;
  provider: string;
  archived: boolean;
  private: boolean;
  service: string;
  last_synced_at: string | null;
};

/** Ciò che Regia sa di un'applicazione: repository, servizi, ultimo rilascio, produzione, vulnerabilità. */
export type AppContext = {
  repositories: ContextRepo[];
  services: { id: string; name: string; repository: string | null }[];
  last_release: {
    id: string;
    service: string;
    version: string;
    environment: string;
    production: boolean;
    at: string;
  } | null;
  production: { service: string; environment: string; version: string; since: string }[];
  vulns: { critical: number; high: number };
};

export const contestoApi = {
  context: (ref: string) => call<AppContext>("GET", `/devsecops/elements/${q(ref)}/context`),
  pipelines: (ref: string) => call<ApplicationPipelines>("GET", `/devsecops/elements/${q(ref)}/pipelines`),
};
