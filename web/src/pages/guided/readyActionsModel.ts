// Azioni pronte: i nomi e la ricerca nell'indirizzo (senza chiamate di rete, così i test girano da soli).

export type ActionName = "question" | "field" | "sla" | "regulation" | "back";
/** Nell'ordine in cui si elencano. */
export const AZIONI: ActionName[] = ["question", "field", "back", "sla", "regulation"];

export const isAction = (s: string): s is ActionName => (AZIONI as string[]).includes(s);

/** Ricerca nell'indirizzo di una pagina di azione: l'oggetto già scelto (e la fase, per «tornare indietro»). */
export type ActionSearch = { object?: string; stage?: string };
