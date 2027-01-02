// I parametri devono essere validabili anche prima di caricare la pagina.
import { defaultStringifySearch } from "@tanstack/react-router";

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
  "security",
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

/** Un parametro di testo dell'indirizzo: solo una stringa non vuota, altrimenti assente. */
export const searchText = (v: unknown) => (typeof v === "string" && v ? v : undefined);

/** Un parametro sì/no dell'indirizzo: vale true se c'è («1», «true»), altrimenti è assente. */
export const searchFlag = (v: unknown) => (v === true || v === "1" || v === 1 || v === "true" ? true : undefined);

/**
 * La parte dell'indirizzo di una lista, scritta come la rilegge il router: una query che sembra un numero o un
 * testo tra virgolette («2024», «"data go"») va protetta, altrimenti chi apre il link ne trova un'altra.
 */
export const listSearchString = (s: ListSearch) => defaultStringifySearch(s);

/** Validazione comune dei parametri dell'indirizzo, per le rotte delle liste. */
export function validateListSearch(s: Record<string, unknown>): ListSearch {
  return {
    // Un numero scritto a mano nell'indirizzo (?q=2024) arriva già letto come numero.
    q: typeof s.q === "string" ? s.q : typeof s.q === "number" ? String(s.q) : undefined,
    sel: searchText(s.sel),
    v: searchText(s.v),
    g: searchText(s.g),
    view: s.view === "table" || s.view === "list" ? s.view : undefined,
  };
}
