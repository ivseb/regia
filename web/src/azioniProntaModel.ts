// Azioni pronte: i nomi e la ricerca nell'indirizzo (senza chiamate di rete, così i test girano da soli).

export type AzioneNome = "domanda" | "campo" | "sla" | "norma" | "indietro";
/** Nell'ordine in cui si elencano. */
export const AZIONI: AzioneNome[] = ["domanda", "campo", "indietro", "sla", "norma"];

export const isAzione = (s: string): s is AzioneNome => (AZIONI as string[]).includes(s);

/** Ricerca nell'indirizzo di una pagina di azione: l'oggetto già scelto (e la fase, per «tornare indietro»). */
export type AzioneSearch = { oggetto?: string; fase?: string };
