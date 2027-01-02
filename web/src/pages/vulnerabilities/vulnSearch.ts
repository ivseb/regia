// L'indirizzo di «Vulnerabilità»: la vista aperta e i filtri, così si condividono e si ritrovano con «indietro».
import { searchFlag, searchText } from "../../routeSearch.ts";

export type Vista = "list" | "cve" | "fixes" | "exceptions" | "campaigns" | "operations";
const VISTE: Vista[] = ["list", "cve", "fixes", "exceptions", "operations", "campaigns"];

const SEVERITIES = ["critical", "high", "medium", "low"];
// Stati e ordinamenti di ogni vista; quello di partenza non si scrive.
const STAGES: Partial<Record<Vista, string[]>> = { list: ["exception", "closed"], cve: ["untriaged", "all"] };
const SORTS: Partial<Record<Vista, string[]>> = {
  list: ["severity", "age", "application"],
  cve: ["applications", "age", "epss"],
};
type Source = "internal" | "third_party";

export type VulnSearch = {
  view?: Vista;
  /** Testo cercato. */
  q?: string;
  /** L'applicazione: la chiave negli interventi, l'id nelle viste di dettaglio (il server accetta entrambi). */
  app?: string;
  /** Negli interventi: anche le medie e le basse. */
  all?: boolean;
  /** Negli interventi: il riquadro dell'esposizione aperto su ciò che è da gestire, e solo per le mie applicazioni. */
  exposure?: "open";
  mine?: boolean;
  /** Negli interventi: solo ciò che nessuno ha in carico, come lo conta «Da fare». */
  unowned?: boolean;
  /** Il tipo di problema. */
  category?: string;
  /** Le gravità scelte, separate da virgola. */
  severity?: string;
  stage?: string;
  sort?: string;
  /** L'origine scelta; «all» = tutte. */
  source?: Source | "all";
  /** La CVE, la correzione (FX-n), l'azione chiesta (OP-n) e la campagna (CMP-n) aperte. */
  cve?: string;
  fx?: string;
  op?: string;
  cmp?: string;
};

const severities = (v: unknown) =>
  SEVERITIES.filter((s) => typeof v === "string" && v.split(",").includes(s)).join(",") || undefined;

/** Toglie le voci assenti: l'indirizzo resta corto e due ricerche uguali sono lo stesso oggetto. */
const present = <T extends object>(o: T): T =>
  Object.fromEntries(Object.entries(o).filter(([, v]) => v !== undefined)) as T;

export function validateVulnSearch(s: Record<string, unknown>): VulnSearch {
  // Una CVE o un anno scritti a mano possono arrivare letti come numero.
  const q = typeof s.q === "number" ? String(s.q) : searchText(s.q);
  const view = VISTE.find((v) => v === s.view) ?? (q ? "list" : undefined);
  const app = searchText(s.app);
  const category = searchText(s.category);
  if (!view) {
    const exposure = s.exposure === "open" ? s.exposure : undefined;
    return present({
      app,
      all: searchFlag(s.all),
      exposure,
      mine: exposure && searchFlag(s.mine),
      unowned: searchFlag(s.unowned),
      category,
    });
  }
  return present({
    view,
    q,
    app,
    category: view === "list" ? category : undefined,
    severity: severities(s.severity),
    stage: STAGES[view]?.find((x) => x === s.stage),
    sort: SORTS[view]?.find((x) => x === s.sort),
    source: (["internal", "third_party", "all"] as const).find((x) => x === s.source),
    cve: view === "cve" ? searchText(s.cve) : undefined,
    fx: view === "fixes" ? searchText(s.fx) : undefined,
    op: view === "operations" ? searchText(s.op) : undefined,
    cmp: view === "campaigns" ? searchText(s.cmp) : undefined,
  });
}

/**
 * L'origine guardata. Chi arriva da un link su un'applicazione o una CVE precisa vede tutte le origini: con quella
 * ricordata l'elenco potrebbe essere vuoto. Chi sceglie in pagina trova l'origine scritta nell'indirizzo.
 */
export function sourceOf(s: VulnSearch, remembered: "" | Source): "" | Source {
  if (s.source) return s.source === "all" ? "" : s.source;
  return s.q || s.app ? "" : remembered;
}

/** Un filtro cambiato in pagina: gli altri restano, e l'origine guardata si fissa perché non cambi da sé. */
export const withFilter = (s: VulnSearch, change: Partial<VulnSearch>, source: "" | Source): VulnSearch =>
  validateVulnSearch({ ...s, view: s.view ?? "list", source: source || "all", ...change });

/** «Azzera i filtri»: l'origine e la vista restano quelle che si stavano guardando. */
export const withoutFilters = (s: VulnSearch, source: "" | Source): VulnSearch =>
  withFilter(s, { q: undefined, app: undefined, category: undefined, severity: undefined }, source);

/** Il passaggio a un'altra vista porta con sé i filtri comuni; stato e ordinamento sono propri di ognuna. */
export const openView = (s: VulnSearch, view: Vista, open = ""): VulnSearch =>
  validateVulnSearch({
    ...s,
    ...(s.view === view ? {} : { stage: undefined, sort: undefined }),
    view,
    cve: open,
    fx: open,
    op: open,
    cmp: open,
  });
