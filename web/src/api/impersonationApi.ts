import { call } from "../http";

export type SimulateRole = { name: string; key?: string; via_group?: string; admin?: boolean };
export type SimulateObjectRole = { key: string; name: string; elements: number };
export type SimulateBody = { id: string; name: string; role: "chair" | "secretary" | "member" };
export type SimulateUnit = { name: string; role: "manager" | "finance_ref" | "member" };

/** Una persona che si può simulare, con ciò che serve a sceglierla. */
export type SimulatePerson = {
  member_id: string;
  display_name: string;
  email: string;
  member_type: string;
  admin: boolean;
  /** I profili di «Chi sei per Regia» (internal/api/profile/roles.go), dal principale. */
  profiles: string[];
  roles: SimulateRole[];
  object_roles: SimulateObjectRole[];
  groups: string[];
  teams: string[];
  bodies: SimulateBody[];
  units: SimulateUnit[];
  supplier?: string;
  last_login_at: string | null;
  /** È la persona che si sta simulando adesso. */
  current: boolean;
};

export const simulateApi = {
  people: () => call<{ items: SimulatePerson[] }>("GET", "/admin/impersonation/people"),
  start: (input: { member_id: string; read_only: boolean }) => call<void>("POST", "/admin/impersonation", input),
  stop: () => call<void>("DELETE", "/admin/impersonation"),
};
