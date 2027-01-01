import { useQuery } from "@tanstack/react-query";
import { whoDoesWhatApi } from "../api/whoDoesWhatApi";
import { lookup, tr } from "../i18n/core";

export {
  whoDoesWhatApi,
  type Coverage,
  type DutyCoverage,
  type DutyLevel,
  type ProjectManager,
  type WhoCan,
} from "../api/whoDoesWhatApi";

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
