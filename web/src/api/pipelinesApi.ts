// Le pipeline viste applicazione per applicazione (internal/modules/devsecops/flow): chi deve muoversi perché le
// modifiche escano.
import { call } from "./";
import { queryString } from "../http";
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

export const pipelinesApi = {
  list: (mine: boolean) =>
    call<Flow>("GET", `/devsecops/pipelines/applications${queryString({ mine: mine ? "1" : undefined })}`),
};
