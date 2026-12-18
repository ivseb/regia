// I parametri devono essere validabili anche prima di caricare la pagina.
export const TAB_KEYS = [
  "sintesi",
  "panoramica",
  "attivita",
  "dettagli",
  "analisi",
  "valutazioni",
  "requisiti",
  "piano",
  "wp",
  "milestone",
  "stato",
  "approvazioni",
  "allegati",
  "produzione",
  "gate",
  "progetti",
  "test",
  "documenti",
  "tracciabilita",
  "agenda",
  "conti",
] as const;
export type TabKey = (typeof TAB_KEYS)[number];

export type ListSearch = { q?: string; sel?: string; view?: "lista" | "tabella"; v?: string; g?: string };

/** Un parametro di testo dell'indirizzo: solo una stringa non vuota, altrimenti assente. */
export const searchText = (v: unknown) => (typeof v === "string" && v ? v : undefined);

/** Un parametro sì/no dell'indirizzo: vale true se c'è («1», «true»), altrimenti è assente. */
export const searchFlag = (v: unknown) => (v === true || v === "1" || v === 1 || v === "true" ? true : undefined);

/** Validazione comune dei parametri dell'indirizzo, per le rotte delle liste. */
export function validateListSearch(s: Record<string, unknown>): ListSearch {
  return {
    q: typeof s.q === "string" ? s.q : undefined,
    sel: searchText(s.sel),
    v: searchText(s.v),
    g: searchText(s.g),
    view: s.view === "tabella" || s.view === "lista" ? s.view : undefined,
  };
}
