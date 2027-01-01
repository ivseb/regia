// Client dell'accesso d'emergenza (internal/api/emergency/emergency.go, internal/modules/emergency).
import { call, q } from "./";

export type EmergencyRole = { id: string; name: string; scopes: string[] };
export type EmergencyAccess = {
  id: string;
  member_id: string;
  member_name: string;
  role_name: string;
  unit_id: string | null;
  element_id: string | null;
  target: string;
  reason: string;
  starts_at: string;
  ends_at: string;
  active: boolean;
  review_status: "open" | "closed";
  review_outcome: "justified" | "not_justified" | null;
  review_note: string;
  reviewed_by: string | null;
  reviewed_at: string | null;
  can_review: boolean;
};
export type EmergencyMe = { enabled: boolean; roles: EmergencyRole[]; active: EmergencyAccess[]; hours: number };
export type EmergencyRequest = { role_id: string; unit_id?: string; element?: string; reason: string; hours: number };

export const emergencyApi = {
  mine: () => call<EmergencyMe>("GET", "/me/emergency-access"),
  request: (r: EmergencyRequest) => call<EmergencyAccess>("POST", "/me/emergency-access", r),
  reviews: (status: "open" | "closed" = "open") =>
    call<{ items: EmergencyAccess[] }>("GET", `/emergency-access/reviews?status=${status}`),
  review: (id: string, outcome: "justified" | "not_justified", note: string) =>
    call<void>("POST", `/emergency-access/${q(id)}/review`, { outcome, note }),
  settings: () => call<{ enabled: boolean; hours: number }>("GET", "/admin/emergency-access"),
  setEnabled: (enabled: boolean) => call<void>("PUT", "/admin/emergency-access", { enabled }),
  markRole: (id: string, emergency: boolean) => call<void>("PUT", `/admin/roles/${q(id)}/emergency`, { emergency }),
};
