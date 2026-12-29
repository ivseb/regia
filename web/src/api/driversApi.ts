// Le motivazioni di una richiesta scelte dall'organizzazione (internal/api/demand/drivers.go).
import { call } from "./";

/** `name` manca per una motivazione di partenza lasciata com'è: il nome lo dà il catalogo. */
export type Driver = { key: string; name?: string; archived?: boolean };

export const driversKey = ["demand-drivers"] as const;
export const driversApi = {
  list: () => call<{ items: Driver[] }>("GET", "/demand/drivers"),
  save: (items: { key?: string; name?: string }[]) => call<{ items: Driver[] }>("PUT", "/demand/drivers", { items }),
};
