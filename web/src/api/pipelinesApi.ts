// Le pipeline viste applicazione per applicazione (internal/modules/devsecops/flow): chi deve muoversi perché le
// modifiche escano.
import { call, queryString } from "../http";
import type { AssetRef } from "./fleetApi";
import type { Ramo } from "./panelsApi";
import type { App } from "./postureApi";

export type Waiting = Ramo & { service: string; since: string };
export type Broken = { service: string; ref: string; stage: string; url: string; since: string; at_least: boolean };
export type LineState = "broken" | "review" | "fix" | "calm" | "silent";
export type Line = {
  id: string;
  /** Vuota per un servizio che non appartiene a nessuna applicazione. */
  application: (App & { assets: AssetRef[] }) | null;
  title: string;
  state: LineState;
  services: number;
  /** I rami aperti, compresi i fermi. */
  branches: number;
  broken: Broken[];
  results: { at: string; failed: boolean }[];
  review: number;
  fix: number;
  going: number;
  stale: number;
  waiting: Waiting[];
  since: string | null;
};
export type Flow = { at: string; items: Line[]; days: number };

export type PipelineCheck = {
  name: string;
  mode: string;
  outcome: string;
  stage?: string;
  duration_ms?: number;
  url?: string;
  skip?: { by: string; reason?: string };
};
type Run = {
  id: string;
  commit: string;
  ref: string;
  at: string;
  url?: string;
  verdict: string;
  checks: PipelineCheck[];
  duration_ms?: number;
};
type Service = {
  id: string;
  ref?: string;
  name: string;
  title?: string;
  team?: string;
  branch?: string;
  status: string;
  commit?: string;
  at?: string;
  checks: PipelineCheck[];
  url?: string;
  runs: number;
  failed: number;
  retries: number;
  duration_ms: number | null;
  recovery_seconds: number | null;
  version?: string;
  environment?: string;
  started_at?: string;
};
type Fleet = {
  total: number;
  items: Service[];
  fleet: number;
  failed: number;
  active: number;
  passed: number;
  unknown: number;
};

type Filters = { status: string; application: string; q: string; offset: number };
type Delivery = {
  successful: number;
  episodes: number;
  reworked: number;
  pending: number;
  recovery_seconds: number | null;
};

export const pipelinesApi = {
  fleet: (filters: Filters, signal?: AbortSignal) =>
    call<Fleet>("GET", "/devsecops/pipelines" + queryString(filters), undefined, undefined, signal),
  runs: (service: string, offset: number) =>
    call<{ total: number; items: Run[] }>("GET", "/devsecops/pipelines" + queryString({ service, offset })),
  delivery: (application: string, team: string) =>
    call<Delivery>("GET", "/devsecops/delivery-summary" + queryString({ application, team })),
  list: (mine: boolean) => call<Flow>("GET", `/devsecops/pipelines/applications${queryString({ mine }, "1")}`),
};
