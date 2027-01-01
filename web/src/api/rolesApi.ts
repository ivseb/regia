// Client dell'editor dei ruoli (internal/api/elements/stakeholders.go): chi ha
// quale ruolo su un elemento, chi lo può cambiare, e la creazione del progetto con il PM scelto.
import { call, type Element, q } from "./";

/** Chi ha un ruolo: una persona o un gruppo. */
export type RoleHolder = { member_id: string | null; group_id: string | null; name: string };

/** Un ruolo dell'elemento nell'editor. */
export type RoleSlot = {
  key: string;
  name: string;
  /** Obbligatorio (ruoli del progetto, program manager): se manca la scheda lo segnala. */
  required: boolean;
  /** Un titolare solo: assegnarlo sostituisce chi c'era. */
  single: boolean;
  can_edit: boolean;
  holders: RoleHolder[];
  /** Va a una persona, non a un gruppo (PM, program manager). */
  person_only: boolean;
};

export type ElementRoles = {
  roles: RoleSlot[];
  /** Gli altri ruoli dell'organizzazione che si possono aggiungere. */
  others: { key: string; name: string }[];
  can_edit: boolean;
  confidential: boolean;
};

/** reason: perché si cambia il ruolo; il server la chiede se qualcuno lo perde. */
export type HolderInput = { member_id?: string; group_id?: string; replace?: boolean; reason?: string };

/** additional_project_key: un UUID che chiede un progetto in più; ripetuto, ritrova quello già creato. */
export type RequestProjectInput = {
  manager_id?: string;
  business_owner_id?: string;
  additional_project_key?: string;
  title?: string;
};

export const roleKeys = {
  of: (ref: string) => ["element-roles", ref] as const,
};

export const rolesApi = {
  roles: (ref: string) => call<ElementRoles>("GET", `/elements/${q(ref)}/roles`),
  set: (ref: string, role: string, h: HolderInput) =>
    call<ElementRoles>("PUT", `/elements/${q(ref)}/stakeholders/${q(role)}`, h),
  /** Toglie un titolare dal ruolo: la motivazione è obbligatoria e resta nella storia. */
  remove: (ref: string, role: string, h: RoleHolder, reason: string) => {
    const p = h.member_id ? `member_id=${q(h.member_id)}` : `group_id=${q(h.group_id ?? "")}`;
    return call<ElementRoles>("DELETE", `/elements/${q(ref)}/stakeholders/${q(role)}?${p}`, { reason });
  },
  /** Team owner dell'applicazione (architecture.write): il suo responsabile rivede gli accessi. */
  appTeam: (appId: string, teamId: string) =>
    call<unknown>("PATCH", `/architecture/applications/${q(appId)}`, { team_id: teamId }),
  /** «Crea il progetto» dalla richiesta approvata, con il PM e il referente di business scelti. */
  projectFromRequest: (ref: string, input: RequestProjectInput) =>
    call<{ project: Element; created: boolean }>("POST", `/demand/requests/${q(ref)}/project`, input),
};

/** Ruoli obbligatori senza nessuno. */
export const missingRoles = (r: ElementRoles | undefined): RoleSlot[] =>
  (r?.roles ?? []).filter((s) => s.required && s.holders.length === 0);

/** Evento con cui un avviso («mancano ruoli») apre l'editor della scheda su un ruolo. */
export const OPEN_ROLE_EVENT = "regia:apri-ruolo";
export function openRoleEditor(role: string) {
  window.dispatchEvent(new CustomEvent<string>(OPEN_ROLE_EVENT, { detail: role }));
}
