// Le schede del progetto raggruppate per domanda (verifica di usabilità, P7): dodici schede in fila uscivano dallo
// schermo. Il gruppo si ricava dalla scheda aperta, quindi i vecchi indirizzi «?scheda=<scheda>» restano validi: portano
// al gruppo giusto con la scheda giusta aperta. Una scheda che nessun gruppo conosce va nell'ultimo, mai persa.

/** «Dove siamo» (Avanzamento), «cosa si fa e quando» (Piano), «cosa è successo» (Storia). */
export const GRUPPI_PROGETTO: { key: "avanzamento" | "piano" | "storia"; tabs: string[] }[] = [
  {
    key: "avanzamento",
    tabs: ["panoramica", "valutazioni", "requisiti", "approvazioni", "documenti", "tracciabilita"],
  },
  { key: "piano", tabs: ["piano", "wp", "milestone"] },
  { key: "storia", tabs: ["attivita", "stato", "allegati"] },
];

export type Gruppo<T> = { key: string; tabs: T[] };

/** I gruppi con le schede che il progetto ha davvero (nessun gruppo vuoto); null per i tipi che non si raggruppano. */
export function raggruppa<T extends { key: string }>(type: string, tabs: T[]): Gruppo<T>[] | null {
  if (type !== "project") return null;
  const known = new Set(GRUPPI_PROGETTO.flatMap((g) => g.tabs));
  const out = GRUPPI_PROGETTO.map((g) => ({
    key: g.key,
    tabs: g.tabs.map((k) => tabs.find((x) => x.key === k)).filter((x): x is T => !!x),
  }));
  const extra = tabs.filter((x) => !known.has(x.key));
  if (extra.length > 0) out[out.length - 1].tabs.push(...extra);
  return out.filter((g) => g.tabs.length > 0);
}

/** Il gruppo che contiene la scheda. */
export function gruppoDi<T extends { key: string }>(groups: Gruppo<T>[], tab: string): Gruppo<T> | undefined {
  return groups.find((g) => g.tabs.some((x) => x.key === tab));
}
