/** Nomi ammessi nelle rotte delle azioni pronte, in ordine di presentazione. */
export const actionNames = ["question", "field", "back", "sla", "regulation"] as const;
export type ActionName = (typeof actionNames)[number];

export const isAction = (s: string): s is ActionName => actionNames.some((name) => name === s);

/** Ricerca nell'indirizzo di una pagina di azione: l'oggetto già scelto (e la fase, per «tornare indietro»). */
export type ActionSearch = { object?: string; stage?: string };
