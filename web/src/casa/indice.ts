// Indice «Configurazione» (replica/usabilita.md, proposta 7A): tutte le pagine di impostazioni,
// anche quelle sparse nelle pagine operative, organizzate per obiettivo. L'elenco serve alla
// pagina `/configurazione` e alla palette ⌘K (`configEntries`): una sola fonte.
import type { Me } from "../api";
import { tr, type Key } from "../i18n/core";
import { pathVisible } from "../modules";
import { managesAny, type ConfigArea } from "../responsabiliModel";

export type GoalKey =
  | "people"
  | "organization"
  | "types"
  | "processes"
  | "governance"
  | "finance"
  | "devsecops"
  | "compliance"
  | "integrations"
  | "language";

/** Gli obiettivi, nell'ordine in cui compaiono nell'indice. */
export const GOALS: GoalKey[] = [
  "people",
  "organization",
  "types",
  "processes",
  "governance",
  "finance",
  "devsecops",
  "compliance",
  "integrations",
  "language",
];

type Def = {
  id: string;
  goal: GoalKey;
  to: string;
  search?: Record<string, string>;
  /** Basta uno di questi permessi; vuoto = per tutti. Gli stessi della barra laterale. */
  perms?: string[];
  /** Oppure chi è responsabile (anche di un solo oggetto) di una di queste aree di configurazione. */
  areas?: ConfigArea[];
  /**
   * Permessi per modificare (basta uno), quando sono diversi da quelli per vedere: chi vede la voce
   * ma non li ha la trova marcata «sola lettura». Sono quelli che l'API chiede per scrivere
   * (requireAdmin, requireWrite, CanConfigure… in internal/modules). Assente = chi vede modifica.
   */
  editPerms?: string[];
  /** Sinonimi per la ricerca («chi approva», «obbligatorio», «legale»…), separati da spazi o virgole. */
  keywords?: Key;
  /** Destinazione diretta per queste ricerche esatte, separate da virgole. */
  aliases?: Key;
  /** Titolo e descrizione da un'altra area del catalogo (predefiniti: casa.indice.e.<id>.t e .d). */
  title?: Key;
  description?: Key;
};

const DEFS: Def[] = [
  {
    id: "people",
    goal: "people",
    to: "/configurazione/persone",
    perms: ["tenant.admin"],
    keywords: "casa.indice.e.people.k",
  },
  {
    id: "roles",
    goal: "people",
    to: "/configurazione/persone",
    search: { tab: "ruoli" },
    perms: ["tenant.admin"],
    aliases: "casa.indice.e.roles.alias",
  },
  {
    id: "groups",
    goal: "people",
    to: "/configurazione/persone",
    search: { tab: "gruppi" },
    perms: ["tenant.admin"],
    aliases: "casa.indice.e.groups.alias",
  },
  {
    id: "objectAccess",
    goal: "people",
    to: "/configurazione/persone",
    search: { tab: "oggetti" },
    perms: ["tenant.admin"],
    aliases: "casa.indice.e.objectAccess.alias",
  },
  {
    id: "responsabili",
    goal: "people",
    to: "/configurazione/persone",
    search: { tab: "responsabili" },
    perms: ["tenant.admin"],
    keywords: "casa.indice.e.responsabili.k",
  },
  { id: "audit", goal: "people", to: "/configurazione/audit", perms: ["tenant.admin", "audit.read"] },
  {
    id: "chiFaCosa",
    goal: "people",
    to: "/configurazione/persone",
    search: { tab: "compiti" },
    perms: ["tenant.admin"],
    keywords: "casa.indice.e.chiFaCosa.k",
    aliases: "casa.indice.e.chiFaCosa.alias",
  },
  // La conformità vede le campagne in sola lettura: l'esito diventa un'evidenza dei suoi controlli.
  {
    id: "accessReviews",
    goal: "people",
    to: "/configurazione/revisioni-accessi",
    perms: ["access.review", "audit.read", "grc.read", "grc.admin", "tenant.admin"],
    editPerms: ["access.review"],
  },
  { id: "org", goal: "organization", to: "/configurazione/organizzazione", perms: ["tenant.admin", "finance.write"] },
  {
    id: "calendari",
    goal: "organization",
    to: "/configurazione/calendari",
    perms: ["tenant.admin", "finance.write"],
    areas: ["organization"],
    keywords: "casa.indice.e.calendari.k",
  },
  {
    id: "criticita",
    goal: "organization",
    to: "/configurazione/applicazioni",
    perms: ["architecture.write", "tenant.admin"],
    keywords: "casa.indice.e.criticita.k",
  },
  { id: "modules", goal: "organization", to: "/configurazione/moduli", perms: ["tenant.admin"] },
  { id: "avvio", goal: "organization", to: "/configurazione/avvio", perms: ["tenant.admin"] },
  { id: "mappaProcessi", goal: "processes", to: "/mappa-processi" },
  { id: "coinvolgi", goal: "processes", to: "/configurazione/coinvolgi", perms: ["tenant.admin", "process.admin"] },
  { id: "prova", goal: "organization", to: "/configurazione/prova", perms: ["tenant.admin"] },
  {
    id: "spaces",
    goal: "organization",
    to: "/documenti",
    perms: ["element.read"],
    editPerms: ["element.write", "tenant.admin"],
  },
  // Modelli comuni a tutti gli spazi: anche per chi ha solo l'area «Documenti» (quinta ondata).
  {
    id: "docTemplates",
    goal: "organization",
    to: "/documenti/modelli-comuni",
    perms: ["tenant.admin"],
    areas: ["documents"],
    keywords: "casa.indice.e.docTemplates.k",
  },
  { id: "types", goal: "types", to: "/configurazione/tipi", perms: ["tenant.admin"] },
  {
    id: "fields",
    goal: "types",
    to: "/configurazione/campi",
    perms: ["fields.admin", "tenant.admin"],
    keywords: "casa.indice.e.fields.k",
  },
  {
    id: "processes",
    goal: "processes",
    to: "/processi",
    perms: ["process.admin"],
    areas: ["processes"],
    keywords: "casa.indice.e.processes.k",
  },
  {
    id: "avvisiOrg",
    goal: "processes",
    to: "/configurazione/avvisi",
    perms: ["process.admin"],
    areas: ["processes"],
    keywords: "casa.indice.e.avvisiOrg.k",
  },
  {
    id: "automations",
    goal: "processes",
    to: "/configurazione/automazioni",
    perms: ["process.admin"],
    areas: ["processes"],
    keywords: "casa.indice.e.automations.k",
  },
  {
    id: "reviews",
    goal: "processes",
    to: "/configurazione/valutazioni",
    perms: ["process.admin"],
    areas: ["reviews"],
    keywords: "casa.indice.e.reviews.k",
  },
  // Azioni pronte (docs/sviluppo/azioni-pronte.md): le stesse cose, in poche domande e con anteprima.
  {
    id: "azDomanda",
    goal: "processes",
    to: "/configurazione/azioni/domanda",
    perms: ["process.admin"],
    areas: ["reviews"],
    keywords: "casa.indice.e.azDomanda.k",
  },
  {
    id: "azCampo",
    goal: "processes",
    to: "/configurazione/azioni/campo",
    perms: ["process.admin"],
    areas: ["processes"],
    keywords: "casa.indice.e.azCampo.k",
  },
  {
    id: "azIndietro",
    goal: "processes",
    to: "/configurazione/azioni/indietro",
    perms: ["process.admin"],
    areas: ["processes"],
    keywords: "casa.indice.e.azIndietro.k",
  },
  {
    id: "azSla",
    goal: "devsecops",
    to: "/configurazione/azioni/sla",
    perms: ["devsecops.admin", "tenant.admin"],
    areas: ["devsecops"],
    keywords: "casa.indice.e.azSla.k",
  },
  {
    id: "azNorma",
    goal: "compliance",
    to: "/configurazione/azioni/norma",
    perms: ["grc.admin"],
    editPerms: ["grc.admin"],
    keywords: "casa.indice.e.azNorma.k",
  },
  // «Progetto» in sola lettura: come funziona un progetto qui, con «Modifica» verso le pagine che seguono.
  {
    id: "progetto",
    goal: "processes",
    to: "/configurazione/progetto",
    perms: ["element.read"],
    title: "config.progetto.indice.t",
    description: "config.progetto.indice.d",
    keywords: "config.progetto.indice.k",
  },
  { id: "projectsCfg", goal: "processes", to: "/configurazione/progetti", perms: ["tenant.admin"] },
  {
    id: "pianoDocumentale",
    goal: "processes",
    to: "/configurazione/piano-documentale",
    perms: ["tenant.admin"],
    title: "pianodoc.indice.plan.t",
    description: "pianodoc.indice.plan.d",
    keywords: "pianodoc.indice.plan.k",
  },
  {
    id: "modelliPiano",
    goal: "processes",
    to: "/configurazione/modelli-di-piano",
    perms: ["tenant.admin"],
    title: "pianodoc.indice.tpl.t",
    description: "pianodoc.indice.tpl.d",
    keywords: "pianodoc.indice.tpl.k",
  },
  { id: "progress", goal: "processes", to: "/configurazione/avanzamento", perms: ["portfolio.admin", "tenant.admin"] },
  {
    id: "portal",
    goal: "processes",
    to: "/configurazione/portale",
    perms: ["portfolio.admin", "tenant.admin"],
    areas: ["portal"],
  },
  {
    id: "chiApprova",
    goal: "processes",
    to: "/configurazione/chi-approva",
    perms: ["process.admin", "tenant.admin", "finance.write", "risk.admin", "devsecops.admin", "requirements.admin"],
    areas: ["approvals"],
    keywords: "casa.indice.e.chiApprova.k",
  },
  {
    id: "deroghe",
    goal: "processes",
    to: "/configurazione/deroghe",
    perms: ["tenant.admin", "process.admin", "devsecops.admin"],
    title: "deroghe.indice.classi.t",
    description: "deroghe.indice.classi.d",
    keywords: "deroghe.indice.classi.k",
  },
  {
    id: "scadenze",
    goal: "governance",
    to: "/scadenze",
    perms: ["element.read"],
    title: "deroghe.indice.scadenze.t",
    description: "deroghe.indice.scadenze.d",
    keywords: "deroghe.indice.scadenze.k",
  },
  {
    id: "bodies",
    goal: "governance",
    to: "/governance",
    perms: ["element.read"],
    editPerms: ["portfolio.admin"],
    keywords: "casa.indice.e.bodies.k",
  },
  {
    id: "scorecard",
    goal: "governance",
    to: "/cabina",
    search: { vista: "scorecard" },
    perms: ["element.read"],
    editPerms: ["portfolio.admin"],
    keywords: "casa.indice.e.scorecard.k",
  },
  {
    id: "finStructure",
    goal: "finance",
    to: "/finanza",
    search: { tab: "struttura" },
    perms: ["finance.read"],
    editPerms: ["finance.write"],
    keywords: "casa.indice.e.finStructure.k",
  },
  {
    id: "rates",
    goal: "finance",
    to: "/finanza",
    search: { tab: "tariffe" },
    perms: ["finance.read"],
    editPerms: ["finance.write"],
  },
  { id: "budget", goal: "finance", to: "/budget", perms: ["element.read"], editPerms: ["finance.write"] },
  { id: "dsoSettings", goal: "devsecops", to: "/configurazione/devsecops", perms: ["devsecops.admin", "tenant.admin"] },
  {
    id: "modelliStandard",
    goal: "governance",
    to: "/configurazione/change/modelli",
    perms: ["element.read"],
    editPerms: ["element.write"],
    title: "cab.indice.t",
    description: "cab.indice.d",
    keywords: "cab.indice.k",
  },
  {
    id: "indicatori",
    goal: "governance",
    to: "/configurazione/indicatori",
    perms: ["element.read"],
    editPerms: ["portfolio.admin", "tenant.admin"],
    title: "indicatori.cfg.indice.t",
    description: "indicatori.cfg.indice.d",
    keywords: "indicatori.cfg.indice.k",
  },
  {
    id: "collegamenti",
    goal: "devsecops",
    to: "/configurazione/collegamenti",
    perms: ["devsecops.admin", "tenant.admin"],
    title: "pannelli.col.titolo",
    description: "pannelli.col.indice.d",
    keywords: "pannelli.col.indice.k",
    aliases: "casa.indice.e.collegamenti.alias",
  },
  {
    id: "gate",
    goal: "devsecops",
    to: "/configurazione/gate",
    perms: ["devsecops.admin", "tenant.admin"],
    keywords: "casa.indice.e.gate.k",
  },
  {
    id: "vulns",
    goal: "devsecops",
    to: "/configurazione/vulnerabilita",
    perms: ["devsecops.admin", "tenant.admin"],
    keywords: "casa.indice.e.vulns.k",
  },
  // «Prepara le vulnerabilità»: la lista di controllo per applicazione (collegamento, scansioni, azioni, Renovate).
  {
    id: "prepara",
    goal: "devsecops",
    to: "/devsecops/vulnerabilita/prepara",
    perms: ["devsecops.admin", "tenant.admin"],
    title: "prepara.link",
    description: "prepara.indice.d",
    keywords: "prepara.indice.k",
  },
  {
    id: "policy",
    goal: "devsecops",
    to: "/configurazione/devsecops/politica",
    perms: ["devsecops.admin", "tenant.admin"],
  },
  {
    id: "fornitori",
    goal: "devsecops",
    to: "/configurazione/fornitori",
    perms: ["devsecops.admin", "tenant.admin"],
    title: "fornitori.indice.title",
    description: "fornitori.indice.description",
    keywords: "fornitori.indice.keywords",
  },
  {
    id: "dora",
    goal: "devsecops",
    to: "/devsecops/metriche",
    perms: ["element.read"],
    editPerms: ["devsecops.admin", "tenant.admin"],
  },
  {
    id: "rules",
    goal: "compliance",
    to: "/conformita",
    search: { tab: "regole" },
    perms: ["grc.read", "grc.admin"],
    editPerms: ["grc.admin"],
    keywords: "casa.indice.e.rules.k",
  },
  {
    id: "catalogs",
    goal: "compliance",
    to: "/conformita",
    search: { tab: "cataloghi" },
    perms: ["grc.read", "grc.admin"],
    editPerms: ["grc.admin"],
  },
  {
    id: "requirements",
    goal: "compliance",
    to: "/configurazione/requisiti",
    perms: ["requirements.admin"],
    areas: ["requirements"],
  },
  {
    id: "risks",
    goal: "compliance",
    to: "/rischi",
    search: { tab: "configurazione" },
    perms: ["element.read"],
    editPerms: ["risk.admin", "incident.manage"],
  },
  {
    id: "continuity",
    goal: "compliance",
    to: "/configurazione/continuita",
    perms: ["continuity.admin", "tenant.admin"],
  },
  { id: "testing", goal: "devsecops", to: "/configurazione/test", perms: ["testing.admin", "tenant.admin"] },
  {
    id: "sicurezzatest",
    goal: "devsecops",
    to: "/configurazione/sicurezza-test",
    perms: ["devsecops.admin", "tenant.admin"],
  },
  {
    id: "webhooks",
    goal: "integrations",
    to: "/configurazione/webhook",
    perms: ["tenant.admin"],
    keywords: "casa.indice.e.webhooks.k",
  },
  { id: "github", goal: "integrations", to: "/configurazione/integrazioni/github", perms: ["tenant.admin"] },
  { id: "gitlab", goal: "integrations", to: "/configurazione/integrazioni/gitlab", perms: ["tenant.admin"] },
  { id: "gitea", goal: "integrations", to: "/configurazione/integrazioni/gitea", perms: ["tenant.admin"] },
  { id: "servicenow", goal: "integrations", to: "/configurazione/integrazioni/servicenow", perms: ["tenant.admin"] },
  { id: "alm", goal: "integrations", to: "/configurazione/integrazioni/alm", perms: ["tenant.admin"] },
  { id: "sonar", goal: "integrations", to: "/configurazione/integrazioni/sonar", perms: ["tenant.admin"] },
  { id: "import", goal: "integrations", to: "/configurazione/import", perms: ["tenant.admin"] },
  { id: "ai", goal: "integrations", to: "/configurazione/ai", perms: ["tenant.admin"] },
  { id: "aiUsage", goal: "integrations", to: "/configurazione/ai/consumo", perms: ["tenant.admin"] },
  { id: "tokens", goal: "integrations", to: "/profilo" },
  { id: "look", goal: "language", to: "/profilo" },
  { id: "lang", goal: "language", to: "/profilo" },
];

export type ConfigEntry = {
  id: string;
  goal: GoalKey;
  goalTitle: string;
  title: string;
  description: string;
  to: string;
  search?: Record<string, string>;
  /** Sinonimi cercati da `searchEntries` (stringa vuota se la voce non ne ha). */
  keywords: string;
  aliases?: string[];
  /** La persona vede la pagina ma non può modificarla (le mancano gli `editPerms`). */
  readOnly: boolean;
};

/** Ha almeno uno dei permessi (vuoto = per tutti; «*» li concede tutti). Serve anche alle domande. */
export function hasAnyPerm(me: Me | undefined | null, ps?: string[]): boolean {
  const perms = me?.active_tenant?.permissions ?? [];
  return !ps || ps.length === 0 || perms.includes("*") || ps.some((p) => perms.includes(p));
}

export const goalTitle = (g: GoalKey): string => tr(`casa.indice.goal.${g}` as Key);
export const goalDescription = (g: GoalKey): string => tr(`casa.indice.goal.${g}.d` as Key);

/**
 * Le pagine di configurazione che la persona può aprire (permessi e moduli accesi), nella lingua
 * corrente e nell'ordine dell'indice. È anche l'elenco per la palette ⌘K.
 */
export function configEntries(me: Me | undefined | null): ConfigEntry[] {
  const allowed = (d: Def) => hasAnyPerm(me, d.perms) || (d.areas ?? []).some((a) => managesAny(me, a));
  return DEFS.filter((d) => allowed(d) && pathVisible(me, d.to)).map((d) => ({
    id: d.id,
    goal: d.goal,
    goalTitle: goalTitle(d.goal),
    title: tr(d.title ?? (`casa.indice.e.${d.id}.t` as Key)),
    description: tr(d.description ?? (`casa.indice.e.${d.id}.d` as Key)),
    to: d.to,
    search: d.search,
    keywords: d.keywords ? tr(d.keywords) : "",
    aliases: d.aliases
      ? tr(d.aliases)
          .split(",")
          .map((a) => norm(a.trim()))
      : undefined,
    readOnly: d.editPerms !== undefined && !hasAnyPerm(me, d.editPerms),
  }));
}

export const norm = (s: string) => s.normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase();

/**
 * Voci che corrispondono a tutte le parole cercate (accenti e maiuscole ignorati) in titolo,
 * descrizione, obiettivo e sinonimi.
 */
export function searchEntries(entries: ConfigEntry[], query: string): ConfigEntry[] {
  const words = norm(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) return entries;
  const phrase = words.join(" ");
  const direct = (e: ConfigEntry) => norm(e.title) === phrase || e.aliases?.includes(phrase);
  return entries
    .filter((e) => {
      const hay = norm(`${e.title} ${e.description} ${e.goalTitle} ${e.keywords} ${e.aliases?.join(" ") ?? ""}`);
      return words.every((w) => hay.includes(w));
    })
    .sort((a, b) => Number(!!direct(b)) - Number(!!direct(a)));
}

/** Il percorso della pagina come indirizzo (per i link fuori dal router, come la palette). */
export function entryHref(e: Pick<ConfigEntry, "to" | "search">): string {
  const q = e.search ? `?${new URLSearchParams(e.search).toString()}` : "";
  return `${e.to}${q}`;
}
