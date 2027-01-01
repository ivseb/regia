import { useQuery } from "@tanstack/react-query";
import { regulationsApi } from "../api/regulationsApi";
import { useT } from "../i18n/react";
import type { Bound } from "../i18n/core";

export { regulationsApi, type Regulations as Norme } from "../api/regulationsApi";

type T = Bound["t"];

/** Il nome dell'etichetta di una funzione critica: «DORA» o «Funzione critica». */
export function criticalLabel(t: T, dora: boolean): string {
  return dora ? t("risks.norme.dora") : t("risks.norme.critica");
}

/**
 * Le norme dell'organizzazione. Finché non arrivano vale «DORA spenta» (niente nome di norma).
 * `criticalLabel(t)` dà l'etichetta già scelta.
 */
export function useRegulations(): { dora: boolean; ready: boolean; criticalLabel: (t?: T) => string } {
  const t0 = useT();
  const q = useQuery({ queryKey: ["norme"], queryFn: regulationsApi.get, staleTime: 60_000 });
  const dora = q.data?.dora ?? false;
  return { dora, ready: !!q.data, criticalLabel: (t = t0) => criticalLabel(t, dora) };
}
