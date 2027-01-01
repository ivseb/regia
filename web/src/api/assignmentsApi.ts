// Client degli incarichi su un'unità (internal/api/assignments/assignments.go, docs/development/access.md): chi ha
// quale ruolo sull'unità, chi può assegnarne e la revoca; unità responsabile e condivisioni di un elemento.
import { call, q } from "../http";
import type { SeparationWarning } from "./separationApi";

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
  /** L’ultimo giorno compreso: `until` è la mezzanotte del giorno dopo. */ last_day: string | null;
  origin: "manual" | "idp" | "manager" | "system" | "idp_rule" | "emergency";
  reason: string;
  active: boolean;
  can_revoke: boolean;
  /** Incarico manuale di chi ha cambiato unità: decade a questa data se nessuno lo conferma. */
  confirm_by: string | null;
  can_confirm: boolean;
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

export type ShareLevel = "read" | "collaborate";

export type Sharing = {
  unit_id: string | null;
  unit_name: string;
  shares: { unit_id: string; unit_name: string; level: ShareLevel; reason: string; by: string; at: string }[];
  inherited: string[];
  /** L'unità che ha chiesto la richiesta, quando la legge senza risponderne. */
  requesting: string;
  can_manage: boolean;
};

export const assignmentsApi = {
  ofUnit: (unit: string) =>
    call<{ items: Assignment[]; roles: AssignableRole[] }>("GET", `/org/units/${q(unit)}/assignments`),
  assign: (unit: string, input: AssignmentInput, override?: string) =>
    call<{ id: string; warnings: SeparationWarning[] }>("POST", `/org/units/${q(unit)}/assignments`, input, override),
  revoke: (id: string, reason: string) => call<void>("POST", `/assignments/${q(id)}/revoke`, { reason }),
  confirm: (id: string) => call<void>("POST", `/assignments/${q(id)}/confirm`),
  sharing: (ref: string) => call<Sharing>("GET", `/elements/${q(ref)}/sharing`),
  share: (ref: string, unit: string, level: ShareLevel, reason: string) =>
    call<void>("PUT", `/elements/${q(ref)}/shares/${q(unit)}`, { level, reason }),
  unshare: (ref: string, unit: string) => call<void>("DELETE", `/elements/${q(ref)}/shares/${q(unit)}`),
  setUnit: (ref: string, unit_id: string, reason: string) =>
    call<void>("PUT", `/elements/${q(ref)}/unit`, { unit_id, reason }),
};
