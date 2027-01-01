import { call, queryString } from "../http";

export type DutyLevel = "blocking" | "advised";
export type DutyCoverage = {
  key: string;
  /** Chiave del modulo (web/src/modules.ts); vuota = sempre acceso. */
  module: string;
  perms: string[];
  level: DutyLevel;
  enabled: boolean;
  roles: { id: string; key?: string; name: string }[];
  holders: { id: string; name: string }[];
};
export type ProjectManager = { id: string; name: string; projects: number };
export type Coverage = {
  items: DutyCoverage[];
  blocking_gaps: number;
  /** Il campo manca quando il modulo Progetti è spento. */
  project_managers?: ProjectManager[];
};

/** Chi può fare un'azione (GET /who-can): al massimo cinque nomi, i ruoli che la danno, chi concede il ruolo. */
export type WhoCan = { perm: string; roles: string[]; holders: string[]; more: number; grantors: string[] };

export const whoDoesWhatApi = {
  coverage: () => call<Coverage>("GET", "/admin/who-does-what"),
  whoCan: (perm: string) => call<WhoCan>("GET", "/who-can" + queryString({ perm })),
  /** Fino a tre amministratori che concedono ruoli e deleghe, escluso chi chiede. */
  grantors: () => call<{ names: string[] }>("GET", "/grantors"),
};
