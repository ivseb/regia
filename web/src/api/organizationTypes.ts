// Organizzazione e budget gerarchico (docs/budget-api.md). Solo tipi e chiamate:
// le pagine arrivano a parte. Gli importi sono centesimi nella valuta base.
export type OrgRole = "manager" | "finance_ref" | "member";
export type OrgKind = "company" | "division" | "department" | "team" | "program" | "supplier";

export type OrgUnitNode = {
  id: string;
  name: string;
  parent_id: string | null;
  kind: OrgKind;
  code: string | null;
  manager_id: string | null;
  manager_name: string | null;
  archived: boolean;
  /** Profondità nell'albero (0 = in cima); l'elenco è già in ordine di visita. */
  depth: number;
  /** Solo per i programmi: dopo questa data il programma si chiude. */
  expires_on: string | null;
  /** «Società › Divisione › Reparto». */
  path: string;
  members: number;
  children: number;
  /** Chi non ha incarichi sull'unità: niente, la sintesi pubblicata o tutto in lettura. */
  visibility: UnitVisibility;
  /** Ruolo di chi fa parte dell'unità (anche sulle sotto-unità); null = nessuno. */
  member_role_id: string | null;
  member_role_name: string | null;
};
export type UnitVisibility = "restricted" | "summary" | "open";
export type OrgUnitInput = {
  name?: string;
  parent_id?: string;
  kind?: OrgKind;
  /** Stringa vuota = toglie il codice. */
  code?: string;
  /** Stringa vuota = toglie il responsabile. */
  manager_id?: string;
  /** Solo per i programmi; stringa vuota = senza scadenza. */
  expires_on?: string;
  archived?: boolean;
  visibility?: UnitVisibility;
  /** Stringa vuota = nessun ruolo d'appartenenza. */
  member_role_id?: string;
};
/** Che cosa contiene un'unità, da leggere prima di archiviarla; budgets è vuoto per chi non legge i conti. */
export type UnitContents = {
  children: string[];
  open_work: number;
  budgets: { period: string; amount_cents: number }[];
};
export type OrgMember = { member_id: string; name: string; email: string; role: OrgRole };
export type OrgPerson = {
  member_id: string;
  name: string;
  email: string;
  units: { unit_id: string; name: string; path: string; role: OrgRole }[];
};
export type OrgImportRow = {
  line: number;
  action: "create" | "update" | "unchanged" | "error";
  code: string;
  name: string;
  parent: string;
  message?: string;
};
export type OrgImportReport = {
  sha256: string;
  rows: OrgImportRow[];
  create: number;
  update: number;
  unchanged: number;
  errors: number;
  applied: boolean;
};
