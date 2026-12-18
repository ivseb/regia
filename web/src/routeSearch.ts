// I parametri devono essere validabili anche prima di caricare la pagina.
export const TAB_KEYS = [
  "summary",
  "overview",
  "activity",
  "details",
  "analysis",
  "assessments",
  "requirements",
  "plan",
  "wp",
  "milestone",
  "status",
  "approvals",
  "attachments",
  "production",
  "gate",
  "projects",
  "test",
  "documents",
  "traceability",
  "agenda",
  "finance",
] as const;
export type TabKey = (typeof TAB_KEYS)[number];

export type ListSearch = { q?: string; sel?: string; view?: "list" | "table"; v?: string; g?: string };

/** Validazione comune dei parametri dell'indirizzo, per le rotte delle liste. */
export function validateListSearch(s: Record<string, unknown>): ListSearch {
  const str = (x: unknown) => (typeof x === "string" && x ? x : undefined);
  return {
    q: typeof s.q === "string" ? s.q : undefined,
    sel: str(s.sel),
    v: str(s.v),
    g: str(s.g),
    view: s.view === "table" || s.view === "list" ? s.view : undefined,
  };
}
