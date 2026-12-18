// API di «Prepara le vulnerabilità» (internal/api/devsecops_prepare.go, internal/modules/devsecops/prepare.go):
// per ogni applicazione con servizi, lo stato dei cinque passi perché Regia veda e governi le sue
// vulnerabilità. Le regole stanno nel server; qui i tipi e qualche funzione pura per la pagina.
import { call } from "./api";

export const PREP_STEPS = ["connected", "release_scan", "weekly_scan", "actions", "renovate"] as const;
export type PrepStepKey = (typeof PREP_STEPS)[number];
export type PrepState = "done" | "todo" | "na";

export type PrepStep = { key: PrepStepKey; state: PrepState; reason: string; service?: string };

export type PrepFacts = {
  integration_id: string | null;
  integration_kind: "" | "github" | "gitea" | "gitlab";
  integration_name: string;
  connector_repository: string;
  mapping_status: string;
  profile: string;
  profile_reads_sbom: boolean;
  profile_reads_vulns: boolean;
  last_release_at: string | null;
  release_sbom: boolean;
  release_report: boolean;
  last_scan_at: string | null;
  last_periodic_scan_at: string | null;
  rescan: string;
  prepare_fix: string;
  renovate: string;
  renovate_pull_request: boolean;
  renovate_read_at: string | null;
  dependabot: boolean;
};

export type PrepService = {
  id: string;
  name: string;
  repository: string;
  steps: PrepStep[];
  done: number;
  facts: PrepFacts;
};

export type PrepApp = {
  application_id: string;
  application_key: string;
  application: string;
  team_id: string | null;
  team: string | null;
  ready: boolean;
  next_step: "" | PrepStepKey;
  steps: PrepStep[];
  services: PrepService[];
};

export type PrepView = {
  items: PrepApp[];
  truncated: boolean;
  summary: {
    applications: number;
    ready: number;
    missing: Partial<Record<PrepStepKey, number>>;
    most_missing: "" | PrepStepKey;
  };
  teams: { id: string; name: string }[];
  integrations: { id: string; kind: "github" | "gitea" | "gitlab"; name: string }[];
  recent_days: number;
  can_connect: boolean;
  can_policy: boolean;
  can_actions: boolean;
  can_token: boolean;
};

export const prepareApi = {
  view: (team?: string) =>
    call<PrepView>("GET", `/devsecops/vuln/prepare${team ? `?team=${encodeURIComponent(team)}` : ""}`),
};

/** Il riepilogo di un elenco (filtrato): applicazioni, pronte, passo che manca più spesso. */
export function riepilogo(items: PrepApp[]): {
  total: number;
  ready: number;
  most: "" | PrepStepKey;
  mostCount: number;
} {
  const missing = new Map<PrepStepKey, number>();
  for (const a of items)
    for (const s of a.steps) if (s.state === "todo") missing.set(s.key, (missing.get(s.key) ?? 0) + 1);
  let most: "" | PrepStepKey = "";
  let mostCount = 0;
  for (const k of PREP_STEPS) {
    const n = missing.get(k) ?? 0;
    if (n > mostCount) [most, mostCount] = [k, n];
  }
  return { total: items.length, ready: items.filter((a) => a.ready).length, most, mostCount };
}

/** La pagina dell'integrazione dove si collega il repository: quella del servizio, se c'è. */
export function paginaIntegrazione(
  kind: string,
):
  "/configurazione/integrazioni/github" | "/configurazione/integrazioni/gitea" | "/configurazione/integrazioni/gitlab" {
  if (kind === "gitea") return "/configurazione/integrazioni/gitea";
  if (kind === "gitlab") return "/configurazione/integrazioni/gitlab";
  return "/configurazione/integrazioni/github";
}
