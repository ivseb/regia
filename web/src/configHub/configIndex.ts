// Indice «Configurazione»: tutte le pagine di impostazioni,
// anche quelle sparse nelle pagine operative, organizzate per obiettivo. L'elenco serve alla
// pagina `/settings` e alla palette ⌘K (`configEntries`): una sola fonte. Gli elenchi di lavoro
// (scadenze, budget) non sono impostazioni: stanno a parte (`workEntries`) e si trovano solo cercando.
import type { Me } from "../api";
import { tr, type Key } from "../i18n/core";
import { anyModuleOn, pathVisible, type ModuleKey } from "../modules";
import { managesAll, managesAny, type ConfigArea } from "../pages/configuration/ownersModel";

export type GoalKey =
  | "organization"
  | "access"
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
  "organization",
  "access",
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
  /** Oppure chi è responsabile di una di queste aree per intero: a chi ha un solo oggetto la pagina non serve. */
  wholeAreas?: ConfigArea[];
  /** Oppure chi guida almeno un'unità (vi assegna gli incarichi delegabili). */
  unitManagers?: boolean;
  /**
   * Permessi per modificare (basta uno), quando sono diversi da quelli per vedere: chi vede la voce
   * ma non li ha la trova marcata «sola lettura». Sono quelli che l'API chiede per scrivere
   * (requireAdmin, requireWrite, CanConfigure… in internal/modules). Assente = chi vede modifica.
   */
  editPerms?: string[];
  /**
   * La pagina è aperta anche ad altri moduli, ma come impostazione serve solo se almeno uno di questi
   * è acceso: chi segue solo le proprie applicazioni non ha organi né indicatori da configurare.
   */
  modules?: ModuleKey[];
  /** Preferenza della persona o lavoro di tutti i giorni: da sola non fa di lei chi configura. */
  minor?: boolean;
  /** Sinonimi per la ricerca («chi approva», «obbligatorio», «legale»…), separati da spazi o virgole. */
  keywords?: Key;
  /** Destinazione diretta per queste ricerche esatte, separate da virgole. */
  aliases?: Key;
  /** Titolo e descrizione da un'altra area del catalogo (predefiniti: configHub.indice.e.<id>.t e .d). */
  title?: Key;
  description?: Key;
};

/** Chi può coinvolgere un team: la procedura scrive nei processi (canInvolve in internal/api/demand). */
export const INVOLVE_PERMS = ["tenant.admin", "process.admin"];

/** Moduli di chi lavora con organi, indicatori e modelli di change comuni. */
export const GOVERNED_MODULES: ModuleKey[] = ["demand", "projects", "grc"];

const DEFS: Def[] = [
  {
    id: "org",
    goal: "organization",
    to: "/settings/organization",
    perms: ["tenant.admin"],
    editPerms: ["tenant.admin"],
    areas: ["organization"],
    unitManagers: true,
  },
  {
    id: "people",
    goal: "organization",
    to: "/settings/people",
    perms: ["tenant.admin"],
    keywords: "configHub.indice.e.people.k",
  },
  {
    id: "groups",
    goal: "organization",
    to: "/settings/people",
    search: { tab: "groups" },
    perms: ["tenant.admin"],
    aliases: "configHub.indice.e.groups.alias",
  },
  {
    id: "chiFaCosa",
    goal: "organization",
    to: "/settings/people",
    search: { tab: "duties" },
    perms: ["tenant.admin"],
    keywords: "configHub.indice.e.chiFaCosa.k",
    aliases: "configHub.indice.e.chiFaCosa.alias",
  },
  {
    id: "roles",
    goal: "organization",
    to: "/settings/people",
    search: { tab: "roles" },
    perms: ["tenant.admin"],
    aliases: "configHub.indice.e.roles.alias",
  },
  {
    id: "responsabili",
    goal: "organization",
    to: "/settings/people",
    search: { tab: "owners" },
    perms: ["tenant.admin"],
    keywords: "configHub.indice.e.responsabili.k",
  },
  {
    id: "identity",
    goal: "access",
    to: "/settings/access",
    perms: ["tenant.admin"],
    keywords: "configHub.indice.e.identity.k",
  },
  {
    id: "signInSecurity",
    goal: "access",
    to: "/settings/access",
    search: { tab: "security" },
    perms: ["tenant.admin"],
    keywords: "configHub.indice.e.signInSecurity.k",
  },
  // La conformità vede le campagne in sola lettura: l'esito diventa un'evidenza dei suoi controlli.
  {
    id: "accessReviews",
    goal: "access",
    to: "/settings/access-reviews",
    perms: ["access.review", "audit.read", "grc.read", "grc.admin", "tenant.admin"],
    editPerms: ["access.review"],
  },
  { id: "audit", goal: "access", to: "/settings/audit", perms: ["tenant.admin", "audit.read"] },
  {
    id: "objectAccess",
    goal: "types",
    to: "/settings/element-roles",
    perms: ["tenant.admin"],
    aliases: "configHub.indice.e.objectAccess.alias",
  },
  {
    id: "workAreas",
    goal: "governance",
    to: "/settings/programs",
    perms: ["tenant.admin"],
    title: "programs.title",
    description: "programs.workSettings",
  },
  {
    id: "calendari",
    goal: "organization",
    to: "/settings/calendars",
    perms: ["tenant.admin"],
    areas: ["organization"],
    keywords: "configHub.indice.e.calendari.k",
  },
  {
    id: "criticita",
    goal: "organization",
    to: "/settings/applications",
    perms: ["architecture.write", "tenant.admin"],
    keywords: "configHub.indice.e.criticita.k",
  },
  { id: "modules", goal: "organization", to: "/settings/modules", perms: ["tenant.admin"] },
  {
    id: "discovery",
    goal: "organization",
    to: "/settings/discovery",
    perms: ["tenant.admin"],
    keywords: "configHub.indice.e.discovery.k",
  },
  { id: "avvio", goal: "organization", to: "/settings/setup", perms: ["tenant.admin"] },
  { id: "mappaProcessi", goal: "processes", to: "/process-map", editPerms: ["process.admin"] },
  { id: "coinvolgi", goal: "processes", to: "/settings/involve", perms: INVOLVE_PERMS },
  { id: "prova", goal: "organization", to: "/settings/sandbox", perms: ["tenant.admin"] },
  {
    id: "spaces",
    goal: "organization",
    to: "/documents",
    perms: ["element.read"],
    editPerms: ["element.write", "tenant.admin"],
    minor: true,
  },
  // Modelli comuni a tutti gli spazi: anche per chi ha solo l'area «Documenti».
  {
    id: "docTemplates",
    goal: "organization",
    to: "/documents/common-templates",
    perms: ["tenant.admin"],
    areas: ["documents"],
    keywords: "configHub.indice.e.docTemplates.k",
  },
  // La porta principale: percorso, dati e legami di ogni elemento. Le altre pagine restano per i casi particolari.
  {
    id: "elements",
    goal: "types",
    to: "/settings/elements",
    perms: ["process.admin", "tenant.admin"],
    areas: ["processes"],
    title: "elementPanel.home.title",
    description: "elementPanel.home.entry",
    keywords: "elementPanel.home.keywords",
  },
  { id: "types", goal: "types", to: "/settings/types", perms: ["tenant.admin"] },
  {
    id: "fields",
    goal: "types",
    to: "/settings/fields",
    perms: ["fields.admin", "tenant.admin"],
    keywords: "configHub.indice.e.fields.k",
  },
  {
    id: "processes",
    goal: "processes",
    to: "/processes",
    perms: ["process.admin"],
    areas: ["processes"],
    keywords: "configHub.indice.e.processes.k",
  },
  {
    id: "avvisiOrg",
    goal: "processes",
    to: "/settings/notices",
    perms: ["process.admin"],
    areas: ["processes"],
    keywords: "configHub.indice.e.avvisiOrg.k",
  },
  {
    id: "automations",
    goal: "processes",
    to: "/settings/automations",
    perms: ["process.admin"],
    areas: ["processes"],
    keywords: "configHub.indice.e.automations.k",
  },
  {
    id: "reviews",
    goal: "processes",
    to: "/settings/assessments",
    perms: ["process.admin"],
    areas: ["reviews"],
    keywords: "configHub.indice.e.reviews.k",
  },
  // Azioni pronte (docs/development/ready-actions.md): le stesse cose, in poche domande e con anteprima.
  {
    id: "azDomanda",
    goal: "processes",
    to: "/settings/actions/question",
    perms: ["process.admin"],
    areas: ["reviews"],
    keywords: "configHub.indice.e.azDomanda.k",
  },
  {
    id: "azCampo",
    goal: "processes",
    to: "/settings/actions/field",
    perms: ["process.admin"],
    areas: ["processes"],
    keywords: "configHub.indice.e.azCampo.k",
  },
  {
    id: "azIndietro",
    goal: "processes",
    to: "/settings/actions/back",
    perms: ["process.admin"],
    areas: ["processes"],
    keywords: "configHub.indice.e.azIndietro.k",
  },
  {
    id: "azSla",
    goal: "devsecops",
    to: "/settings/actions/sla",
    perms: ["devsecops.admin", "tenant.admin"],
    areas: ["devsecops"],
    keywords: "configHub.indice.e.azSla.k",
  },
  {
    id: "azNorma",
    goal: "compliance",
    to: "/settings/actions/regulation",
    perms: ["grc.admin"],
    editPerms: ["grc.admin"],
    keywords: "configHub.indice.e.azNorma.k",
  },
  // «Progetto» in sola lettura: come funziona un progetto qui, con «Modifica» verso le pagine che seguono.
  {
    id: "progetto",
    goal: "processes",
    to: "/settings/project",
    perms: ["element.read"],
    editPerms: ["tenant.admin", "process.admin"],
    title: "config.progetto.indice.t",
    description: "config.progetto.indice.d",
    keywords: "config.progetto.indice.k",
  },
  { id: "projectsCfg", goal: "processes", to: "/settings/projects", perms: ["tenant.admin"] },
  {
    id: "pianoDocumentale",
    goal: "processes",
    to: "/settings/document-plan",
    perms: ["tenant.admin"],
    title: "docplan.indice.plan.t",
    description: "docplan.indice.plan.d",
    keywords: "docplan.indice.plan.k",
  },
  {
    id: "modelliPiano",
    goal: "processes",
    to: "/settings/plan-templates",
    perms: ["tenant.admin"],
    title: "docplan.indice.tpl.t",
    description: "docplan.indice.tpl.d",
    keywords: "docplan.indice.tpl.k",
  },
  {
    id: "progress",
    goal: "processes",
    to: "/settings/progress",
    perms: ["portfolio.admin", "tenant.admin"],
    wholeAreas: ["portal"],
  },
  {
    id: "portal",
    goal: "processes",
    to: "/settings/portal",
    perms: ["portfolio.admin", "tenant.admin"],
    areas: ["portal"],
  },
  {
    id: "chiApprova",
    goal: "processes",
    to: "/settings/who-approves",
    perms: ["process.admin", "tenant.admin", "finance.write", "risk.admin", "devsecops.admin", "requirements.admin"],
    areas: ["approvals"],
    keywords: "configHub.indice.e.chiApprova.k",
  },
  {
    id: "deroghe",
    goal: "processes",
    to: "/settings/waivers",
    perms: ["tenant.admin", "process.admin", "devsecops.admin"],
    title: "waivers.indice.classes.t",
    description: "waivers.indice.classes.d",
    keywords: "waivers.indice.classes.k",
  },
  {
    id: "bodies",
    goal: "governance",
    to: "/governance",
    perms: ["element.read"],
    editPerms: ["portfolio.admin"],
    modules: GOVERNED_MODULES,
    keywords: "configHub.indice.e.bodies.k",
  },
  {
    id: "scorecard",
    goal: "governance",
    to: "/control-room",
    search: { view: "scorecard" },
    perms: ["element.read"],
    editPerms: ["portfolio.admin"],
    keywords: "configHub.indice.e.scorecard.k",
  },
  {
    id: "finStructure",
    goal: "finance",
    to: "/finance",
    search: { tab: "structure" },
    perms: ["finance.read"],
    editPerms: ["finance.write"],
    keywords: "configHub.indice.e.finStructure.k",
  },
  {
    id: "rates",
    goal: "finance",
    to: "/finance",
    search: { tab: "rates" },
    perms: ["finance.read"],
    editPerms: ["finance.write"],
    modules: ["timesheet"],
  },
  { id: "dsoSettings", goal: "devsecops", to: "/settings/devsecops", perms: ["devsecops.admin", "tenant.admin"] },
  {
    id: "modelliStandard",
    goal: "governance",
    to: "/settings/change/models",
    perms: ["element.read"],
    editPerms: ["element.write"],
    minor: true,
    modules: GOVERNED_MODULES,
    title: "cab.indice.t",
    description: "cab.indice.d",
    keywords: "cab.indice.k",
  },
  {
    id: "indicatori",
    goal: "governance",
    to: "/settings/indicators",
    perms: ["element.read"],
    editPerms: ["portfolio.admin", "tenant.admin"],
    modules: GOVERNED_MODULES,
    title: "indicators.cfg.indice.t",
    description: "indicators.cfg.indice.d",
    keywords: "indicators.cfg.indice.k",
  },
  {
    id: "collegamenti",
    goal: "devsecops",
    to: "/settings/links",
    perms: ["devsecops.admin", "tenant.admin"],
    title: "panels.col.titolo",
    description: "panels.col.indice.d",
    keywords: "panels.col.indice.k",
    aliases: "configHub.indice.e.collegamenti.alias",
  },
  {
    id: "gate",
    goal: "devsecops",
    to: "/settings/gate",
    perms: ["devsecops.admin", "tenant.admin"],
    keywords: "configHub.indice.e.gate.k",
  },
  {
    id: "vulns",
    goal: "devsecops",
    to: "/settings/vulnerabilities",
    perms: ["devsecops.admin", "tenant.admin"],
    keywords: "configHub.indice.e.vulns.k",
  },
  // «Prepara le vulnerabilità»: la lista di controllo per applicazione (collegamento, scansioni, azioni, Renovate).
  {
    id: "prepara",
    goal: "devsecops",
    to: "/devsecops/vulnerabilities/prepare",
    perms: ["devsecops.admin", "tenant.admin"],
    title: "prepare.link",
    description: "prepare.indice.d",
    keywords: "prepare.indice.k",
  },
  {
    id: "policy",
    goal: "devsecops",
    to: "/settings/devsecops/policy",
    perms: ["devsecops.admin", "tenant.admin"],
  },
  {
    id: "fornitori",
    goal: "devsecops",
    to: "/settings/suppliers",
    perms: ["devsecops.admin", "tenant.admin"],
    title: "suppliers.indice.title",
    description: "suppliers.indice.description",
    keywords: "suppliers.indice.keywords",
  },
  {
    id: "dora",
    goal: "devsecops",
    to: "/devsecops/metrics",
    perms: ["element.read"],
    editPerms: ["devsecops.admin", "tenant.admin"],
  },
  {
    id: "rules",
    goal: "compliance",
    to: "/compliance",
    search: { tab: "rules" },
    perms: ["grc.read", "grc.admin"],
    editPerms: ["grc.admin"],
    keywords: "configHub.indice.e.rules.k",
  },
  {
    id: "catalogs",
    goal: "compliance",
    to: "/compliance",
    search: { tab: "catalogs" },
    perms: ["grc.read", "grc.admin"],
    editPerms: ["grc.admin"],
  },
  {
    id: "requirements",
    goal: "compliance",
    to: "/settings/requirements",
    perms: ["requirements.admin"],
    areas: ["requirements"],
  },
  {
    id: "risks",
    goal: "compliance",
    to: "/risks",
    search: { tab: "settings" },
    perms: ["element.read"],
    editPerms: ["risk.admin", "incident.manage"],
  },
  {
    id: "continuity",
    goal: "compliance",
    to: "/settings/continuity",
    perms: ["continuity.admin", "tenant.admin"],
  },
  { id: "testing", goal: "devsecops", to: "/settings/test", perms: ["testing.admin", "tenant.admin"] },
  {
    id: "sicurezzatest",
    goal: "devsecops",
    to: "/settings/security-tests",
    perms: ["devsecops.admin", "tenant.admin"],
  },
  {
    id: "webhooks",
    goal: "integrations",
    to: "/settings/webhooks",
    perms: ["tenant.admin"],
    keywords: "configHub.indice.e.webhooks.k",
  },
  { id: "github", goal: "integrations", to: "/settings/integrations/github", perms: ["tenant.admin"] },
  { id: "gitlab", goal: "integrations", to: "/settings/integrations/gitlab", perms: ["tenant.admin"] },
  { id: "gitea", goal: "integrations", to: "/settings/integrations/gitea", perms: ["tenant.admin"] },
  { id: "servicenow", goal: "integrations", to: "/settings/integrations/servicenow", perms: ["tenant.admin"] },
  { id: "alm", goal: "integrations", to: "/settings/integrations/alm", perms: ["tenant.admin"] },
  { id: "sonar", goal: "integrations", to: "/settings/integrations/sonar", perms: ["tenant.admin"] },
  { id: "import", goal: "integrations", to: "/settings/import", perms: ["tenant.admin"] },
  { id: "ai", goal: "integrations", to: "/settings/ai", perms: ["tenant.admin"] },
  { id: "aiUsage", goal: "integrations", to: "/settings/ai/usage", perms: ["tenant.admin"] },
  { id: "tokens", goal: "integrations", to: "/profile", minor: true },
  { id: "look", goal: "language", to: "/profile", minor: true },
  { id: "lang", goal: "language", to: "/profile", minor: true },
];

/** Elenchi di lavoro che chi configura cerca ancora qui: fuori dall'indice, dentro la ricerca e la palette. */
const WORK_DEFS: Def[] = [
  {
    id: "scadenze",
    goal: "governance",
    to: "/deadlines",
    perms: ["element.read"],
    title: "waivers.indice.scadenze.t",
    description: "waivers.indice.scadenze.d",
    keywords: "waivers.indice.scadenze.k",
  },
  { id: "budget", goal: "finance", to: "/budget", perms: ["element.read"], editPerms: ["finance.write"] },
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
  /** La persona vede la pagina ma non può modificarla (le mancano gli `editPerms` e l'incarico sull'area). */
  readOnly: boolean;
  minor: boolean;
};

/**
 * Ha almeno uno dei permessi (vuoto = per tutti; «*» li concede tutti). Serve anche alle domande. Contano quelli
 * sull'organizzazione: chi modifica solo nella sua unità non cambia impostazioni che valgono per tutti.
 */
export function hasAnyPerm(me: Me | undefined | null, ps?: string[]): boolean {
  const t = me?.active_tenant;
  const perms = t?.org_permissions ?? t?.permissions ?? [];
  return !ps || ps.length === 0 || perms.includes("*") || ps.some((p) => perms.includes(p));
}

export const goalTitle = (g: GoalKey): string => tr(`configHub.indice.goal.${g}` as Key);
export const goalDescription = (g: GoalKey): string => tr(`configHub.indice.goal.${g}.d` as Key);

/**
 * Le pagine di configurazione che la persona può aprire (permessi e moduli accesi), nella lingua
 * corrente e nell'ordine dell'indice. È anche l'elenco per la palette ⌘K.
 */
export function configEntries(me: Me | undefined | null): ConfigEntry[] {
  return entriesOf(DEFS, me);
}

/**
 * L'indice che si sfoglia: solo ciò che la persona può cambiare. Le pagine che può leggere si trovano cercando; se non
 * gestisce niente restano fuori anche le preferenze, che stanno nel suo profilo.
 */
export function ownEntries(entries: ConfigEntry[]): ConfigEntry[] {
  const own = entries.filter((e) => !e.readOnly);
  return own.some((e) => !e.minor) ? own : [];
}

/** Gli elenchi di lavoro da aggiungere a una ricerca (mai all'indice che si sfoglia). */
export function workEntries(me: Me | undefined | null): ConfigEntry[] {
  return entriesOf(WORK_DEFS, me);
}

function entriesOf(defs: Def[], me: Me | undefined | null): ConfigEntry[] {
  const manages = (d: Def) =>
    (d.areas ?? []).some((a) => managesAny(me, a)) || (d.wholeAreas ?? []).some((a) => managesAll(me, a));
  const allowed = (d: Def) =>
    hasAnyPerm(me, d.perms) || manages(d) || (!!d.unitManagers && !!me?.active_tenant?.manages_units);
  const useful = (d: Def) => pathVisible(me, d.to) && (!d.modules || anyModuleOn(me, d.modules));
  return defs
    .filter((d) => allowed(d) && useful(d))
    .map((d) => ({
      id: d.id,
      goal: d.goal,
      goalTitle: goalTitle(d.goal),
      title: tr(d.title ?? (`configHub.indice.e.${d.id}.t` as Key)),
      description: tr(d.description ?? (`configHub.indice.e.${d.id}.d` as Key)),
      to: d.to,
      search: d.search,
      keywords: d.keywords ? tr(d.keywords) : "",
      aliases: d.aliases
        ? tr(d.aliases)
            .split(",")
            .map((a) => norm(a.trim()))
        : undefined,
      readOnly: d.editPerms !== undefined && !hasAnyPerm(me, d.editPerms) && !manages(d),
      minor: !!d.minor,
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
