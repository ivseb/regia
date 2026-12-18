import { call } from "./api";

export type WorkSummary = {
  id: string;
  scope: string;
  materials: string;
  expires_at: string;
  taken_at: string | null;
  submitted_at: string | null;
  report: string;
};

export type WorkRecord = WorkSummary & {
  person: string;
  change: string;
  test: string;
  approved_at: string | null;
  approver: string;
  revoked_at: string | null;
  active: boolean;
};

type WorkOption = { id: string; name: string };
export type WorkList = { items: WorkRecord[]; people: WorkOption[]; changes: WorkOption[] };
type Assignment = { member_id: string; change_id: string; scope: string; materials: string; expires_at: string };
const atTest = (key: string) => `/security-tests/${encodeURIComponent(key)}/supplier-work`;
const portal = "/supplier-portal/security-work";

export const securityWork = {
  list: (key: string) => call<WorkList>("GET", atTest(key)),
  assign: (key: string, input: Assignment) => call<{ id: string }>("POST", atTest(key), input),
  review: (key: string, id: string, decision: "approve" | "revoke") =>
    call<void>("POST", `${atTest(key)}/${encodeURIComponent(id)}/${decision}`),
  approved: (key: string) =>
    call<{ items: WorkRecord[] }>("GET", `/changes/${encodeURIComponent(key)}/external-reports`),
  portal: () => call<{ items: WorkSummary[]; now: string }>("GET", portal),
  take: (id: string) => call<void>("POST", `${portal}/${encodeURIComponent(id)}/take`),
  deliver: (id: string, report: string) => call<void>("POST", `${portal}/${encodeURIComponent(id)}/return`, { report }),
};
