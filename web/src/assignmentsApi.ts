// Client degli incarichi su un'unità (internal/api/assignments.go, docs/development/access.md): chi ha
// quale ruolo sull'unità, chi può assegnarne e la revoca.
import { call, q } from "./http";

export type HolderKind = "member" | "group" | "unit";

export type Assignment = {
  id: string;
  role_id: string;
  role_name: string;
  holder_kind: HolderKind;
  holder_id: string;
  holder_name: string;
  unit_id: string | null;
  unit_name: string;
  only_this_unit: boolean;
  from: string;
  until: string | null;
  origin: "manual" | "idp" | "manager" | "system";
  reason: string;
  active: boolean;
  can_revoke: boolean;
};

export type AssignableRole = { id: string; name: string; description: string; delegable: boolean };

export type AssignmentInput = {
  role_id: string;
  member_id?: string;
  group_id?: string;
  holder_unit_id?: string;
  holder_include_sub?: boolean;
  only_this_unit?: boolean;
  from?: string;
  until?: string;
  reason: string;
};

export const assignmentsApi = {
  ofUnit: (unit: string) =>
    call<{ items: Assignment[]; roles: AssignableRole[] }>("GET", `/org/units/${q(unit)}/assignments`),
  assign: (unit: string, input: AssignmentInput) =>
    call<{ id: string }>("POST", `/org/units/${q(unit)}/assignments`, input),
  revoke: (id: string, reason: string) => call<void>("POST", `/assignments/${q(id)}/revoke`, { reason }),
  ofMember: (member: string) => call<{ items: Assignment[] }>("GET", `/members/${q(member)}/assignments`),
};
