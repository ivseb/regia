// API di «Prepara le vulnerabilità» (internal/api/devsecops/devsecops_prepare.go, internal/modules/devsecops/remedy/prepare.go):
// per ogni applicazione con servizi, se i suoi dati arrivano e i cinque passi facoltativi per averne di più. Le regole stanno nel server; qui i tipi e qualche funzione pura per la pagina.
import { call } from "./";
import type { ConnectionState, Why } from "./connectionsApi";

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
  /** Lo stato del collegamento e i suoi motivi: lo stesso giudizio della pagina «Collegamenti». */
  state: ConnectionState;
  why: Why[];
  can_connect: boolean;
  steps: PrepStep[];
  services: PrepService[];
};

export type PrepView = {
  items: PrepApp[];
  truncated: boolean;
  summary: {
    applications: number;
    receiving: number;
    part: number;
    stopped: number;
    never: number;
    silent: number;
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

/** La pagina dell'integrazione dove si collega il repository: quella del servizio, se c'è. */
export function integrationPage(
  kind: string,
): "/settings/integrations/github" | "/settings/integrations/gitea" | "/settings/integrations/gitlab" {
  if (kind === "gitea") return "/settings/integrations/gitea";
  if (kind === "gitlab") return "/settings/integrations/gitlab";
  return "/settings/integrations/github";
}
