// Client delle regole «gruppo IdP ⇒ ruolo» e della coda dei reparti da collocare
// (internal/api/admin/idp_rules.go, internal/modules/identityrules).
import { call, q } from "../http";

export type RuleScope = "primary_unit" | "org";

export type IdPRule = {
  id: string;
  idp_group_id: string;
  idp_group_name: string;
  role_id: string;
  role_name: string;
  scope: RuleScope;
};
export type RuleRole = { id: string; name: string; scopes: string[] };
export type RuleInput = { idp_group_id: string; role_id: string; scope: RuleScope; confirm_org?: boolean };
export type RulePreview = {
  people: number;
  units: number;
  without_unit: number;
  externals: number;
  names: string[];
  without_names: string[];
  needs_confirm: boolean;
};
export type Unplaced = { value: string; count: number; people: string[] };

export const identityRulesApi = {
  rules: () => call<{ items: IdPRule[]; roles: RuleRole[] }>("GET", "/admin/idp/rules"),
  preview: (r: RuleInput) => call<RulePreview>("POST", "/admin/idp/rules/preview", r),
  create: (r: RuleInput) => call<{ id: string }>("POST", "/admin/idp/rules", r),
  remove: (id: string) => call<void>("DELETE", `/admin/idp/rules/${q(id)}`),
  unplaced: () => call<{ items: Unplaced[] }>("GET", "/admin/idp/unplaced"),
  locate: (value: string, unit_id: string) =>
    call<{ people: number }>("POST", "/admin/idp/unplaced/locate", { value, unit_id }),
};
