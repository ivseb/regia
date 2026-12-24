// Come stanno i collegamenti delle applicazioni, e le chiavi con cui le loro pipeline scrivono a Regia.
import { call, q } from "../http";

export type ConnectionState = "stopped" | "part" | "never" | "all" | "supplier";
export type WhyCode = "stopped" | "never" | "scans_never" | "scans_stopped" | "deploys_never" | "where_unknown";
export type Why = { code: WhyCode; service: string; since: string | null; every: number };

export type ServiceHealth = {
  id: string;
  name: string;
  provider: string;
  repository: string;
  state: ConnectionState;
  last_at: string | null;
  scan_at: string | null;
  deploy_at: string | null;
  located: boolean;
  why: Why[];
};

export type ApplicationHealth = {
  id: string;
  ref: string;
  title: string;
  criticality: string;
  team: string;
  lead: string;
  state: ConnectionState;
  last_at: string | null;
  key_until: string | null;
  mine: boolean;
  can_connect: boolean;
  services: ServiceHealth[];
};

export type Health = { applications: ApplicationHealth[]; unmapped: number; can_configure: boolean };

export type PipelineKey = {
  id: string;
  hint: string;
  created_by: string;
  created_at: string;
  expires_at: string;
  last_used_at: string | null;
};
export type Connection = { application: ApplicationHealth; keys: PipelineKey[]; now: string };
export type NewKey = { id: string; secret: string; expires_at: string };

const B = "/devsecops/connections";

export const connectionsApi = {
  health: () => call<Health>("GET", B),
  one: (app: string) => call<Connection>("GET", `${B}/${q(app)}`),
  createKey: (app: string, days: number, service: string) =>
    call<NewKey>("POST", `${B}/${q(app)}/keys`, { days, service }),
  revokeKey: (id: string) => call<{ id: string }>("DELETE", `/devsecops/pipeline-keys/${q(id)}`),
};
