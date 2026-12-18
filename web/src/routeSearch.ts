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

export type ListSearch = { q?: string; sel?: string; vista?: "lista" | "tabella"; v?: string; g?: string };

/** Validazione comune dei parametri dell'indirizzo, per le rotte delle liste. */
export function validateListSearch(s: Record<string, unknown>): ListSearch {
  const str = (x: unknown) => (typeof x === "string" && x ? x : undefined);
  return {
    q: typeof s.q === "string" ? s.q : undefined,
    sel: str(s.sel),
    v: str(s.v),
    g: str(s.g),
    vista: s.vista === "tabella" || s.vista === "lista" ? s.vista : undefined,
  };
}
