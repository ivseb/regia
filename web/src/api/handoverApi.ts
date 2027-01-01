import { call, q } from "../http";

/** I tipi di voce, nell'ordine in cui si mostrano: il lavoro che non può aspettare sta prima delle responsabilità. */
export const KINDS = [
  "approval",
  "role",
  "work",
  "condition",
  "finding",
  "test",
  "audit_request",
  "control",
  "body",
  "team",
  "space",
  "unit",
  "assignment",
  "config",
  "delegation",
] as const;
export type Kind = (typeof KINDS)[number];
export type HandoverItem = {
  kind: Kind;
  id: string;
  key: string;
  title: string;
  role?: string;
  role_name?: string;
  single?: boolean;
  others?: number;
  detail?: string;
};
export type Handover = { member: string; items: HandoverItem[] };

export const handoverApi = {
  get: (id: string) => call<Handover>("GET", `/admin/members/${q(id)}/handover`),
  apply: (id: string, to: string, reason: string) =>
    call<{ moved: Record<string, number>; left: { id: string; code: string; detail: string }[] }>(
      "POST",
      `/admin/members/${q(id)}/handover`,
      { to, reason },
    ),
};
