// Le letture della pagina di un'applicazione, con le stesse chiavi in ogni scheda: aprirne una seconda non richiede altro.
import { useQuery } from "@tanstack/react-query";
import { eaApi } from "../../../api/eaApi";
import { tabApi } from "../../../api/summaryApi";
import { moduleOn } from "../../../modules";
import { useMe } from "../../../shell";

/** Ciò che le altre aree sanno dell'applicazione: lavori, rilasci, vulnerabilità, norme, rischi. */
export const useAround = (key: string) =>
  useQuery({ queryKey: ["element", key, "360"], queryFn: () => tabApi.application(key) });

/** Tecnologie, collegamenti e funzioni aziendali; assente per chi non legge l'architettura. */
export function useProfile(key: string) {
  const on = moduleOn(useMe().data, "architecture");
  return useQuery({
    queryKey: ["ea", "profile", key],
    queryFn: () => eaApi.profile(key),
    enabled: on,
    retry: false,
  });
}
