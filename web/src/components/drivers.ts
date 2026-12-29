// Le motivazioni fra cui sceglie chi apre una richiesta, con il nome dell'organizzazione o quello di partenza.
import { useQuery } from "@tanstack/react-query";
import { driversApi, driversKey, type Driver } from "../api/driversApi";
import { lookup } from "../i18n/core";

// i18n-ok: parole delle condizioni, uguali in ogni lingua (le riconosce il server, demand.standardDrivers)
const STANDARD: Record<string, string> = {
  strategic: "strategico",
  regulatory: "normativo",
  operational: "operativo",
  efficiency: "efficienza",
  risk: "rischio",
};
const START: Driver[] = Object.keys(STANDARD).map((key) => ({ key }));

/** Il nome di partenza nella lingua di chi legge; vuoto per una motivazione aggiunta dall'organizzazione. */
export const standardDriverName = (key: string) => lookup(`common.driver.${key}`) ?? "";

export type Drivers = {
  /** Quelle che si possono scegliere, nell'ordine deciso. */
  active: { key: string; name: string; standard: boolean }[];
  name: (key: string) => string;
  /** I modi di scriverla che le condizioni riconoscono: la chiave, la parola di partenza e il nome scelto. */
  words: (key: string) => string[];
};

export function driversOf(list: Driver[]): Drivers {
  const own = (key: string) => list.find((d) => d.key === key)?.name ?? "";
  const name = (key: string) => own(key) || standardDriverName(key) || key;
  return {
    active: list
      .filter((d) => !d.archived)
      .map((d) => ({
        key: d.key,
        name: name(d.key),
        standard: !d.name && !!standardDriverName(d.key),
      })),
    name,
    words: (key) => [key, STANDARD[key], own(key).toLowerCase()].filter(Boolean),
  };
}

export function useDrivers(): Drivers {
  const list = useQuery({ queryKey: driversKey, queryFn: driversApi.list, staleTime: 5 * 60_000 });
  return driversOf(list.data?.items ?? START);
}
