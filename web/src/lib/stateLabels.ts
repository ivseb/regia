// Nomi per lingua delle fasi, per nome: lo stato di un elemento nelle liste arriva come nome, qui si
// trova l'etichetta della lingua corrente (con ripiego sul nome). Vedi docs/development/language-labels.md.
import { useCallback } from "react";
import { useQuery } from "@tanstack/react-query";
import { stateLabelsApi } from "../api/stateLabelsApi";
import { useLang } from "../i18n/react";
import { localName } from "../i18n/localName";

/** Le etichette ricevute con l’elemento hanno la precedenza su quelle generali della fase. */
export function useStateName(): (name: string, labels?: Record<string, string> | null) => string {
  const lang = useLang();
  const q = useQuery({
    queryKey: ["state-labels"],
    queryFn: stateLabelsApi.list,
    staleTime: 60_000,
  });
  const map = q.data?.items;
  return useCallback((name, labels) => localName(name, labels ?? map?.[name], lang), [map, lang]);
}
