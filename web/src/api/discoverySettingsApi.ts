import { call } from "../http";

export type CreatorKind = "member" | "group" | "unit";
export type Creator = { kind: CreatorKind; id: string; name: string };
/** Le impostazioni di Discovery dell'organizzazione: le legge e le cambia solo chi amministra. */
export type DiscoverySettings = {
  /** `requests`: chi può aprire una richiesta; `chosen`: solo chi è nell'elenco. */
  creator_mode: "requests" | "chosen";
  creators: Creator[];
  /** Repository leggibili anche se non sono collegati a un'applicazione. */
  repositories: string[];
};

export const discoverySettingsApi = {
  get: () => call<DiscoverySettings>("GET", "/discovery/settings"),
  save: (s: DiscoverySettings) => call<DiscoverySettings>("PUT", "/discovery/settings", s),
  /** L'accesso di un quarto d'ora di chi amministra a una Discovery a cui non partecipa. */
  enter: (id: string, tenant: string, reason: string) =>
    call<{ id: string }>("POST", "/discovery/" + encodeURIComponent(id), { action: "override", tenant, text: reason }),
};
