// Voci della barra laterale: dai permessi, dai moduli accesi del tenant e dal profilo di menu
// (revisore) esce l'elenco delle sezioni. La palette ⌘K usa le stesse regole (modules.ts).
import type { Me } from "./api";
import { createsRequests, readsWholeOrg, writesWholeOrg } from "./lib/orgReach";
import { managesAny } from "./pages/configuration/ownersModel";
import { tr } from "./i18n/core";
import { moduleOn, pathVisible } from "./modules";
import { reads, seesRiskArea } from "./lib/reads";
import { LISTS } from "./views/lists";
import { newLabel } from "./api/typesApi";
import type { IconKey, UiModule } from "./components/moduleIcon";

/**
 * `hot`: il numero chiede un'azione (pillola piena nel colore del modulo). `also`: altri percorsi (e i
 * loro sottopercorsi) in cui la voce è attiva, per le voci che riuniscono più pagine (Portafoglio, Elenchi).
 */
export type NavItem = {
  to?: string;
  label: string;
  count?: number;
  countLabel?: string;
  match?: string;
  more?: boolean;
  soon?: boolean;
  hot?: boolean;
  also?: string[];
  /** La voce resta da sola nel menu snello, anche se la sua pagina fa parte di un gruppo («Comitati»). */
  solo?: boolean;
};
/** Ogni sezione ha un modulo (colore) e un'icona; senza icona quella del modulo. */
export type NavSection = { label: string; module: UiModule; icon?: IconKey; items: NavItem[] };

/** Numeri accanto alle voci (code di lavoro dell'utente). */
export type NavCounts = {
  /**
   * «Da fare»: tutto ciò che chiede un'azione (decisioni, valutazioni, verifiche, impatti, tempo, menzioni, e
   * richieste da far avanzare, progetti, test, sicurezza, scadenze normative,
   * auditor, controlli e prese visione): il totale di /todo/count.
   */
  todo?: number;
  todoMore?: boolean;
  /** Attività: avvisi non letti. */
  activity?: number;
  /** La persona ha una vista nella pagina iniziale, o può aggiungerne una. */
  home?: boolean;
  timePending?: number;
};

/** Nomi dei tipi (Configurazione → Tipi): le voci di menu che li citano li prendono da qui. */
export type NavNames = {
  plural: (key: string, fallback: string) => string;
  create: (key: string, fallback: string) => string;
};
const DEFAULT_NAMES: NavNames = { plural: (_k, f) => f, create: (_k, f) => newLabel(f) };

/**
 * Il menu per ruolo: una voce di lavoro (Board, Backlog, Il mio lavoro, Tempo, Test, DevSecOps) compare
 * solo a chi ci lavora davvero, cioè ha il permesso d'area o è membro di un team. `all`: la persona ha
 * chiesto «Mostra tutto il menu». `path`: la pagina aperta resta sempre nel menu, anche se la voce
 * altrimenti sparirebbe. L'amministratore e chi non passa da qui (navPages, palette) vedono tutto.
 */
export type MenuView = { team: boolean; all: boolean; path: string };

const DELIVERY_PAGES = ["/delivery/board", "/delivery/backlog", "/delivery/my-work"];

/** La persona lavora in quest'area? Nel dubbio sì: meglio una voce in più che una funzione irraggiungibile. */
function worksIn(to: string, perms: string[], team: boolean, c: NavCounts): boolean {
  if (perms.includes("*") || perms.includes("tenant.admin")) return true;
  const any = (...ps: string[]) => ps.some((p) => perms.includes(p));
  const write = any("element.write");
  if (DELIVERY_PAGES.includes(to)) return write || team;
  if (to === "/time" || to === "/time/report" || to === "/time/team")
    return write || team || any("finance.read", "portfolio.admin") || (c.timePending ?? 0) > 0;
  if (to === "/test") return write || perms.some((p) => p.startsWith("testing."));
  if (RILASCI_TABS.includes(to))
    return write || team || perms.some((p) => p.startsWith("devsecops.") || p.startsWith("release."));
  if (to === "/devsecops/vulnerabilities" && any("vuln.read")) return true;
  if (DEVSECOPS_TABS.includes(to) || PIPELINE_PAGES.includes(to) || to === "/devsecops/metrics")
    return write || perms.some((p) => p.startsWith("devsecops.") || p.startsWith("release."));
  return true;
}

/** Tutte le pagine del menu completo, sezione per sezione, con i permessi e i moduli accesi. */
function allSections(me: Me, c: NavCounts, names: NavNames, view?: MenuView): NavSection[] {
  const perms = me.active_tenant?.permissions ?? [];
  const has = (...ps: string[]) => perms.includes("*") || ps.some((p) => perms.includes(p));
  // Graduatoria, campagne e sedute contano tutta l'organizzazione: chi legge solo alcune unità non le apre.
  const readsAll = readsWholeOrg(me);
  // Creare progetti vuole la modifica sull'organizzazione; le richieste anche chi modifica in una sua
  // società, divisione o reparto (orgReach.ts).
  const writesAll = writesWholeOrg(me);
  const committees = !!me?.active_tenant?.committees || has("tenant.admin");

  const demand: NavItem[] = [
    { to: "/requests", label: names.plural("business_request", tr("shell.nav.requests")) },
    { to: "/dashboard", label: tr("shell.nav.dashboard") },
    { to: "/roadmap", label: tr("shell.nav.roadmap") },
    ...(readsAll
      ? [
          { to: "/control-room", label: tr("shell.menu.portfolio") },
          { to: "/campaigns", label: tr("campaign.title") },
          { to: "/portal/programs", label: tr("programs.title") },
        ]
      : []),
    // Chi siede in un organo (presidente, segretario o membro) trova le sedute come voce propria,
    // «Comitati», non come terza scheda del Portafoglio.
    // L'amministratore la vede sempre, anche senza sedere in un organo.
    ...(committees
      ? [{ to: "/governance", label: tr("shell.navTasks.committees"), solo: true, match: "/governance" }]
      : readsAll
        ? [{ to: "/governance", label: tr("shell.nav.governance") }]
        : []),
    // Budget e costi: solo per finanza e PMO.
    ...(has("finance.read") ? [{ to: "/finance", label: tr("shell.nav.finance") }] : []),
    // Budget gerarchico: l'albero dei budget; ciò che si vede lo decide il database.
    ...(has("element.read") ? [{ to: "/budget", label: tr("budget.nav.tree") }] : []),
    // Indicatori configurabili e monitoraggio per eccezione: misurano tutta l'organizzazione.
    ...(readsAll
      ? [
          { to: "/indicators", label: tr("indicators.nav") },
          { to: "/monitoring", label: tr("monitoring.nav") },
        ]
      : []),
    // Le code «Le mie approvazioni», «Le mie valutazioni» e «Da verificare» sono ora in «Da fare»: le pagine
    // restano raggiungibili dall'indirizzo e rimandano lì.
    // Chi non può scrivere (per esempio il revisore) non vede le voci che servono a creare o a registrare.
    ...(createsRequests(me) ? [{ to: "/requests/new", label: names.create("business_request", "Richiesta") }] : []),
    // Portale del richiedente (piano, passo 14): per vedere ciò che vedono i richiedenti.
    ...(has("portal.submit") || writesAll
      ? [
          {
            to: "/portal",
            label: tr("shell.nav.portal", {
              type: names.plural("business_request", tr("shell.nav.requests")).toLowerCase(),
            }),
          },
        ]
      : []),
  ];

  // Progetti: il piano del PM sopra le epiche.
  const projects: NavItem[] = has("element.read")
    ? [
        { to: "/projects", label: names.plural("project", tr("shell.nav.projects")) },
        ...(writesAll || has("projects.plan")
          ? [{ to: "/projects/new", label: names.create("project", "Progetto") }]
          : []),
      ]
    : [];

  // Work management.
  const delivery: NavItem[] = [
    { to: "/delivery/board", label: tr("shell.nav.board") },
    { to: "/delivery/backlog", label: tr("shell.nav.backlog") },
    { to: "/delivery/my-work", label: tr("shell.nav.mywork") },
    // Una sola voce: Timesheet, Report e Team sono schede dentro «Tempo» (pages/work/tempo-ui.tsx). Il report
    // conta le ore di tutti: chi legge solo alcune unità e non registra ore non ha la voce.
    ...(has("element.write") || readsAll
      ? [
          {
            to: has("element.write") ? "/time" : "/time/report",
            label: tr("shell.nav.time"),
            count: c.timePending,
            countLabel: tr("shell.nav.toApprove"),
            match: "/time",
            hot: true,
          },
        ]
      : []),
    // A timesheet spento i team restano raggiungibili: servono a board, piani e applicazioni.
    ...(readsAll && !moduleOn(me, "timesheet") ? [{ to: "/time/team", label: tr("work.tempoui.team") }] : []),
    // Gestione dei test (modulo «testing», spento di default): piano, cicli ed esecuzione.
    ...(readsAll ? [{ to: "/test", label: tr("testing.nav.menu") }] : []),
    // Rilasci: la pagina del release manager e di chi li segue sta in Delivery, non solo sotto DevSecOps;
    // il pulsante «Pianifica un rilascio» è visibile a tutti e dice chi lo concede. Con il calendario è una voce sola.
    // Rilasci e calendario dei change seguono le applicazioni di tutta l'organizzazione, non un'unità.
    ...(readsAll
      ? [
          { to: "/releases", label: tr("panels.rilasci") },
          { to: "/change/calendar", label: tr("calendar.nav") },
        ]
      : []),
  ];

  // L'ex sezione «Governance» è divisa per modulo: rischi e conformità, DevSecOps, documenti, architettura.
  // «Governance» resta il nome della pagina di demand («Vocabolario e lingua»).
  const readEl = has("element.read");
  const grc: NavItem[] = [
    // Spazio dell'auditor: per chi ha il permesso di audit.
    ...(has("grc.audit") ? [{ to: "/audit-space", label: tr("shell.nav.auditSpace") }] : []),
    // Lettura per modulo: la voce c'è per chi legge almeno uno dei tre registri o può segnalare.
    // Chi non legge i registri ma ha rischi o incidenti suoi (titolare, segnalatore) la tiene: lì trova i suoi.
    // I registri sono dell'organizzazione: chi legge solo alcune unità non li apre.
    ...(readsAll && (seesRiskArea(perms) || me.active_tenant?.own_risks)
      ? [{ to: "/risks", label: tr("shell.nav.risks") }]
      : []),
    // Conformità (piano, passo 20): con grc.read o grc.admin; senza, la voce non compare.
    ...(has("grc.read", "grc.admin") ? [{ to: "/compliance", label: tr("shell.nav.compliance") }] : []),
    // Vista DPO: con privacy.read o privacy.write.
    ...(has("privacy.read", "privacy.write") ? [{ to: "/privacy", label: tr("shell.nav.privacy") }] : []),
    // Scadenze di deroghe, eccezioni, piani di rimedio e test di sicurezza: scheda di Rischi e conformità
    // (la coda la filtra il database per chi guarda).
    ...(readsAll ? [{ to: "/deadlines", label: tr("waivers.nav.scadenze") }] : []),
    // Revisione degli accessi: il responsabile degli accessi ha la sua voce, non solo ⌘K. Conta il
    // permesso vero e proprio: l'amministratore ("*") la trova già nell'indice della Configurazione.
    ...(perms.includes("access.review")
      ? [
          {
            to: "/settings/access-reviews",
            label: tr("access.title"),
            match: "/settings/access-reviews",
          },
        ]
      : []),
    // Continuità operativa: per chi ne è responsabile sta anche qui, accanto a
    // rischi e conformità, non solo come nona scheda di Architettura. Conta il permesso vero e proprio, come
    // per la revisione degli accessi: l'amministratore ("*") la trova nella scheda e in ⌘K, e il suo menu
    // resta corto. Con il modulo spento la voce sparisce (pathVisible).
    ...(["continuity.write", "continuity.approve", "continuity.admin"].some((p) => perms.includes(p))
      ? [{ to: "/architecture/continuity", label: tr("continuity.tab"), match: "/architecture/continuity" }]
      : []),
  ];
  // DevSecOps segue applicazioni, pipeline e ambienti di tutta l'organizzazione, non il lavoro di un'unità.
  // Una voce per ogni domanda: com'è messa la sicurezza, che cosa c'è e da dove si raggiunge, che cosa correggere,
  // se le pipeline passano. Le pagine per servizio e per installazione restano sotto «Dettagli tecnici».
  const vulnerable = reads(perms, "vuln.read");
  // Il referente di un team vede le applicazioni del suo team anche senza leggerle tutte.
  const mine = vulnerable || !!me.active_tenant?.leads_team;
  const devsecops: NavItem[] = readsAll
    ? [
        ...(vulnerable ? [{ to: "/devsecops/posture", label: tr("posture.title"), also: ["/devsecops/reach"] }] : []),
        ...(mine
          ? [
              { to: "/devsecops/map", label: tr("fleet.map.title") },
              { to: "/devsecops/applications", label: tr("fleet.list.title"), match: "/devsecops/applications" },
            ]
          : []),
        { to: "/devsecops/pipeline", label: tr("oversight.pipeline") },
        ...(mine ? [{ to: "/devsecops/actions", label: tr("actions.title") }] : []),
        // Il censimento dei servizi esterni sta in Architettura; se quel modulo è spento serve comunque alla sicurezza.
        ...(moduleOn(me, "architecture") ? [] : [{ to: "/external-services", label: tr("externals.title") }]),
        { to: "/security/test", label: tr("security.nav.menu"), match: "/security/test" },
        { to: "/devsecops", label: tr("panels.toDecide") },
        { to: "/devsecops/dashboard", label: tr("panels.cruscotto") },
        { to: "/devsecops/development", label: tr("panels.sviluppo") },
        { to: "/devsecops/environments", label: tr("panels.ambienti") },
        ...(mine ? [{ to: "/devsecops/vulnerabilities", label: tr("panels.vulnerabilita") }] : []),
        { to: "/devsecops/metrics", label: tr("shell.nav.metrics") },
      ]
    : [];
  const documents: NavItem[] = [{ to: "/documents", label: tr("shell.nav.documents") }];
  const architecture: NavItem[] = [
    { to: "/architecture", label: tr("shell.nav.architecture") },
    ...(moduleOn(me, "architecture") ? [{ to: "/external-services", label: tr("externals.title") }] : []),
  ];

  // Elenchi con filtri visuali, viste salvate e raggruppamento (piano, passo 16).
  const lists: NavItem[] = readEl
    ? ["impacts", "applications", "assets", "risks", "incidents", "controls", "documents"].map((p) => ({
        to: LISTS[p].href,
        label: tr("shell.nav.list", { type: names.plural(LISTS[p].typeKey, LISTS[p].title).toLowerCase() }),
      }))
    : [];

  const isAdmin = has("tenant.admin");
  // DevSecOps: devsecops.admin o l'organizzazione.
  const dsoAdmin = has("devsecops.admin", "tenant.admin");
  const config: NavItem[] = [
    // Chi è responsabile di un processo, di un questionario, di un catalogo… (config_owners) trova
    // la voce anche senza il permesso d'area: la modifica è poi per oggetto (can_edit).
    ...(has("process.admin") || managesAny(me, "processes")
      ? [{ to: "/processes", label: tr("shell.nav.processes") }]
      : []),
    ...(has("process.admin") || managesAny(me, "reviews")
      ? [{ to: "/settings/assessments", label: tr("shell.nav.reviewCfg") }]
      : []),
    // Requisiti: requirements.admin (chi ha process.admin lo ha per implicazione).
    ...(has("requirements.admin") || managesAny(me, "requirements")
      ? [{ to: "/settings/requirements", label: tr("shell.nav.reqCfg") }]
      : []),
    // Chi approva: per chi è responsabile di un iter (gli altri la trovano dall'indice o dalla pagina del processo).
    ...(managesAny(me, "approvals") ? [{ to: "/settings/who-approves", label: tr("owners.chiApprova.title") }] : []),
    // Classi di deroga: chi amministra l'istanza, i processi o DevSecOps.
    ...(has("tenant.admin", "process.admin") || dsoAdmin
      ? [{ to: "/settings/waivers", label: tr("waivers.nav.classes") }]
      : []),
    // Modifiche da approvare (quattro occhi): chi gestisce una parte della configurazione o amministra.
    ...(isAdmin ||
    has("process.admin", "requirements.admin", "devsecops.admin", "risk.admin", "grc.admin", "finance.write") ||
    (me?.active_tenant?.config ?? []).length > 0
      ? [{ to: "/settings/proposals", label: tr("settings.quattroOcchi.title") }]
      : []),
    // Campi personalizzati: amministratore dei campi (fields.admin) o del tenant.
    ...(has("fields.admin", "tenant.admin") ? [{ to: "/settings/fields", label: tr("shell.nav.fields") }] : []),
    // Organizzazione: albero delle unità, persone con ruolo, import CSV (la visibilità dei budget lo segue).
    ...(has("tenant.admin", "finance.write") || me.active_tenant?.manages_units
      ? [{ to: "/settings/organization", label: tr("budget.nav.org") }]
      : []),
    // Calendari: giorni lavorativi, chiusure, santo patrono; anche per il responsabile dell'area Organizzazione.
    ...(has("tenant.admin", "finance.write") || managesAny(me, "organization")
      ? [{ to: "/settings/calendars", label: tr("calendars.nav") }]
      : []),
    // Continuità: categorie d'impatto, orizzonti e tipi di test (come nell'indice della Configurazione).
    ...(has("continuity.admin", "tenant.admin")
      ? [{ to: "/settings/continuity", label: tr("continuity.config.title") }]
      : []),
    // Progetti: modello predefinito, nascita dalla richiesta, ruoli del progetto (tenant.admin).
    ...(isAdmin ? [{ to: "/settings/projects", label: tr("shell.nav.projectsCfg") }] : []),
    ...(isAdmin ? [{ to: "/settings/document-plan", label: tr("docplan.nav.plan") }] : []),
    ...(isAdmin ? [{ to: "/settings/plan-templates", label: tr("docplan.nav.templates") }] : []),
    // Tipi di elemento: nomi, icone e colori per tenant (tenant.admin).
    ...(isAdmin ? [{ to: "/settings/types", label: tr("shell.nav.types") }] : []),
    ...(has("tenant.admin") ? [{ to: "/settings/programs", label: tr("programs.manage") }] : []),
    // Status report e portale: governo del portafoglio o amministratore.
    ...(has("portfolio.admin", "tenant.admin") ? [{ to: "/settings/progress", label: tr("shell.nav.progress") }] : []),
    ...(has("portfolio.admin", "tenant.admin") || managesAny(me, "portal")
      ? [{ to: "/settings/portal", label: tr("settings.portale.nav") }]
      : []),
    ...(dsoAdmin
      ? [
          { to: "/settings/devsecops", label: tr("shell.nav.devsecops") },
          { to: "/settings/links", label: tr("panels.col.titolo") },
          { to: "/settings/gate", label: tr("shell.nav.gate") },
          { to: "/settings/change/models", label: tr("cab.nav") },
          { to: "/settings/indicators", label: tr("indicators.nav") },
          { to: "/settings/vulnerabilities", label: tr("shell.nav.vulnCfg") },
          { to: "/settings/devsecops/policy", label: tr("shell.nav.policy") },
          // Fornitori delegati: applicazioni affidate con una data di fine (pages/suppliers/Management.tsx).
          { to: "/settings/suppliers", label: tr("suppliers.nav") },
        ]
      : []),
    // Persone e accessi, moduli e webhook (tenant.admin), Registro di audit (audit.read): piano, passo 15.
    ...(isAdmin
      ? [
          { to: "/settings/setup", label: tr("settings.avvio.nav") },
          { to: "/settings/sandbox", label: tr("settings.prova.nav") },
          { to: "/settings/people", label: tr("shell.nav.people") },
          { to: "/settings/access", label: tr("organization.access.title") },
          { to: "/settings/element-roles", label: tr("organization.objects.title") },
          { to: "/settings/modules", label: tr("shell.nav.modules") },
          { to: "/settings/webhooks", label: tr("shell.nav.webhook") },
        ]
      : []),
    ...(has("tenant.admin", "audit.read") ? [{ to: "/settings/audit", label: tr("shell.nav.audit") }] : []),
    // Import di progetti da Jira, YouTrack e CSV, connettori GitHub, GitLab, Gitea, ServiceNow e ALM (tenant.admin).
    ...(isAdmin
      ? [
          { to: "/settings/import", label: tr("shell.nav.import") },
          { to: "/settings/integrations/github", label: tr("shell.nav.github") },
          { to: "/settings/integrations/gitlab", label: tr("shell.nav.gitlab") },
          { to: "/settings/integrations/gitea", label: tr("shell.nav.gitea") },
          { to: "/settings/integrations/servicenow", label: tr("shell.nav.servicenow") },
          { to: "/settings/integrations/alm", label: tr("shell.nav.alm") },
          { to: "/settings/integrations/sonar", label: tr("shell.nav.sonar") },
          { to: "/settings/test", label: tr("testing.config.nav") },
          { to: "/settings/security-tests", label: tr("security.config.nav") },
          { to: "/settings/ai", label: tr("ai.nav.settings") },
          { to: "/settings/ai/usage", label: tr("ai.nav.usage") },
        ]
      : []),
  ];

  // Indice per obiettivo: la casa unica delle impostazioni (compare solo a chi ne ha almeno una).
  if (config.length > 0) config.unshift({ to: "/settings", label: tr("configHub.nav.config") });
  // Menu personale: la pagina iniziale, «Da fare», le Attività (gli avvisi) e i propri grafici.
  const personal: NavItem[] = [
    ...(me.active_tenant?.discovery ? [{ to: "/discovery", label: tr("discovery.name") }] : []),
    ...(c.home ? [{ to: "/home", label: tr("home.nav") }] : []),
    { to: "/todo", label: tr("todo.nav.todo"), count: c.todo, more: c.todoMore, hot: true },
    { to: "/notifications", label: tr("todo.nav.activity"), count: c.activity },
    ...(c.home ? [{ to: "/charts", label: tr("charts.mine"), match: "/charts" }] : []),
    // Il referente di un team trova qui che cosa gli chiede la sicurezza e che cosa scade.
    ...(me.active_tenant?.leads_team ? [{ to: "/my-applications", label: tr("posture.m.title") }] : []),
  ];

  const sections: NavSection[] = [
    { label: tr("todo.nav.section"), module: "budget", icon: "star", items: personal },
    { label: tr("shell.nav.section.demand"), module: "demand", items: demand },
    { label: tr("shell.nav.section.projects"), module: "work", icon: "list", items: projects },
    { label: tr("shell.nav.section.delivery"), module: "work", items: delivery },
    { label: tr("shell.colors.section.grc"), module: "grc", items: grc },
    // Quando la prima voce ha il nome della sezione, la testata stessa è il collegamento (shell.tsx).
    { label: tr("shell.nav.devsecops"), module: "devsecops", items: devsecops },
    { label: tr("shell.nav.documents"), module: "knowledge", items: documents },
    { label: tr("shell.nav.architecture"), module: "arch", items: architecture },
    { label: tr("shell.nav.section.lists"), module: "platform", icon: "list", items: lists },
    { label: tr("shell.nav.section.config"), module: "platform", icon: "settings", items: config },
  ];
  // Un modulo spento o fuori dal profilo di menu non lascia voci; le sezioni vuote spariscono.
  // Con una vista per ruolo, le voci di lavoro che la persona non usa escono (salvo la pagina aperta).
  const shown = (it: NavItem) => {
    if (!view || view.all || !it.to) return true;
    // Il revisore ha già un menu ridotto ai moduli di controllo, in sola lettura: non si taglia ancora.
    if (me.active_tenant?.menu_profile === "auditor") return true;
    return worksIn(it.to, perms, view.team, c) || under(view.path, it.match ?? it.to);
  };
  return sections
    .map((s) => ({ ...s, items: s.items.filter((it) => (!it.to || pathVisible(me, it.to)) && shown(it)) }))
    .filter((s) => s.items.length > 0);
}

// ---------------------------------------------------------------------------------------------
// Menu snello: le pagine restano tutte (allSections, navPages), il menu ne mostra una ventina.
// Le azioni («Nuova richiesta», «Nuovo progetto», il portale) stanno nelle testate delle pagine e
// in ⌘K; le pagine sorelle diventano una voce sola con le schede; Elenchi e Configurazione sono indici.

const under = (path: string, base: string) => path === base || path.startsWith(base + "/");

/** Pagine che escono dal menu: si raggiungono dalle testate delle pagine e da ⌘K. */
const MENU_OUT = new Set(["/requests/new", "/portal", "/projects/new", "/devsecops/metrics"]);
const PORTFOLIO = ["/control-room", "/campaigns", "/portal/programs", "/governance"];
const FINANCE = ["/finance", "/budget"];
const CONFIG = ["/settings", "/processes"];
/** I pannelli per servizio, ambiente e segnalazione: una voce sola, «Dettagli tecnici», con le schede (portfolio-ui.tsx). */
export const DEVSECOPS_TABS = [
  "/devsecops",
  "/devsecops/dashboard",
  "/devsecops/development",
  "/devsecops/environments",
  "/devsecops/vulnerabilities",
];
const PIPELINE_PAGES = ["/devsecops/pipeline", "/security/test"];
/** Rilasci e il loro calendario: una voce di Delivery con due schede. */
export const RILASCI_TABS = ["/releases", "/change/calendar"];
export const GRC_TABS = ["/risks", "/compliance", "/privacy", "/audit-space", "/deadlines"];
/** Il cruscotto con il monitoraggio per eccezione e gli indicatori: una voce sola con le schede. */
export const DASHBOARD_TABS = ["/dashboard", "/monitoring", "/indicators"];

/**
 * Un gruppo di pagine che nel menu diventa una voce sola. `make` riceve le pagine raggiungibili del
 * gruppo e restituisce le voci da mostrare: con una sola pagina resta la sua voce (il revisore, che vede
 * solo «Governance» o solo «Registro di audit», non riceve un indice fuori dal suo profilo).
 */
type Group = { of: (to: string) => boolean; make: (members: NavItem[], perms: string[]) => NavItem[] };
const single = (m: NavItem[], hub: () => NavItem): NavItem[] => (m.length === 1 ? m : [hub()]);
/** La prima pagina del gruppo nell'ordine delle schede (la voce porta lì). */
const firstOf = (m: NavItem[], order: string[]) => order.find((to) => m.some((x) => x.to === to)) ?? m[0].to;

/**
 * Dove porta «Rischi e conformità»: alla scheda del lavoro di chi apre. L'auditor
 * al suo spazio, il risk manager (e l'amministratore) ai rischi, il compliance officer alla conformità,
 * il DPO alla privacy; prima la voce apriva i rischi a tutti, anche a chi non li gestisce.
 */
export function grcOrder(perms: string[]): string[] {
  const own = (p: string) => perms.includes(p);
  const first = own("grc.audit")
    ? "/audit-space"
    : own("*") || own("risk.admin")
      ? "/risks"
      : own("grc.admin") || own("grc.read")
        ? "/compliance"
        : own("privacy.write") || own("privacy.read")
          ? "/privacy"
          : "/risks";
  return [first, ...GRC_TABS.filter((x) => x !== first)];
}

const GROUPS: Group[] = [
  // Con «Comitati» da sola (voce solo) il Portafoglio resta attivo solo sulle sue schede.
  {
    of: (to) => PORTFOLIO.includes(to),
    make: (m) => single(m, () => ({ to: m[0].to, label: tr("shell.menu.portfolio"), also: m.map((x) => x.to!) })),
  },
  {
    of: (to) => DASHBOARD_TABS.includes(to),
    make: (m) =>
      single(m, () => ({ to: firstOf(m, DASHBOARD_TABS), label: tr("shell.nav.dashboard"), also: DASHBOARD_TABS })),
  },
  // Due nomi per due pagine: chi ha la finanza apre «Finanza», che ha il budget come scheda; chi vede solo l'albero
  // dei budget apre «Budget». Un nome solo portava a due pagine diverse secondo il ruolo.
  { of: (to) => FINANCE.includes(to), make: (m) => [{ to: m[0].to, label: m[0].label, also: FINANCE }] },
  // I pannelli per servizio sono schede di «Dettagli tecnici»; i Rilasci stanno in Delivery.
  {
    of: (to) => DEVSECOPS_TABS.includes(to),
    make: (m) =>
      single(m, () => ({
        to: firstOf(m, DEVSECOPS_TABS),
        label: tr("fleet.nav.details"),
        // «/devsecops» da sola: è l'inizio dell'indirizzo anche delle altre voci.
        also: [...DEVSECOPS_TABS.filter((x) => x !== "/devsecops"), "/devsecops/metrics", "/devsecops/gate"],
      })),
  },
  {
    of: (to) => RILASCI_TABS.includes(to),
    make: (m) =>
      single(m, () => ({ to: firstOf(m, RILASCI_TABS), label: tr("shell.nav.rilasci"), also: RILASCI_TABS })),
  },
  // Rischi e conformità: le schede sono le pagine che i permessi lasciano (grc.audit, grc.read, privacy.read).
  {
    of: (to) => GRC_TABS.includes(to),
    make: (m, perms) =>
      single(m, () => ({ to: firstOf(m, grcOrder(perms)), label: tr("shell.colors.section.grc"), also: GRC_TABS })),
  },
  {
    of: (to) => to.startsWith("/lists/"),
    make: () => [{ to: "/lists", label: tr("shell.nav.section.lists"), also: ["/lists"] }],
  },
  // L'indice /settings c'è solo se il profilo di menu lo mostra; senza, le voci restano com'erano.
  {
    of: (to) => CONFIG.some((b) => under(to, b)),
    make: (m) =>
      m.some((x) => x.to === "/settings")
        ? [{ to: "/settings", label: tr("shell.nav.section.config"), also: CONFIG }]
        : m,
  },
];

/** Una sezione del menu snello: le azioni escono, ogni gruppo prende il posto del suo primo membro. */
function compact(items: NavItem[], perms: string[]): NavItem[] {
  const out: NavItem[] = [];
  const done = new Set<Group>();
  const grouped = (x: NavItem, g: Group) => !!x.to && !x.solo && g.of(x.to);
  for (const it of items) {
    if (!it.to) {
      out.push(it);
      continue;
    }
    if (MENU_OUT.has(it.to)) continue;
    const g = GROUPS.find((x) => grouped(it, x));
    if (!g) {
      out.push(it);
      continue;
    }
    if (done.has(g)) continue;
    done.add(g);
    out.push(
      ...g.make(
        items.filter((x) => grouped(x, g)),
        perms,
      ),
    );
  }
  return out;
}

/** Le sezioni della barra laterale; con `view` il menu segue il ruolo della persona. */
export function buildNav(me: Me, c: NavCounts, names: NavNames = DEFAULT_NAMES, view?: MenuView): NavSection[] {
  const perms = me?.active_tenant?.permissions ?? [];
  return allSections(me, c, names, view)
    .map((s) => ({ ...s, items: compact(s.items, perms) }))
    .filter((s) => s.items.length > 0);
}

/** Il menu per ruolo nasconde qualcosa a questa persona? (Per la riga «Mostra tutto il menu».) */
export function menuTrimmed(me: Me, c: NavCounts, names: NavNames, view: Pick<MenuView, "team" | "path">): boolean {
  const count = (all: boolean) => allSections(me, c, names, { ...view, all }).reduce((n, s) => n + s.items.length, 0);
  return count(false) < count(true);
}

/**
 * Tutte le pagine raggiungibili dal menu, anche quelle dentro un indice o una scheda: servono a
 * «g» + lettera e all'elenco di «?» (`allowed` in shell.tsx), a ⌘K e al titolo della scheda del browser.
 */
export function navPages(me: Me, c: NavCounts = {}, names: NavNames = DEFAULT_NAMES): NavItem[] {
  const items = allSections(me, c, names).flatMap((s) => s.items);
  if (items.some((it) => it.to?.startsWith("/lists/")))
    items.push({ to: "/lists", label: tr("shell.nav.section.lists") });
  return items;
}

/** La voce è attiva sul percorso: la pagina stessa, i sottopercorsi dove previsto, le pagine riunite. */
export function navItemActive(it: NavItem, path: string, prefix: ReadonlySet<string> = new Set()): boolean {
  if (!it.to) return false;
  if (it.also?.some((b) => under(path, b))) return true;
  if (it.match) return under(path, it.match);
  if (prefix.has(it.to)) return under(path, it.to);
  return path === it.to;
}

/** Chiave stabile di una sezione (per ricordare quali sono chiuse): modulo e icona la distinguono. */
export const sectionKey = (s: NavSection) => (s.icon ? `${s.module}-${s.icon}` : s.module);

/**
 * Aree del menu che riguardano chi guarda: partono aperte, le altre chiuse (si aprono con un clic e la scelta si
 * ricorda per persona). Le chiavi sono quelle di `sectionKey`, i profili quelli di «Chi sei per Regia» (roles.go).
 * «Personale», «Elenchi» e «Configurazione» riguardano tutti; un'area che non compare qui resta aperta.
 */
const AREA_PROFILES: Record<string, readonly string[]> = {
  demand: ["demand_manager", "decider", "project_manager", "finance", "committee", "requester"],
  "work-list": ["project_manager", "decider", "finance", "architect"],
  work: ["team", "tester", "release", "project_manager"],
  grc: ["risk", "compliance", "dpo", "auditor", "continuity", "incident", "assurance"],
  devsecops: ["security", "release"],
  knowledge: ["knowledge"],
  arch: ["architect", "continuity"],
  // «Configurazione» non c'è: per l'amministratore è un collegamento unico, per gli altri contiene solo le pagine
  // dei loro permessi (Revisione degli accessi), che quindi li riguardano.
};

/**
 * Permessi specifici (non l'«*» dell'amministratore) che portano una voce propria in un'area anche senza il profilo:
 * il responsabile degli accessi trova «Revisione degli accessi» in Rischi e conformità, e l'area resta aperta.
 */
const AREA_PERMS: Record<string, readonly string[]> = {
  grc: ["access.review", "continuity.write", "continuity.approve", "continuity.admin", "grc.audit"],
};

/** L'area parte aperta per questi profili e permessi? Senza profili (ancora da caricare) tutto resta aperto. */
export function areaForProfiles(
  key: string,
  profiles: readonly string[] | undefined,
  perms: readonly string[] = [],
): boolean {
  const want = AREA_PROFILES[key];
  // Il revisore ha già un menu ridotto ai moduli di controllo, che legge tutti: non si chiude niente.
  if (!want || !profiles || profiles.includes("auditor")) return true;
  return want.some((p) => profiles.includes(p)) || (AREA_PERMS[key] ?? []).some((p) => perms.includes(p));
}
