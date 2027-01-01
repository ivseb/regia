import { useQuery } from "@tanstack/react-query";
import { whoDoesWhatApi } from "../api/whoDoesWhatApi";
import { tr } from "../i18n/core";

export function useGrantors(enabled = true) {
  return useQuery({
    queryKey: ["grantors"],
    queryFn: whoDoesWhatApi.grantors,
    enabled,
    staleTime: 300_000,
  });
}

/** «Anna Moretti, Marco Gallo», o «chi amministra l'organizzazione» se non c'è un nome da dire. */
export function grantorsText(names: string[] | undefined): string {
  return names && names.length > 0 ? names.join(", ") : tr("whoApproves.grants.amministratore");
}
