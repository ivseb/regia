// Chi concede ruoli e deleghe (GET /api/v1/grantors, internal/api/chi_concede.go): dove manca un
// permesso l'interfaccia dice «chiedilo a …» con dei nomi invece di un errore (seconda verifica per
// compiti, ondata B). Sono gli amministratori dell'organizzazione, al massimo tre, escluso chi guarda.
import { useQuery } from "@tanstack/react-query";
import { call } from "./api";
import { tr } from "./i18n/core";

export function useGrantors(enabled = true) {
  return useQuery({
    queryKey: ["grantors"],
    queryFn: () => call<{ names: string[] }>("GET", "/grantors"),
    enabled,
    staleTime: 300_000,
  });
}

/** «Anna Moretti, Marco Gallo», o «chi amministra l'organizzazione» se non c'è un nome da dire. */
export function grantorsText(names: string[] | undefined): string {
  return names && names.length > 0 ? names.join(", ") : tr("ondata2.b.chi.amministratore");
}
