// I parametri devono essere validabili anche prima di caricare la pagina.
import { defaultStringifySearch } from "@tanstack/react-router";
import { validSort } from "./lib/sorting.ts";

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

/** Giorno in forma AAAA-MM-GG che esiste davvero; ogni altra cosa vale «non detto». */
export function validDay(v: unknown): string | undefined {
  if (typeof v !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(v)) return undefined;
  // Il 31 febbraio diventa il 3 marzo: un giorno vale solo se riletto è lo stesso.
  const day = new Date(v + "T00:00:00Z");
  return !Number.isNaN(day.getTime()) && day.toISOString().startsWith(v) ? v : undefined;
}

/** Una ricerca scritta a mano nell'indirizzo può sembrare un numero («2024») e il router la legge come tale. */
const words = (v: unknown) => (typeof v === "number" ? String(v) : searchText(v));

/** Un valore di un elenco chiuso, altrimenti assente: un indirizzo vecchio o scritto a mano non blocca la pagina. */
const oneOf = <T extends string>(v: unknown, values: readonly T[]) => values.find((x) => x === v);

/** Voci di una campagna di revisione degli accessi; decision «all» = anche quelle già decise. */
export type CampaignSearch = {
  q?: string;
  decision?: "pending" | "keep" | "revoke" | "all";
  /** L'esito dell'applicazione della decisione. */
  applied?: string;
  reviewer?: "none";
};
export const validateCampaignSearch = (s: Record<string, unknown>): CampaignSearch => ({
  q: words(s.q),
  decision: oneOf(s.decision, ["pending", "keep", "revoke", "all"]),
  applied: searchText(s.applied),
  reviewer: oneOf(s.reviewer, ["none"]),
});

/** Il numero di pagina scritto nell'indirizzo: la prima non si scrive. */
const pageNumber = (v: unknown) =>
  Number.isSafeInteger(Number(v)) && Number(v) > 1 && Number(v) < 1e7 ? Number(v) : undefined;

/** Conti di un'applicazione: senza stato, quelli attivi. */
export const ACCOUNT_SIGNALS = ["privileged", "suspended", "unmatched", "dormant", "requested"] as const;
export type AccountsSearch = {
  status?: "removed" | "all";
  q?: string;
  signal?: (typeof ACCOUNT_SIGNALS)[number];
  sort?: string;
  page?: number;
};
export const validateAccountsSearch = (s: Record<string, unknown>): AccountsSearch => ({
  status: oneOf(s.status, ["removed", "all"]),
  q: words(s.q),
  signal: oneOf(s.signal, ACCOUNT_SIGNALS),
  sort: validSort(s.sort, ["name", "last_login", "removed"]),
  page: pageNumber(s.page),
});

export type DeadlinesSearch = { kind?: string; status?: string; body?: string; within?: number };
export const validateDeadlinesSearch = (s: Record<string, unknown>): DeadlinesSearch => ({
  kind: searchText(s.kind),
  status: searchText(s.status),
  body: searchText(s.body),
  within: [30, 60, 90, 180].find((d) => d === Number(s.within)),
});

/** Registro di audit: gli stessi nomi dell'API; area ed entity_id arrivano anche da «Ultime modifiche qui». */
export type AuditSearch = {
  action?: string;
  area?: string;
  actor?: string;
  from?: string;
  to?: string;
  entity_type?: string;
  entity_id?: string;
};
export const validateAuditSearch = (s: Record<string, unknown>): AuditSearch => ({
  action: searchText(s.action),
  area: searchText(s.area),
  actor: searchText(s.actor),
  from: validDay(s.from),
  to: validDay(s.to),
  entity_type: searchText(s.entity_type),
  entity_id: searchText(s.entity_id),
});

/** Filtri di «Persone»: group vale «none» per chi non è in nessun gruppo. */
export type PeopleSearch = {
  q?: string;
  unit?: string;
  group?: string;
  status?: "active" | "invited" | "suspended";
  sort?: string;
};
export const validatePeopleSearch = (s: Record<string, unknown>): PeopleSearch => ({
  q: words(s.q),
  unit: searchText(s.unit),
  group: searchText(s.group),
  status: oneOf(s.status, ["active", "invited", "suspended"]),
  sort: validSort(s.sort, ["name", "unit", "last_login"]),
});

/** Le colonne per cui si ordinano gli elenchi di progetti, rischi e rilasci: le stesse che conosce il server. */
export const PROJECT_SORTS = ["title", "signal", "progress", "lead", "dates", "next", "late"] as const;
export const RISK_SORTS = ["key", "title", "inherent", "residual", "treatment", "phase", "owner"] as const;
export const RELEASE_SORTS = ["application", "status", "date", "manual"] as const;
export type ProjectsSearch = { sort?: string };
export const validateProjectsSearch = (s: Record<string, unknown>): ProjectsSearch => ({
  sort: validSort(s.sort, PROJECT_SORTS),
});
