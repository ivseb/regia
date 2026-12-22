// «Chi fa cosa» (internal/api/who_does_what.go, internal/platform/rbac/tasks.go): le azioni del lavoro
// di tutti i giorni dei moduli accesi, con i ruoli che le permettono e le persone che le fanno; e, per
// chi si trova davanti un'azione che non può fare, chi la fa e a chi chiedere il ruolo.
import { useQuery } from "@tanstack/react-query";
import { call } from "../api";
import { lookup, tr } from "../i18n/core";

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
  /** Chi guida progetti aperti (ruolo sull'oggetto); manca col modulo Progetti spento. */ project_managers?: ProjectManager[];
};

/** Chi può fare un'azione (GET /who-can): al massimo cinque nomi, i ruoli che la danno, chi concede il ruolo. */
export type WhoCan = { perm: string; roles: string[]; holders: string[]; more: number; grantors: string[] };

export const whoDoesWhatApi = {
  coverage: () => call<Coverage>("GET", "/admin/who-does-what"),
  whoCan: (perm: string) => call<WhoCan>("GET", `/who-can?perm=${encodeURIComponent(perm)}`),
};

export function useCoverage(enabled = true) {
  return useQuery({ queryKey: ["chi-fa-cosa"], queryFn: whoDoesWhatApi.coverage, enabled });
}

export function useWhoCan(perm: string, enabled = true) {
  return useQuery({
    queryKey: ["chi-puo", perm],
    queryFn: () => whoDoesWhatApi.whoCan(perm),
    enabled,
    staleTime: 300_000,
  });
}

/** Il nome dell'azione («Approvare le BIA»); la chiave se manca la traduzione. */
export function dutyName(key: string): string {
  return lookup(`whoDoesWhat.duty.${key}.name`) ?? key;
}

/** Che cosa succede se nessuno fa l'azione. */
export function dutyHint(key: string): string {
  return lookup(`whoDoesWhat.duty.${key}.hint`) ?? "";
}

/** «A, B e C»: i nomi in una frase. */
export function namesText(names: string[], more = 0): string {
  const all = more > 0 ? [...names, tr("whoDoesWhat.others", { count: more })] : names;
  if (all.length <= 1) return all.join("");
  return `${all.slice(0, -1).join(", ")} ${tr("whoDoesWhat.and")} ${all[all.length - 1]}`;
}

/** I moduli di «Chi fa cosa», nell'ordine della pagina: «» è il lavoro comune, sempre acceso. */
export const COVERAGE_MODULES = [
  "",
  "demand",
  "projects",
  "architecture",
  "testing",
  "continuity",
  "devsecops",
  "grc",
] as const;
