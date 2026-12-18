import type { WindowParams } from "./components/HistoryPages";
// API delle campagne con ricette e di Renovate governato (DevSecOps, passo 5;
// internal/api/devsecops_campaign.go). Le regole pure stanno in vulnCampaign.ts.
import { call } from "./api";

/** Un pacchetto bloccato da una correzione in corso (GET /devsecops/fix-locks, FixLock nel server). */
export type FixLockLike = { package: string; service: string; fix: string; status: string; url: string | null };

const q = encodeURIComponent;

export type Recipe = {
  id: string;
  number: number;
  code: string;
  package: string;
  safe_version: string;
  strategy: string;
  parent: string;
  notes: string;
  updated_by: string | null;
  updated_at: string;
  campaigns: number;
};
export type RecipeInput = { package: string; safe_version: string; strategy: string; parent: string; notes: string };

export type CampaignSummary = {
  total: number;
  done: number;
  percent: number;
  counts: Record<string, number>;
  late: number;
  worse: number;
  complete: boolean;
};

export type CampaignItem = {
  id: string;
  number: number;
  code: string;
  title: string;
  cve: string;
  package: string;
  severity: string;
  due_at: string;
  initial_due_at?: string | null;
  reference_at?: string | null;
  reference_due_at?: string | null;
  reference_rule?: "sla" | "sample48" | "planning" | null;
  overdue: boolean;
  owner_id: string | null;
  owner: string | null;
  status: "open" | "closed";
  created_by: string | null;
  created_at: string;
  closed_at: string | null;
  closed_by: string | null;
  close_note: string;
  recipe: Recipe | null;
  upstream_service_id: string | null;
  upstream_service: string | null;
  upstream_package: string;
  upstream_version: string;
  summary: CampaignSummary;
};

export type TargetFix = {
  id: string;
  code: string;
  status: string;
  verdict: string;
  pending: boolean;
  rejected: boolean;
  strategy: string;
  url: string | null;
  worse: boolean;
};

export type CampaignTarget = {
  service_id: string;
  service: string;
  application_id: string | null;
  application_key: string | null;
  application: string | null;
  /** internal o third_party (software di terze parti: si corregge aggiornando il prodotto). */
  application_origin?: string;
  team: string | null;
  state: string;
  phase: string;
  findings: number;
  open: number;
  due_at: string | null;
  fix: TargetFix | null;
  upstream: boolean;
  uses_upstream: boolean;
  can_act: boolean;
  /** La vulnerabilità aperta da cui avviare «Prepara la correzione» (operazioni). */
  finding_id?: string;
};

export type UpstreamView = {
  service_id: string;
  service: string;
  package: string;
  version: string;
  released: boolean;
  released_at: string | null;
  dependents: number;
};

export type CampaignDetail = CampaignItem & {
  targets: CampaignTarget[];
  upstream: UpstreamView | null;
  can_manage: boolean;
};

export type CampaignInput = {
  title: string;
  cve: string;
  package: string;
  due_at?: string;
  owner?: string;
  recipe_id?: string;
  recipe?: RecipeInput;
  upstream_service?: string;
  upstream_package?: string;
  upstream_version?: string;
};

export type RenovateClass = { min_release_age_days: number; automerge: "none" | "patch" | "minor" };
export type RenovatePolicy = {
  classes: Record<string, RenovateClass>;
  schedule: string;
  timezone: string;
  group_non_major: boolean;
  major_approval: boolean;
  pr_limit: number;
  block_overrides: boolean;
  lock_fixes: boolean;
};
export type RenovatePolicyView = {
  policy: RenovatePolicy;
  default: boolean;
  can_configure: boolean;
  criticalities: string[];
  schedules: string[];
  automerge: string[];
  max_days: number;
  example: string;
};

export type DepPackage = { name: string; from?: string; to?: string; dep_type?: string };
type UpdateSev = { critical: number; high: number; other: number };
export type DependencyUpdate = {
  id: string;
  service_id: string;
  service: string;
  /** L'applicazione del servizio (null se non ne ha una). */
  application_key: string | null;
  application: string | null;
  ref: string;
  engine: string;
  title: string;
  url: string | null;
  update_type: string;
  /** open: c'è la pull request; pending_approval: il robot l'ha trovato, la proposta si apre dal suo cruscotto. */
  state: "open" | "pending_approval";
  packages: DepPackage[];
  /** Il confronto con l'immagine proposta, se la pipeline l'ha mandato. */
  impact?: { closes: UpdateSev; adds: UpdateSev; remains: UpdateSev; target?: string; analyzed_at: string } | null;
  override: boolean;
  automerge: boolean;
  opened_at: string;
  seen_at: string;
  days: number;
  locked: FixLockLike[];
  risk: "ok" | "locked" | "override";
};

export type RenovateComparison = {
  status: "unknown" | "missing" | "aligned" | "different" | "invalid";
  differences: { key: string; expected: string; current: string }[];
  missing_locks: string[];
  overrides_allowed: boolean;
};

export type RenovateServiceView = {
  service_id: string;
  service: string;
  repository: string | null;
  provider: string | null;
  application_id: string | null;
  application_key: string | null;
  application: string | null;
  criticality: string;
  class: RenovateClass;
  path: string;
  config: unknown;
  content: string;
  locks: FixLockLike[];
  current: { path: string; content: string; source: "ci" | "connector"; read_at: string } | null;
  /** L'ultima lettura ha trovato il repository senza file di Renovate (null: il file c'è o non è mai stato letto). */
  missing_read_at: string | null;
  /** Dal repository sono arrivate pull request di Dependabot. */
  dependabot: boolean;
  comparison: RenovateComparison;
  updates: DependencyUpdate[];
  proposals: {
    repository: string;
    path: string;
    branch: string;
    number: number | null;
    url: string | null;
    by: string | null;
    at: string;
    /** La sincronizzazione del connettore non la trova più tra le aperte (unita o chiusa). */
    closed_at: string | null;
  }[];
  pull_request_repository: string | null;
  /** Il connettore che apre la pull request (vuoto: nessuno, si copia il file). */
  pull_request_via: "github" | "gitea" | "";
  can_propose: boolean;
};

function qs(f: Record<string, string | number | boolean | undefined>): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) {
    if (v === undefined || v === "" || v === false) continue;
    p.set(k, v === true ? "1" : String(v));
  }
  const s = p.toString();
  return s ? `?${s}` : "";
}

export const campaignApi = {
  campaigns: (status: "open" | "closed" | "all" = "open", cve = "", page?: WindowParams) =>
    call<{ items: CampaignItem[]; can_manage: boolean; page: { total: number } }>(
      "GET",
      `/devsecops/vuln/campaigns${qs({ status, cve, ...page })}`,
    ),
  campaign: (id: string) => call<CampaignDetail>("GET", `/devsecops/vuln/campaigns/${q(id)}`),
  open: (b: CampaignInput) => call<CampaignDetail>("POST", "/devsecops/vuln/campaigns", b),
  close: (id: string, note: string) =>
    call<CampaignDetail>("POST", `/devsecops/vuln/campaigns/${q(id)}/close`, { note }),
  update: (id: string, b: { title?: string; due_at?: string; owner?: string }) =>
    call<CampaignDetail>("PATCH", `/devsecops/vuln/campaigns/${q(id)}`, b),
  deleteRecipe: (id: string) => call<{ campaigns: number }>("DELETE", `/devsecops/vuln/recipes/${q(id)}`),
  recipes: (pkg = "") =>
    call<{ items: Recipe[]; strategies: string[]; can_manage: boolean }>(
      "GET",
      `/devsecops/vuln/recipes${qs({ package: pkg })}`,
    ),
  saveRecipe: (id: string, r: RecipeInput) =>
    id
      ? call<Recipe>("PUT", `/devsecops/vuln/recipes/${q(id)}`, r)
      : call<Recipe>("POST", "/devsecops/vuln/recipes", r),
  renovatePolicy: () => call<RenovatePolicyView>("GET", "/devsecops/vuln/config/renovate-policy"),
  saveRenovatePolicy: (p: RenovatePolicy) =>
    call<RenovatePolicyView>("PUT", "/devsecops/vuln/config/renovate-policy", p),
  renovateService: (id: string) => call<RenovateServiceView>("GET", `/devsecops/renovate/services/${q(id)}`),
  readRenovate: (id: string) => call<RenovateServiceView>("POST", `/devsecops/renovate/services/${q(id)}/read`),
  proposeRenovate: (id: string) => call<RenovateServiceView>("POST", `/devsecops/renovate/services/${q(id)}/propose`),
};
