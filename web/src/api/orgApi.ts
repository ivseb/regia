import { call, queryString, q } from "../http";
import {
  type OrgUnitNode,
  type OrgUnitInput,
  type OrgMember,
  type UnitContents,
  type OrgRole,
  type OrgPerson,
  type OrgImportReport,
} from "./organizationTypes";

export const orgApi = {
  units: (f: { q?: string; limit?: number; archived?: boolean } = {}) =>
    call<{ items: OrgUnitNode[] }>(
      "GET",
      `/org/units${queryString({ q: f.q, limit: f.limit ? String(f.limit) : undefined, archived: f.archived ? "1" : undefined })}`,
    ),
  createUnit: (u: OrgUnitInput) => call<OrgUnitNode>("POST", "/org/units", u),
  updateUnit: (id: string, u: OrgUnitInput) => call<OrgUnitNode>("PATCH", `/org/units/${q(id)}`, u),
  /** parent_id vuoto = in cima. */
  moveUnit: (id: string, parent_id: string) => call<OrgUnitNode>("POST", `/org/units/${q(id)}/move`, { parent_id }),
  members: (id: string) => call<{ items: OrgMember[] }>("GET", `/org/units/${q(id)}/members`),
  contents: (id: string) => call<UnitContents>("GET", `/org/units/${q(id)}/contents`),
  setMember: (unit: string, member: string, role: OrgRole) =>
    call<{ items: OrgMember[] }>("PUT", `/org/units/${q(unit)}/members/${q(member)}`, { role }),
  removeMember: (unit: string, member: string) => call<void>("DELETE", `/org/units/${q(unit)}/members/${q(member)}`),
  people: (f: { q?: string; limit?: number } = {}) =>
    call<{ items: OrgPerson[] }>(
      "GET",
      `/org/people${queryString({ q: f.q, limit: f.limit ? String(f.limit) : undefined })}`,
    ),
  importPreview: (csv: string, delimiter?: string) =>
    call<OrgImportReport>("POST", "/org/import/preview", { csv, delimiter }),
  importConfirm: (csv: string, sha256: string, delimiter?: string) =>
    call<OrgImportReport>("POST", "/org/import/confirm", { csv, sha256, delimiter }),
};
