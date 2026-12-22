import { tr } from "../i18n/core";
import { crumbs } from "../lib/crumbs";

// Le liste che usano la stessa barra di filtri, le stesse viste e la stessa tabella
// (piano, passo 16). La chiave `page` identifica le viste salvate.
export type ListConfig = {
  page: string;
  /** Percorso nel titolo della pagina. */
  path: string;
  title: string;
  /** Query di partenza (senza vista salvata). */
  baseQuery: string;
  /** Tipo principale, per l'ordine delle fasi nel raggruppamento. */
  typeKey: string;
  /** Modalità disponibili; la prima è la predefinita. */
  modes: ("list" | "table")[];
  defaultCols: string[];
  emptyText: string;
  /** Voce di menu a cui rimanda l'indirizzo della lista. */
  href: string;
};

const cols = ["key", "title", "state", "assignee", "updated"];

export const LISTS: Record<string, ListConfig> = {
  requests: {
    page: "requests",
    get path() {
      return crumbs("demand", "requests");
    },
    get title() {
      return tr("views.list.requests.title");
    },
    baseQuery: "tipo: business_request stato: aperta", // i18n-ok: sintassi della query (parole chiave italiane)
    typeKey: "business_request",
    modes: ["table", "list"],
    defaultCols: ["key", "title", "unit", "sponsor", "estimate", "deadline", "score", "stage", "assignee"],
    get emptyText() {
      return tr("views.list.requests.empty");
    },
    href: "/requests",
  },
  impacts: {
    page: "impacts",
    get path() {
      return crumbs("architecture", "impacts");
    },
    get title() {
      return tr("views.list.impacts.title");
    },
    baseQuery: "tipo: impact ordina per: aggiornata desc", // i18n-ok: sintassi della query (parole chiave italiane)
    typeKey: "impact",
    modes: ["table"],
    defaultCols: ["key", "title", "state", "assignee", "updated"],
    get emptyText() {
      return tr("views.list.impacts.empty");
    },
    href: "/lists/impacts",
  },
  applications: {
    page: "applications",
    get path() {
      return crumbs("architecture", "applications");
    },
    get title() {
      return tr("views.list.applications.title");
    },
    baseQuery: "tipo: application ordina per: titolo asc", // i18n-ok: sintassi della query (parole chiave italiane)
    // Codice, team owner e criticità al posto dell'assegnatario, sempre vuoto per le applicazioni.
    typeKey: "application",
    modes: ["table"],
    defaultCols: ["key", "title", "app_code", "app_team", "app_criticality", "state", "updated"],
    get emptyText() {
      return tr("views.list.applications.empty");
    },
    href: "/lists/applications",
  },
  assets: {
    page: "assets",
    get path() {
      return crumbs("architecture", "assets");
    },
    get title() {
      return tr("views.list.assets.title");
    },
    baseQuery: "tipo: logical_asset ordina per: titolo asc", // i18n-ok: sintassi della query (parole chiave italiane)
    typeKey: "logical_asset",
    modes: ["table"],
    defaultCols: ["key", "title", "state", "updated"],
    get emptyText() {
      return tr("views.list.assets.empty");
    },
    href: "/lists/assets",
  },
  risks: {
    page: "risks",
    get path() {
      return crumbs("governance", "risks");
    },
    get title() {
      return tr("views.list.risks.title");
    },
    baseQuery: "tipo: risk ordina per: aggiornata desc", // i18n-ok: sintassi della query (parole chiave italiane)
    typeKey: "risk",
    modes: ["table"],
    defaultCols: cols,
    get emptyText() {
      return tr("views.list.risks.empty");
    },
    href: "/lists/risks",
  },
  incidents: {
    page: "incidents",
    get path() {
      return crumbs("governance", "incidents");
    },
    get title() {
      return tr("views.list.incidents.title");
    },
    baseQuery: "tipo: incident ordina per: aggiornata desc", // i18n-ok: sintassi della query (parole chiave italiane)
    typeKey: "incident",
    modes: ["table"],
    defaultCols: cols,
    get emptyText() {
      return tr("views.list.incidents.empty");
    },
    href: "/lists/incidents",
  },
  controls: {
    page: "controls",
    get path() {
      return crumbs("governance", "compliance");
    },
    get title() {
      return tr("views.list.controls.title");
    },
    baseQuery: "tipo: control ordina per: chiave asc", // i18n-ok: sintassi della query (parole chiave italiane)
    typeKey: "control",
    modes: ["table"],
    defaultCols: cols,
    get emptyText() {
      return tr("views.list.controls.empty");
    },
    href: "/lists/controls",
  },
  documents: {
    page: "documents",
    get path() {
      return crumbs("governance", "documents");
    },
    get title() {
      return tr("views.list.documents.title");
    },
    baseQuery: "tipo: page ordina per: aggiornata desc", // i18n-ok: sintassi della query (parole chiave italiane)
    typeKey: "page",
    modes: ["table"],
    defaultCols: cols,
    get emptyText() {
      return tr("views.list.documents.empty");
    },
    href: "/lists/documents",
  },
  // Domande sul grafo: la query di una domanda, su qualsiasi tipo.
  // Si scrive anche a mano: senza AI la lista funziona uguale.
  questions: {
    page: "questions",
    get path() {
      return tr("ai.graph.path");
    },
    get title() {
      return tr("ai.graph.listTitle");
    },
    baseQuery: "ordina per: aggiornata desc", // i18n-ok: sintassi della query (parole chiave italiane)
    typeKey: "",
    modes: ["table"],
    defaultCols: ["key", "title", "state", "assignee", "updated"],
    get emptyText() {
      return tr("ai.graph.listEmpty");
    },
    href: "/lists/questions",
  },
};

/** Dove porta il nome di una pagina di viste (preferiti nel menu, palette). */
export function listHref(page: string): string {
  return LISTS[page]?.href ?? "/requests";
}
