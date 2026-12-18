// API delle operazioni fuori produzione (DevSecOps, passo 4; internal/api/devsecops_ops.go):
// catalogo delle azioni consentite, verifica e approvazione degli SHA, limiti, richieste e
// cronologia. Le regole pure stanno in vulnOps.ts.
import { call } from "./api";
import type { ActionState, Limiti, OpAvailability, OpKind, OpStatus } from "./vulnOps";

const q = encodeURIComponent;

export type OpItem = {
  id: string;
  number: number;
  code: string;
  kind: OpKind;
  action_id: string | null;
  action: string | null;
  service_id: string;
  service: string;
  application_id: string | null;
  application_key: string | null;
  application: string | null;
  finding_id: string | null;
  cve: string;
  package: string;
  environment: string;
  status: OpStatus;
  reason: "" | "production" | "rate_service" | "rate_tenant" | "sha_changed" | "engine_error" | "ci";
  detail: string;
  engine: string;
  sha: string;
  run_id: string;
  run_url: string | null;
  expected_ref: string;
  fix_id: string | null;
  fix_code: string | null;
  requested_by: string | null;
  via: "team" | "security" | "supplier" | "release";
  created_at: string;
  updated_at: string;
  finished_at: string | null;
  stale: boolean;
  deduplicated?: boolean;
};

export type OpsFilters = {
  status?: string;
  kind?: string;
  service?: string;
  application?: string;
  finding?: string;
  q?: string;
  limit?: number;
  offset?: number;
};
export type OpsList = {
  items: OpItem[];
  total: number;
  counts: Record<"all" | "active" | "succeeded" | "failed" | "stopped", number>;
};

export type Availability = {
  kind: OpKind;
  state: OpAvailability;
  action_id: string | null;
  action: string;
  engine: string;
  service: string;
  running: OpItem | null;
  last: OpItem | null;
};

export type ShaView = { sha: string; note: string; approved_by: string | null; approved_at: string };
/** Lo stato del file in un repository: missing se il file non c'è (o il repository non si vede); error se non si è letto. */
export type FileView = {
  service_id: string;
  service: string;
  sha: string;
  error: string;
  missing?: boolean;
  checked_at: string;
  approved: boolean;
};
export type ActionView = {
  id: string;
  kind: OpKind;
  name: string;
  engine: string;
  integration_id: string | null;
  integration: string | null;
  workflow: string;
  ref: string;
  revision: number;
  enabled: boolean;
  trigger_set: boolean;
  trigger_set_at: string | null;
  /** Da dove viene la credenziale di avvio: il token dell'azione, la GitHub App «azioni» dell'integrazione, nessuna. */
  trigger_via: "token" | "app" | "";
  approved: ShaView[];
  files: FileView[];
  state: ActionState;
  blocked: number;
  created_at: string;
  updated_at: string;
};
export type Settings = Limiti & { default: boolean };
export type Catalog = {
  items: ActionView[];
  settings: Settings;
  can_manage: boolean;
  engines: string[];
  kinds: OpKind[];
  integrations: { id: string; name: string; kind: string }[];
};

export type ActionInput = {
  kind?: OpKind;
  name?: string;
  engine?: string;
  integration_id?: string;
  workflow?: string;
  ref?: string;
  revision?: number;
  enabled?: boolean;
  trigger_token?: string;
  remove_trigger_token?: boolean;
};
/** «update»: solo per renovate, l'id di un aggiornamento in attesa di approvazione (senza: cerca aggiornamenti sul servizio). */
export type RequestInput = {
  kind: OpKind;
  service?: string;
  finding?: string;
  environment?: string;
  update?: string;
  branch?: string;
};

function qs(f: Record<string, string | number | undefined>): string {
  const p = Object.entries(f)
    .filter(([, v]) => v !== undefined && v !== "")
    .map(([k, v]) => `${k}=${q(String(v))}`);
  return p.length ? `?${p.join("&")}` : "";
}

const O = "/devsecops/ops";

export const opsApi = {
  catalog: () => call<Catalog>("GET", `${O}/catalog`),
  createAction: (a: ActionInput) => call<ActionView>("POST", `${O}/catalog`, a),
  updateAction: (id: string, a: ActionInput) => call<ActionView>("PATCH", `${O}/catalog/${q(id)}`, a),
  check: (id: string) => call<ActionView>("POST", `${O}/catalog/${q(id)}/check`),
  approve: (id: string, sha: string, note: string) =>
    call<ActionView>("POST", `${O}/catalog/${q(id)}/approve`, { sha, note }),
  revoke: (id: string, sha: string) => call<ActionView>("POST", `${O}/catalog/${q(id)}/revoke`, { sha }),
  saveSettings: (s: Limiti) => call<Settings>("PUT", `${O}/settings`, s),
  availability: (r: RequestInput) => call<Availability>("GET", `${O}/availability${qs(r)}`),
  list: (f: OpsFilters) => call<OpsList>("GET", `${O}/requests${qs(f)}`),
  get: (id: string) => call<OpItem>("GET", `${O}/requests/${q(id)}`),
  request: (r: RequestInput) => call<OpItem>("POST", `${O}/requests`, r),
};
