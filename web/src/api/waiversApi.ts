// Deroghe ed eccezioni uniformi (internal/api/deadlines/waivers.go, docs/waivers.md): classi, coda delle scadenze,
// rinnovi, tappe dei piani di rimedio e decisioni da ratificare.
import { call, q } from "./";

export type WaiverKind = "requirement" | "vulnerability" | "remediation_plan" | "override" | "pentest";
export const WAIVER_KINDS: WaiverKind[] = ["requirement", "vulnerability", "remediation_plan"];

export type WaiverClass = {
  id: string;
  key: string;
  name: string;
  applies_to: string[];
  condition: string;
  max_days: number;
  max_renewals: number;
  notice_days: number;
  body_kind: string | null;
  ratify_in_meeting: boolean;
  source: string;
  ordinal: number;
  archived: boolean;
};

export type WaiverClassInput = {
  key: string;
  name: string;
  applies_to: string[];
  condition: string;
  max_days: number;
  max_renewals: number;
  notice_days: number | null;
  body_kind: string;
  ratify_in_meeting: boolean;
  source: string;
  ordinal?: number | null;
  archived?: boolean | null;
};

export type DeadlineKind =
  | "acceptance_condition"
  | "evidence"
  | "review"
  | "treatment"
  | "waiver"
  | "exception"
  | "remediation_plan"
  | "step"
  | "override_gate"
  | "pentest";
export type DeadlineStatus = "active" | "expired" | "todo" | "late";
export type DeadlineAction = "renew" | "revoke" | "step_done" | "open";

export type DeadlineItem = {
  kind: DeadlineKind;
  id: string;
  key: string;
  ref: string;
  object: string;
  object_ref: string;
  application?: string;
  class: string;
  class_key: string;
  body: string;
  body_kind: string;
  body_id: string;
  due_on: string;
  days_left: number;
  renewals: number;
  max_renewals: number | null;
  status: DeadlineStatus;
  actions: DeadlineAction[];
  parent?: string;
  owner?: string;
  owner_id?: string;
};

/** bodies: gli organi con qualcosa in coda, prima dei filtri. */
export type DeadlineQueue = {
  items: DeadlineItem[];
  counts: Record<string, number>;
  overdue: number;
  bodies: { value: string; name: string }[];
};

export type DeadlineFilter = { kind?: string; body?: string; status?: string; within?: number };

export type RatifyStep = {
  step_id: string;
  request_id: string;
  key: string;
  label: string;
  decision: string;
  comment: string;
  decided_by: string;
  decided_at: string;
};
export type RatifyItem = {
  element_id: string;
  element_key: string;
  element_title: string;
  subject: string;
  numbers: string[];
  steps: RatifyStep[];
};

export type RenewInput = { reason: string; expires_on?: string; until?: string; compensating?: string };

const qs = (f: DeadlineFilter) => {
  const p = new URLSearchParams();
  if (f.kind) p.set("kind", f.kind);
  if (f.body) p.set("body", f.body);
  if (f.status) p.set("status", f.status);
  if (f.within) p.set("within", String(f.within));
  const s = p.toString();
  return s ? `?${s}` : "";
};

export const waiversApi = {
  classes: () => call<{ items: WaiverClass[]; kinds: { kind: string; label: string }[] }>("GET", "/waiver-classes"),
  createClass: (b: WaiverClassInput) => call<WaiverClass>("POST", "/waiver-classes", b),
  saveClass: (id: string, b: Partial<WaiverClassInput>) => call<WaiverClass>("PATCH", `/waiver-classes/${id}`, b),
  deadlines: (f: DeadlineFilter = {}) => call<DeadlineQueue>("GET", `/deadlines${qs(f)}`),
  renewRequirement: (key: string, b: RenewInput) =>
    call<unknown>("POST", `/requirements/exceptions/${encodeURIComponent(key)}/renew`, b),
  renewVuln: (id: string, b: RenewInput) => call<unknown>("POST", `/devsecops/vuln/exceptions/${id}/renew`, b),
  revokeVuln: (id: string, comment: string) =>
    call<unknown>("POST", `/devsecops/vuln/exceptions/${id}/revoke`, { comment }),
  revokeOverride: (id: string, reason: string) =>
    call<unknown>("POST", `/devsecops/gate/overrides/${id}/revoke`, { reason }),
  stepDone: (id: string, note: string) => call<unknown>("POST", `/devsecops/vuln/plan-steps/${id}/done`, { note }),
  cabToRatify: (bodyId: string) => call<{ items: RatifyItem[] }>("GET", `/devsecops/cab/bodies/${q(bodyId)}/to-ratify`),
  toRatify: (bodyId: string) => call<{ items: RatifyItem[] }>("GET", `/governance/bodies/${q(bodyId)}/to-ratify`),
};
