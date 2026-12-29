// Le schede di progetto e richiesta raggruppate per domanda: dodici schede in fila uscivano dallo
// schermo. Il gruppo si ricava dalla scheda aperta, quindi i vecchi indirizzi «?tab=<scheda>» restano validi: portano
// al gruppo giusto con la scheda giusta aperta. Una scheda che nessun gruppo conosce va nell'ultimo, mai persa.

/** «Dove siamo» (Avanzamento), «cosa si fa e quando» (Piano), «cosa è successo» (Storia). */
export const GRUPPI_PROGETTO: { key: "avanzamento" | "piano" | "storia"; tabs: string[] }[] = [
  {
    key: "avanzamento",
    tabs: ["overview", "assessments", "requirements", "approvals", "documents", "traceability"],
  },
  { key: "piano", tabs: ["plan", "wp", "milestone"] },
  { key: "storia", tabs: ["activity", "status", "attachments"] },
];

/** La richiesta: che cosa si chiede, il lavoro per capirla e stimarla, che cosa è successo. */
const REQUEST_GROUPS = [
  { key: "richiesta", tabs: ["summary"] },
  { key: "analisi", tabs: ["details", "analysis", "assessments", "requirements", "plan", "gate"] },
  { key: "seguito", tabs: ["activity", "approvals", "status", "attachments"] },
];
const GROUPS: Record<string, { key: string; tabs: string[] }[]> = {
  project: GRUPPI_PROGETTO,
  business_request: REQUEST_GROUPS,
};

export type Gruppo<T> = { key: string; tabs: T[] };

/** I gruppi con le schede che il progetto ha davvero (nessun gruppo vuoto); null per i tipi che non si raggruppano. */
export function group_by<T extends { key: string }>(type: string, tabs: T[]): Gruppo<T>[] | null {
  const own = GROUPS[type];
  if (!own) return null;
  const known = new Set(own.flatMap((g) => g.tabs));
  const out = own.map((g) => ({
    key: g.key,
    tabs: g.tabs.map((k) => tabs.find((x) => x.key === k)).filter((x): x is T => !!x),
  }));
  const extra = tabs.filter((x) => !known.has(x.key));
  if (extra.length > 0) out[out.length - 1].tabs.push(...extra);
  return out.filter((g) => g.tabs.length > 0);
}

/** Il gruppo che contiene la scheda. */
export function groupOf<T extends { key: string }>(groups: Gruppo<T>[], tab: string): Gruppo<T> | undefined {
  return groups.find((g) => g.tabs.some((x) => x.key === tab));
}
