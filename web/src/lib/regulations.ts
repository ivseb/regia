// Norme a cui è soggetta l'organizzazione (scelta in Configurazione → Rischi e incidenti).
// useNorme dice se vale DORA; etichettaCritica dà il nome dell'etichetta delle applicazioni con
// funzione critica: «DORA» se la norma vale, altrimenti «Funzione critica».
import { useQuery } from "@tanstack/react-query";
import { call } from "../api";
import { useT } from "../i18n/react";
import type { Bound } from "../i18n/core";

export type Norme = { dora: boolean; can_edit: boolean };

export const regulationsApi = {
  get: () => call<Norme>("GET", "/regulations"),
  save: (dora: boolean) => call<Norme>("PUT", "/regulations", { dora }),
};

type T = Bound["t"];

/** Il nome dell'etichetta di una funzione critica: «DORA» o «Funzione critica». */
export function criticalLabel(t: T, dora: boolean): string {
  return dora ? t("risks.norme.dora") : t("risks.norme.critica");
}

/**
 * Le norme dell'organizzazione. Finché non arrivano vale «DORA spenta» (niente nome di norma).
 * `etichettaCritica(t)` dà l'etichetta già scelta.
 */
export function useRegulations(): { dora: boolean; ready: boolean; criticalLabel: (t?: T) => string } {
  const t0 = useT();
  const q = useQuery({ queryKey: ["norme"], queryFn: regulationsApi.get, staleTime: 60_000 });
  const dora = q.data?.dora ?? false;
  return { dora, ready: !!q.data, criticalLabel: (t = t0) => criticalLabel(t, dora) };
}
