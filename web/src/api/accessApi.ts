// Client della revisione degli accessi (docs/development/access-review.md): scadenze, campagne su
// Regia e sulle applicazioni del catalogo, conti delle applicazioni. Rispecchia internal/api/access/access.go.
import { ApiError, call, q, queryString } from "./";

export type Person = { id: string; name: string };
export type CampaignKind = "regia" | "applications";
export type CampaignStatus = "draft" | "open" | "closed";
export type Part = "roles" | "groups" | "group_roles" | "externals" | "unit_assignments";
export type Scope = { parts: Part[]; roles: string[]; groups: string[]; applications: string[]; controls: string[] };
export type Counts = {
  total: number;
  pending: number;
  keep: number;
  revoke: number;
  /** Non decise da nessuno, chiuse con la regola della campagna (comprese in keep e revoke). */
  auto_keep: number;
  auto_revoke: number;
  applied: number;
  to_apply: number;
  idp_todo: number;
  app_requested: number;
  failed: number;
  reviewers: number;
  unassigned: number;
};
export type Campaign = {
  id: string;
  number: number;
  kind: CampaignKind;
  title: string;
  description: string;
  status: CampaignStatus;
  scope: Scope;
  default_reviewer: Person | null;
  reviewers: Record<string, string>;
  reviewer_names: Record<string, string>;
  due_on: string | null;
  reminder_days: number;
  undecided: "keep" | "revoke";
  evidence_valid_days: number;
  evidence: { key: string; application?: string }[];
  evidence_note: string;
  created_by: Person | null;
  created_at: string;
  launched_by: Person | null;
  launched_at: string | null;
  closed_by: Person | null;
  closed_at: string | null;
  overdue: boolean;
  counts: Counts;
  mine: number;
  can_manage: boolean;
};
export type CampaignInput = {
  kind?: CampaignKind;
  title?: string;
  description?: string;
  due_on?: string;
  reminder_days?: number;
  undecided?: "keep" | "revoke";
  evidence_valid_days?: number;
  default_reviewer_id?: string;
  reviewers?: Record<string, string>;
  scope?: Partial<Scope>;
};
export type ItemKind = "role" | "group" | "group_role" | "membership" | "app_role" | "unit_assignment";
export type Outcome =
  | "none"
  | "applied"
  | "to_apply"
  | "idp_todo"
  | "idp_done"
  | "app_requested"
  | "app_verified"
  | "manual_done"
  | "gone"
  | "failed";
export type Decision = "pending" | "keep" | "revoke";
export type Item = {
  id: string;
  kind: ItemKind;
  member_id: string | null;
  group_id: string | null;
  role_id: string | null;
  application_id: string | null;
  account_id: string | null;
  app_role: string;
  subject: string;
  target: string;
  snapshot: Record<string, unknown>;
  reviewer: Person | null;
  decision: Decision;
  decided_by: Person | null;
  decided_at: string | null;
  auto_decided: boolean;
  note: string;
  outcome: Outcome;
  outcome_code: string;
  outcome_note: string;
  outcome_by: Person | null;
  outcome_at: string | null;
  campaign_number: number;
  campaign_title: string;
  campaign_status: CampaignStatus;
  can_decide: boolean;
};
export type ItemFilter = { reviewer?: string; decision?: string; outcome?: string; kind?: string; q?: string };
export type Result = { updated: number; outcomes: Record<string, number> };

export type AppSummary = {
  id: string;
  key: string;
  title: string;
  code: string;
  owner: Person | null;
  accounts: number;
  unmatched: number;
  suspended: number;
  privileged: number;
  revocations_requested: number;
  last_import_at: string | null;
  last_review_at: string | null;
};
export type Account = {
  id: string;
  account: string;
  email: string;
  name: string;
  roles: string[];
  privileged: boolean;
  last_login_at: string | null;
  member: Person | null;
  member_status: "active" | "invited" | "suspended" | "anonymized" | "none";
  status: "active" | "removed";
  first_seen_at: string;
  last_seen_at: string;
  removed_at: string | null;
  dormant: boolean;
  revocations_requested: number;
};
export type AccountImport = {
  id: string;
  source: "csv" | "api";
  mode: "full" | "delta";
  actor: Person | null;
  counts: Record<string, number>;
  created_at: string;
};
export type AccountFilter = {
  status: "active" | "removed" | "all";
  q?: string;
  signal?: string;
  sort?: string;
  limit: number;
  offset: number;
};
export type AccountsView = {
  application: { id: string; key: string; title: string; code: string };
  owner: Person | null;
  accounts: Account[];
  /** I conti che passano i filtri, in tutte le pagine. */
  total: number;
  imports: AccountImport[];
  can_import: boolean;
};
export type AccountEvent = {
  id: string;
  account: string;
  event: string;
  roles: string[];
  actor: Person | null;
  note: string;
  campaign_number: number | null;
  created_at: string;
};
export type ImportResult = {
  import_id: string;
  added: number;
  removed: number;
  changed: number;
  unchanged: number;
  unmatched: number;
  verified: number;
  errors: { row: number; code: string }[];
};

export type Expiring = {
  kind: "member" | "role" | "group";
  member_id: string | null;
  member_name: string;
  group_id: string | null;
  group_name: string;
  role_id: string | null;
  role_name: string;
  expires_at: string;
  set_by_name: string;
  assignment_id: string | null;
  expired: boolean;
};

/** Carica il CSV dei conti in multipart (campo «file»). */
async function uploadAccounts(app: string, file: File, mode: "full" | "delta"): Promise<ImportResult> {
  const form = new FormData();
  form.append("file", file, file.name);
  form.append("mode", mode);
  const res = await fetch(`/api/v1/access/applications/${q(app)}/accounts`, {
    method: "POST",
    credentials: "same-origin",
    body: form,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok)
    throw new ApiError(
      res.status,
      data.code ?? "unknown",
      data.detail ?? res.statusText,
      data.field,
      data.problems,
      undefined,
      data.params,
    );
  return data as ImportResult;
}

const B = "/access-reviews";

export const accessApi = {
  /** can_see_all: vede tutte le campagne (chi le gestisce, l'auditor, la conformità); gli altri solo quelle con voci loro. */
  campaigns: () => call<{ items: Campaign[]; can_manage: boolean; can_see_all: boolean }>("GET", B),
  campaign: (ref: string | number) => call<Campaign>("GET", `${B}/${q(String(ref))}`),
  create: (input: CampaignInput) => call<Campaign>("POST", B, input),
  update: (ref: string | number, input: CampaignInput) => call<Campaign>("PATCH", `${B}/${q(String(ref))}`, input),
  remove: (ref: string | number) => call<void>("DELETE", `${B}/${q(String(ref))}`),
  launch: (ref: string | number) => call<Campaign>("POST", `${B}/${q(String(ref))}/launch`),
  close: (ref: string | number) => call<Campaign>("POST", `${B}/${q(String(ref))}/close`),
  items: (ref: string | number, f: ItemFilter = {}) =>
    call<{ items: Item[] }>("GET", `${B}/${q(String(ref))}/items${queryString(f)}`),
  mine: () => call<{ items: Item[] }>("GET", `${B}/mine`),
  decide: (ref: string | number, ids: string[], decision: "keep" | "revoke", note: string) =>
    call<Result>("POST", `${B}/${q(String(ref))}/decide`, { ids, decision, note }),
  reassign: (ref: string | number, ids: string[], reviewer_id: string) =>
    call<Result>("POST", `${B}/${q(String(ref))}/reassign`, { ids, reviewer_id }),
  apply: (ref: string | number, ids: string[]) => call<Result>("POST", `${B}/${q(String(ref))}/apply`, { ids }),
  resolve: (ref: string | number, ids: string[], note: string) =>
    call<Result>("POST", `${B}/${q(String(ref))}/resolve`, { ids, note }),
  exportURL: (ref: string | number) => `/api/v1${B}/${q(String(ref))}/export.csv`,

  groups: () => call<{ items: { id: string; name: string }[] }>("GET", "/groups"),
  applications: () => call<{ items: AppSummary[]; can_import: boolean }>("GET", "/access/applications"),
  accounts: (app: string, f: AccountFilter) =>
    call<AccountsView>("GET", `/access/applications/${q(app)}/accounts${queryString(f)}`),
  history: (app: string) => call<{ items: AccountEvent[] }>("GET", `/access/applications/${q(app)}/history`),
  importCSV: uploadAccounts,

  expiring: (days = 60) => call<{ items: Expiring[] }>("GET", `/admin/expiring?days=${days}`),
  setMemberExpiry: (id: string, access_until: string | null) =>
    call<void>("PUT", `/admin/members/${q(id)}/expiry`, { access_until }),
  setAssignmentExpiry: (id: string, expires_at: string | null) =>
    call<void>("PUT", `/admin/role-assignments/${q(id)}/expiry`, { expires_at }),
  setGroupMemberExpiry: (group: string, member: string, expires_at: string | null) =>
    call<void>("PUT", `/admin/groups/${q(group)}/members/${q(member)}/expiry`, { expires_at }),
};

/** Le voci ancora aperte fuori da Regia o in attesa di chi ha i permessi. */
export const OPEN_OUTCOMES: Outcome[] = ["to_apply", "idp_todo", "app_requested", "failed"];

/** Giorni fra oggi e una data AAAA-MM-GG (negativi = passata). */
export function daysTo(day: string, now = new Date()): number {
  const [y, m, d] = day.split("-").map(Number);
  const target = Date.UTC(y, m - 1, d);
  const today = Date.UTC(now.getFullYear(), now.getMonth(), now.getDate());
  return Math.round((target - today) / 86_400_000);
}

/** Avanzamento della campagna: le voci decise sul totale, in percentuale intera. */
export function progress(c: Counts): number {
  if (c.total === 0) return 0;
  return Math.round(((c.total - c.pending) / c.total) * 100);
}
