// Attivazione delle funzioni CVE e verifica dei dati recuperati dopo un'interruzione.
import { call, q } from "../http";
import type { CVEFeature } from "../modules";

export type Profile = { features?: CVEFeature[]; scope: "off" | "group" | "all"; group_id: string };
export type Gap = { id: string; started_at: string; resumed_at: string | null; checked_at?: string };
type Info = { profile: Profile; open: number; unowned: number; services: number; gaps: Gap[] };
type Receipt = { id: string; event_id: string; received_at: string; occurred_at: string; attempts: number };
type Manifest = {
  service_id: string;
  source: string;
  kind: string;
  retention_days: number;
  replay: string;
  expected: string[];
  none: boolean;
};
export type Source = Manifest & { service: string; received: Receipt[] };
type Check = {
  started_at: string;
  resumed_at: string;
  sources: Source[];
  evidence?: string;
  checked_at?: string;
  checked_by?: string;
};
type Reconciliation = { evidence: string; no_sources: boolean; sources: Manifest[] };

const profile = "/tenant/cve-profile";
const gaps = "/tenant/cve-gaps";
export const cveProfileApi = {
  read: () => call<Info>("GET", profile),
  save: (input: Profile) => call<Profile>("PUT", profile, input),
  history: () => call<{ items: Gap[] }>("GET", gaps),
  gap: (id: string) => call<Check>("GET", `${gaps}/${q(id)}`),
  reconcile: (id: string, input: Reconciliation) => call<void>("POST", `${gaps}/${q(id)}`, input),
};
