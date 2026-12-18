import { withTexts } from "./i18n/core";
import { validDay } from "./badSearch";
import { createRootRoute, createRoute, createRouter, redirect } from "@tanstack/react-router";
import { Root, useMe } from "./shell";
import { reads } from "./letture";
import { ElementoOAltrove } from "./altreOrganizzazioni";
import { scorrimentoDaGestire } from "./scorrimento";
import { lazyRouteComponent, useNavigate, useSearch } from "@tanstack/react-router";
import { SCHEDE_VULN, type SchedaVuln } from "./vulnConfigSchede";
import { lazy, Suspense } from "react";
import { validateListSearch, type ListSearch, TAB_KEYS, type TabKey } from "./routeSearch";
import { NotFound } from "./pages/NotFound";
import { PERIODI, SOLO, type CruscottoSearch } from "./cruscotto";
import { isAzione } from "./azioniProntaModel";
import { Loading } from "./ui";
import type { Me } from "./api";
import { queryClient } from "./session";
import { Partenza, startPath } from "./partenza";

const Requests = lazyRouteComponent(() => import("./pages/Requests"), "Requests");
const NewRequest = lazyRouteComponent(() => import("./pages/NewRequest"), "NewRequest");
const Inbox = lazyRouteComponent(() => import("./pages/Inbox"), "Inbox");
const ApprovazioniFerme = lazyRouteComponent(() => import("./pages/ApprovazioniFerme"), "ApprovazioniFerme");
const TodoBanner = lazyRouteComponent(() => import("./pages/TodoBanner"), "TodoBanner");
const ProcessDetail = lazyRouteComponent(() => import("./pages/Processes"), "ProcessDetail");
const Processes = lazyRouteComponent(() => import("./pages/Processes"), "Processes");
const Architecture = lazyRouteComponent(() => import("./pages/Architecture"), "Architecture");
const PlanPage = lazyRouteComponent(() => import("./pages/Plan"), "PlanPage");
const Roadmap = lazyRouteComponent(() => import("./pages/Roadmap"), "Roadmap");
const Notifications = lazyRouteComponent(() => import("./pages/Notifications"), "Notifications");
const Profile = lazyRouteComponent(() => import("./pages/Profile"), "Profile");
const ElementPage = lazyRouteComponent(() => import("./pages/ElementPage"), "ElementPage");
const Lists = lazyRouteComponent(() => import("./pages/Lists"), "Lists");
const ListsIndex = lazyRouteComponent(() => import("./pages/ListsIndex"), "ListsIndex");
const DaFare = lazyRouteComponent(() => import("./pages/DaFare"), "DaFare");
const Governance = lazyRouteComponent(() => import("./pages/Governance"), "Governance");
const MeetingPage = lazyRouteComponent(() => import("./pages/Governance"), "MeetingPage");

const rootRoute = createRootRoute({ component: Root });

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  // Ognuno parte dal proprio lavoro (partenza.tsx): il demand manager dalle richieste, il revisore dal
  // suo spazio, gli altri da «Da fare». Senza sessione si resta qui: dopo l'accesso decide Partenza.
  beforeLoad: async () => {
    const to = await startPath(queryClient.getQueryData<Me>(["me"]));
    if (to) throw redirect({ to: to as never });
  },
  component: Partenza,
});

// q: query; sel: anteprima; vista: lista o tabella; v: vista salvata; g: raggruppamento
// (piano, passo 16; views/ElementList.tsx).
export type RequestsSearch = ListSearch;

export const requestsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/richieste",
  validateSearch: validateListSearch,
  component: Requests,
});

const newRequestRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/richieste/nuova",
  component: NewRequest,
});
const inboxRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/approvazioni",
  component: () => (
    <>
      <TodoBanner />
      <Inbox />
    </>
  ),
});
// Approvazioni ferme: le richieste aperte degli iter che chi guarda amministra (engine/approval/ferme.go).
const stuckApprovalsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/approvazioni/ferme",
  component: ApprovazioniFerme,
});
// «Da fare» (ondata 2): la pagina unica di ciò che aspetta la persona; le vecchie code rimandano qui.
const todoRoute = createRoute({ getParentRoute: () => rootRoute, path: "/da-fare", component: DaFare });

const roadmapRoute = createRoute({ getParentRoute: () => rootRoute, path: "/roadmap", component: Roadmap });
const planRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/richieste/$key/piano",
  component: function PlanRoute() {
    const { key } = planRoute.useParams();
    return <PlanPage key={key} requestKey={key} />;
  },
});

type ArchTab = "asset" | "applicazioni" | "team";
const architectureRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/architettura",
  validateSearch: (s: Record<string, unknown>): { tab?: ArchTab } => ({
    tab: s.tab === "applicazioni" || s.tab === "team" || s.tab === "asset" ? s.tab : undefined,
  }),
  component: function ArchitecturePage() {
    const { tab } = architectureRoute.useSearch();
    return <Architecture tab={tab ?? "applicazioni"} />;
  },
});

const processesRoute = createRoute({ getParentRoute: () => rootRoute, path: "/processi", component: Processes });
// Automazioni: impostazioni dell'organizzazione e registro delle esecuzioni (process.admin).
const AutomazioniPage = lazyRouteComponent(() => import("./pages/Automazioni"), "AutomazioniPage");
const AUTOMAZIONI_ESITI = ["problems", "applied", "not_applied", "error"] as const;
type AutomazioniEsito = (typeof AUTOMAZIONI_ESITI)[number];
const automazioniRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/automazioni",
  // ?esito=…&processo=…&giorni=… (giorni: 1, 7, 30, 90; 0 = sempre; senza = 30).
  validateSearch: (s: Record<string, unknown>): { esito?: AutomazioniEsito; processo?: string; giorni?: number } => ({
    esito: AUTOMAZIONI_ESITI.includes(s.esito as AutomazioniEsito) ? (s.esito as AutomazioniEsito) : undefined,
    processo: typeof s.processo === "string" && s.processo ? s.processo : undefined,
    giorni:
      s.giorni !== undefined && s.giorni !== "" && [0, 1, 7, 90].includes(Number(s.giorni))
        ? Number(s.giorni)
        : undefined,
  }),
  component: function AutomazioniRoute() {
    return <AutomazioniPage search={automazioniRoute.useSearch()} />;
  },
});
const processRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/processi/$key",
  // Dalle valutazioni: ?regola=<chiave> apre una regola, ?nuova=open_review:<tipo> ne prepara una nuova.
  // Dall'editor: ?vista=chi-approva apre la scheda «Chi approva», ?politica=<id> la porta in vista.
  validateSearch: (
    s: Record<string, unknown>,
  ): { regola?: string; nuova?: string; vista?: "chi-approva"; politica?: string } => ({
    regola: typeof s.regola === "string" && s.regola ? s.regola : undefined,
    nuova: typeof s.nuova === "string" && s.nuova ? s.nuova : undefined,
    vista: s.vista === "chi-approva" ? "chi-approva" : undefined,
    politica: typeof s.politica === "string" && s.politica ? s.politica : undefined,
  }),
  component: function ProcessPage() {
    const { key } = processRoute.useParams();
    return <ProcessDetail key={key} processKey={key} />;
  },
});

// Notifiche in-app (piano, passo 3).
const notificationsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/notifiche",
  component: Notifications,
});

// Profilo e token API (piano, passo 15).
const profileRoute = createRoute({ getParentRoute: () => rootRoute, path: "/profilo", component: Profile });
// Wiki personale (AI, ondata 4): le pagine della persona e quelle condivise con lei.
const WikiHomePage = lazy(() => import("./pages/Wiki").then((m) => ({ default: m.WikiHome })));
const WikiPagePage = lazy(() => import("./pages/Wiki").then((m) => ({ default: m.WikiPageView })));
const wikiLoading = <Loading className="px-4 py-6 text-muted md:px-7" />;
const Discovery = lazy(() => import("./pages/discovery/Discovery"));
const discoveryRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/discovery",
  validateSearch: (q: Record<string, unknown>): { id?: string } => (typeof q.id === "string" ? { id: q.id } : {}),
  component: function DiscoveryRoute() {
    const { id } = discoveryRoute.useSearch();
    return (
      <Suspense fallback={wikiLoading}>
        <Discovery key={id ?? "index"} id={id} />
      </Suspense>
    );
  },
});
const wikiRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/profilo/wiki",
  component: () => (
    <Suspense fallback={wikiLoading}>
      <WikiHomePage />
    </Suspense>
  ),
});
const wikiPageRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/profilo/wiki/$id",
  component: function WikiPageRoute() {
    const { id } = wikiPageRoute.useParams();
    return (
      <Suspense fallback={wikiLoading}>
        <WikiPagePage key={id} id={id} />
      </Suspense>
    );
  },
});

// Valutazione e priorità del portafoglio, governance (piano, passi 8 e 9).
// La vecchia pagina «Graduatoria» non c'è più: i link e i preferiti arrivano al Portafoglio con gli stessi filtri.
const rankingRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/graduatoria",
  validateSearch: (s: Record<string, unknown>): { vista?: "scorecard"; unita?: string; periodo?: string } => ({
    vista: s.vista === "scorecard" ? "scorecard" : undefined,
    unita: typeof s.unita === "string" && s.unita ? s.unita : undefined,
    periodo: typeof s.periodo === "string" && s.periodo ? s.periodo : undefined,
  }),
  beforeLoad: ({ search }) => {
    throw redirect({ to: "/cabina", search });
  },
});
const governanceRoute = createRoute({ getParentRoute: () => rootRoute, path: "/governance", component: Governance });
const meetingRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/governance/sedute/$id",
  component: function MeetingRoute() {
    const { id } = meetingRoute.useParams();
    return <MeetingPage key={id} id={id} />;
  },
});
// Portafoglio (ondata 3): graduatoria, budget, capacità, roadmap e scenari insieme.
const CabinaPage = lazyRouteComponent(() => import("./pages/Cabina"), "CabinaPage");
const cabinaRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/cabina",
  validateSearch: (s: Record<string, unknown>): { vista?: "scorecard"; unita?: string; periodo?: string } => ({
    vista: s.vista === "scorecard" ? "scorecard" : undefined,
    unita: typeof s.unita === "string" && s.unita ? s.unita : undefined,
    periodo: typeof s.periodo === "string" && s.periodo ? s.periodo : undefined,
  }),
  component: function CabinaRoute() {
    const { vista, unita, periodo } = cabinaRoute.useSearch();
    return <CabinaPage unit={unita} period={periodo} view={vista ?? "portafoglio"} />;
  },
});
// Campagna di demand per esercizio (ondata 5, C11).
const CampagnePage = lazyRouteComponent(() => import("./pages/campagne/CampagneElenco"), "CampagnePage");
const CampagnaPage = lazyRouteComponent(() => import("./pages/campagne/CampagnaPagina"), "CampagnaPage");
const campagneRoute = createRoute({ getParentRoute: () => rootRoute, path: "/campagne", component: CampagnePage });
const campagnaRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/campagne/$id",
  component: function CampagnaRoute() {
    const { id } = campagnaRoute.useParams();
    return <CampagnaPage key={id} id={id} />;
  },
});
const portfolioRoutes = [rankingRoute, cabinaRoute, governanceRoute, meetingRoute, campagneRoute, campagnaRoute];

// Budget e costi (piano, passi 11 e 12): pagina riservata a finance.read, caricata alla prima visita.
const Finance = lazyRouteComponent(() => import("./pages/Finance"), "Finance");
type FinTabKey = "budget" | "costi" | "import" | "tariffe" | "ev" | "struttura";
const FIN_TABS: FinTabKey[] = ["budget", "costi", "import", "tariffe", "ev", "struttura"];
export const financeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/finanza",
  validateSearch: (s: Record<string, unknown>): { tab?: FinTabKey; richiesta?: string } => ({
    tab: FIN_TABS.includes(s.tab as FinTabKey) ? (s.tab as FinTabKey) : undefined,
    richiesta: typeof s.richiesta === "string" && s.richiesta ? s.richiesta : undefined,
  }),
  component: function FinanceRoute() {
    const { tab, richiesta } = financeRoute.useSearch();
    return <Finance tab={tab ?? "budget"} richiesta={richiesta} />;
  },
});
// Budget gerarchico (replica/budget.md): albero dei budget e organizzazione, caricati alla prima visita.
const BudgetTreePage = lazyRouteComponent(() => import("./pages/budget/BudgetTree"), "BudgetTreePage");
const OrgConfig = lazyRouteComponent(() => import("./pages/budget/OrgConfig"), "OrgConfig");
const budgetRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/budget",
  validateSearch: (s: Record<string, unknown>): { periodo?: string } => ({
    periodo: typeof s.periodo === "string" && s.periodo ? s.periodo : undefined,
  }),
  component: function BudgetRoute() {
    const { periodo } = budgetRoute.useSearch();
    return <BudgetTreePage period={periodo} />;
  },
});
const orgConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/organizzazione",
  component: OrgConfig,
});
// Valutazioni con questionari (piano, passo 4): si caricano alla prima visita.
const ReviewInbox = lazyRouteComponent(() => import("./pages/Reviews"), "ReviewInbox");
const ReviewPage = lazyRouteComponent(() => import("./pages/Reviews"), "ReviewPage");
const ReviewConfigPage = lazyRouteComponent(() => import("./pages/ReviewConfig"), "ReviewConfigPage");
const reviewInboxRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/valutazioni",
  component: () => (
    <>
      <TodoBanner />
      <ReviewInbox />
    </>
  ),
});
const reviewRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/valutazioni/$key",
  component: function ReviewRoute() {
    const { key } = reviewRoute.useParams();
    return <ReviewPage key={key} reviewKey={key} />;
  },
});
type ReviewConfigTab = "team" | "tipi" | "modelli";
const reviewConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/valutazioni",
  validateSearch: (s: Record<string, unknown>): { tab?: ReviewConfigTab; modello?: string } => ({
    tab: s.tab === "team" || s.tab === "tipi" || s.tab === "modelli" ? s.tab : undefined,
    modello: typeof s.modello === "string" ? s.modello : undefined,
  }),
  component: function ReviewConfigRoute() {
    const { tab, modello } = reviewConfigRoute.useSearch();
    return <ReviewConfigPage tab={tab ?? "team"} template={modello} />;
  },
});
const reviewRoutes = [reviewInboxRoute, reviewRoute, reviewConfigRoute];

// Requisiti (piano, passi 5 e 6): inbox «Da verificare» e configurazione, alla prima visita.
const VerifyInbox = lazyRouteComponent(() => import("./pages/Requirements"), "VerifyInbox");
const RequirementsConfigPage = lazyRouteComponent(() => import("./pages/RequirementsConfig"), "RequirementsConfigPage");
const verifyInboxRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/requisiti",
  component: () => (
    <>
      <TodoBanner />
      <VerifyInbox />
    </>
  ),
});
type RequirementsConfigTab = "cataloghi" | "deroghe";
const requirementsConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/requisiti",
  validateSearch: (s: Record<string, unknown>): { tab?: RequirementsConfigTab; catalogo?: string } => ({
    tab: s.tab === "cataloghi" || s.tab === "deroghe" ? s.tab : undefined,
    catalogo: typeof s.catalogo === "string" && s.catalogo ? s.catalogo : undefined,
  }),
  component: function RequirementsConfigRoute() {
    const { tab, catalogo } = requirementsConfigRoute.useSearch();
    return <RequirementsConfigPage tab={tab ?? "cataloghi"} catalog={catalogo} />;
  },
});
const requirementRoutes = [verifyInboxRoute, requirementsConfigRoute];

// DevSecOps (piano, passo 21): portafoglio e configurazione, caricati alla prima visita.
const DeciderePage = lazyRouteComponent(() => import("./pages/devsecops/Decidere"), "DeciderePage");
const SviluppoPage = lazyRouteComponent(() => import("./pages/devsecops/Sviluppo"), "SviluppoPage");
const AmbientiPage = lazyRouteComponent(() => import("./pages/devsecops/Ambienti"), "AmbientiPage");
const CruscottoPage = lazyRouteComponent(() => import("./pages/devsecops/Cruscotto"), "CruscottoPage");
const InterventiPage = lazyRouteComponent(() => import("./pages/devsecops/Interventi"), "InterventiPage");
const PercorsoApplicazionePage = lazyRouteComponent(
  () => import("./pages/devsecops/PercorsoApplicazione"),
  "PercorsoApplicazionePage",
);
const CollegamentiPage = lazyRouteComponent(() => import("./pages/devsecops/Collegamenti"), "CollegamentiPage");
const testo = (v: unknown) => (typeof v === "string" && v ? v : undefined);
const vero = (v: unknown) => (v === true || v === "1" || v === 1 || v === "true" ? true : undefined);
const cruscottoRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/cruscotto",
  validateSearch: (s: Record<string, unknown>): CruscottoSearch => ({
    asset: testo(s.asset),
    area: testo(s.area),
    env: testo(s.env),
    app: testo(s.app),
    solo: SOLO.find((x) => x === s.solo),
    per: s.per === "area" || s.per === "asset" || s.per === "app" ? s.per : undefined,
    giorni: PERIODI.find((x) => x === Number(s.giorni)),
  }),
  component: function CruscottoRoute() {
    const search = cruscottoRoute.useSearch();
    const navigate = cruscottoRoute.useNavigate();
    return <CruscottoPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const sviluppoRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/sviluppo",
  validateSearch: (
    s: Record<string, unknown>,
  ): { vista?: "aggiornamenti"; app?: string; chi?: "persone" | "robot"; attenzione?: boolean } => ({
    vista: s.vista === "aggiornamenti" ? s.vista : undefined,
    app: testo(s.app),
    chi: s.chi === "persone" || s.chi === "robot" ? s.chi : undefined,
    attenzione: vero(s.attenzione),
  }),
  component: function SviluppoRoute() {
    const search = sviluppoRoute.useSearch();
    const navigate = sviluppoRoute.useNavigate();
    return <SviluppoPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const ambientiRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/ambienti",
  validateSearch: (
    s: Record<string, unknown>,
  ): { tipo?: "produzione" | "altri" | "tutti"; app?: string; vista?: "installazioni" } => ({
    tipo: s.tipo === "produzione" || s.tipo === "altri" || s.tipo === "tutti" ? s.tipo : undefined,
    app: testo(s.app),
    vista: s.vista === "installazioni" ? s.vista : undefined,
  }),
  component: function AmbientiRoute() {
    const search = ambientiRoute.useSearch();
    const navigate = ambientiRoute.useNavigate();
    return <AmbientiPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const percorsoRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/applicazioni/$key",
  component: function PercorsoRoute() {
    return <PercorsoApplicazionePage application={percorsoRoute.useParams().key} />;
  },
});
const DevsecopsConfigPage = lazyRouteComponent(() => import("./pages/Devsecops"), "DevsecopsConfigPage");
const GateConfigPage = lazyRouteComponent(() => import("./pages/GateConfig"), "GateConfigPage");
const CalendariPage = lazyRouteComponent(() => import("./pages/Calendari"), "CalendariPage");
const calendariRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/calendari",
  component: CalendariPage,
});
// Configurazione → Applicazioni: i nomi della criticità scelti dall'azienda.
const CriticalityConfigPage = lazyRouteComponent(() => import("./pages/CriticalityConfig"), "CriticalityConfig");
const criticalityConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/applicazioni",
  component: CriticalityConfigPage,
});
// Configurazione → Change → Modelli standard (ondata 3, C7): quando un change si autorizza da solo.
const ModelliStandardPage = lazyRouteComponent(() => import("./pages/cab/ModelliStandard"), "ModelliStandardPage");
const IndicatoriPage = lazyRouteComponent(() => import("./pages/indicatori/Indicatori"), "IndicatoriPage");
const IndicatoriConfigPage = lazyRouteComponent(
  () => import("./pages/indicatori/Configurazione"),
  "IndicatoriConfigPage",
);
const MonitoraggioPage = lazyRouteComponent(() => import("./pages/monitoraggio/Monitoraggio"), "MonitoraggioPage");
const indicatoriRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/indicatori",
  component: IndicatoriPage,
});
const indicatoriConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/indicatori",
  component: IndicatoriConfigPage,
});
const monitoraggioRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/monitoraggio",
  component: MonitoraggioPage,
});
const modelliStandardRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/change/modelli",
  component: ModelliStandardPage,
});
// Metriche di consegna (fase 5a): le quattro chiavi DORA, con periodo, ambito e soggetto nella query.
const DoraPage = lazyRouteComponent(() => import("./pages/Dora"), "DoraPage");
const DORA_PERIODS = ["week", "month", "quarter"];
const DORA_SCOPES = ["tenant", "team", "application", "asset", "service"];
const doraRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/metriche",
  validateSearch: (
    s: Record<string, unknown>,
  ): {
    periodo?: "week" | "month" | "quarter";
    ambito?: "tenant" | "team" | "application" | "asset" | "service";
    soggetto?: string;
    confronto?: "team" | "application" | "asset" | "service";
  } => ({
    periodo: DORA_PERIODS.includes(s.periodo as string) ? (s.periodo as "week" | "month" | "quarter") : undefined,
    ambito: DORA_SCOPES.includes(s.ambito as string) ? (s.ambito as "tenant") : undefined,
    soggetto: typeof s.soggetto === "string" && s.soggetto ? s.soggetto : undefined,
    confronto:
      DORA_SCOPES.includes(s.confronto as string) && s.confronto !== "tenant" ? (s.confronto as "team") : undefined,
  }),
  component: function DoraRoute() {
    const search = doraRoute.useSearch();
    const navigate = doraRoute.useNavigate();
    return <DoraPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
// Rilasci: gli elementi di un rilascio con le note, e la certificazione del rilascio per numero di
// change (indirizzo stabile, da mettere nella change; ?versione=N mostra un'istantanea generata).
const ReleasePage = lazyRouteComponent(() => import("./pages/Rilascio"), "ReleasePage");
const CertificationPage = lazyRouteComponent(() => import("./pages/Certificazione"), "CertificationPage");
const releaseRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/rilasci/$id",
  component: function ReleaseRoute() {
    const { id } = releaseRoute.useParams();
    return <ReleasePage id={id} />;
  },
});
const certificationRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/change/$numero/certificazione",
  validateSearch: (s: Record<string, unknown>): { versione?: number } =>
    Number.isInteger(Number(s.versione)) && Number(s.versione) > 0 ? { versione: Number(s.versione) } : {},
  component: function CertificationRoute() {
    const { numero } = certificationRoute.useParams();
    const { versione } = certificationRoute.useSearch();
    const navigate = certificationRoute.useNavigate();
    return (
      <CertificationPage
        number={numero}
        version={versione}
        onVersion={(v) => navigate({ search: v ? { versione: v } : {} })}
      />
    );
  },
});
// Calendario dei change: finestre, blocchi dei rilasci, sedute del CAB e conflitti.
const changeCalendarRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/change/calendario",
  validateSearch: (
    s: Record<string, unknown>,
  ): { nuovo?: boolean; vista?: "registro"; filtro?: string; q?: string } => ({
    nuovo: vero(s.nuovo),
    vista: s.vista === "registro" ? "registro" : undefined,
    filtro: typeof s.filtro === "string" ? s.filtro : undefined,
    q: typeof s.q === "string" ? s.q.slice(0, 140) : undefined,
  }),
  component: lazyRouteComponent(() => import("./pages/ChangeCalendario"), "ChangeCalendarPage"),
});
// «Rilasci e certificazioni»: il pannello; con ?elenco o un filtro, l'elenco di tutti i rilasci e «Pianifica un rilascio».
const RilasciPannello = lazyRouteComponent(() => import("./pages/devsecops/RilasciPannello"), "RilasciPannello");
const ReleasesPage = lazyRouteComponent(() => import("./pages/Rilasci"), "ReleasesPage");
const RELEASE_STATI = ["planned", "published", "released", "production", "cancelled"];
const CabDesk = lazyRouteComponent(() => import("./pages/cab/CabDesk"), "CabDesk");
const cabDeskRoute = createRoute({ getParentRoute: () => rootRoute, path: "/change/cab", component: CabDesk });
const cabSessionRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/change/cab/sedute/$id",
  component: function CabMeeting() {
    const { id } = cabSessionRoute.useParams();
    return <MeetingPage key={id} id={id} cab />;
  },
});
const cabFileRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/change/cab/fascicolo/$ref",
  component: lazyRouteComponent(() => import("./pages/cab/CabFile"), "CabFile"),
});
const releasesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/rilasci",
  validateSearch: (
    s: Record<string, unknown>,
  ): {
    change?: string;
    ambiente?: string;
    stato?: "planned" | "published" | "released" | "production" | "cancelled";
    pianifica?: boolean;
    applicazione?: string;
    versione?: string;
    asset?: string;
    modifica?: string;
    app?: string;
    elenco?: boolean;
    pagina?: number;
    q?: string;
    rilascio?: string;
    giorno?: string;
    vista?: "pianificazione";
    filtro?: string;
    piano?: string;
  } => {
    const str = testo;
    return {
      vista: s.vista === "pianificazione" ? "pianificazione" : undefined,
      filtro: str(s.filtro),
      piano: str(s.piano),
      elenco: vero(s.elenco),
      rilascio: str(s.rilascio),
      q: str(s.q),
      pagina:
        Number.isSafeInteger(Number(s.pagina)) && Number(s.pagina) > 0 && Number(s.pagina) < 10000000
          ? Number(s.pagina)
          : undefined,
      app: str(s.app),
      change: str(s.change),
      ambiente: str(s.ambiente),
      stato: RELEASE_STATI.includes(s.stato as string) ? (s.stato as "planned") : undefined,
      pianifica: vero(s.pianifica),
      applicazione: str(s.applicazione),
      versione: str(s.versione),
      asset: str(s.asset),
      modifica: str(s.modifica),
      giorno: typeof s.giorno === "string" && /^\d{4}-\d{2}-\d{2}$/.test(s.giorno) ? s.giorno : undefined,
    };
  },
  component: function ReleasesRoute() {
    const search = releasesRoute.useSearch();
    const navigate = releasesRoute.useNavigate();
    const elenco =
      search.elenco ||
      search.q ||
      search.pagina ||
      search.change ||
      search.ambiente ||
      search.stato ||
      search.app ||
      search.pianifica;
    if (!elenco)
      return (
        <RilasciPannello
          aperto={search.rilascio}
          planning={search.vista === "pianificazione"}
          filter={search.filtro}
          selected={search.piano}
        />
      );
    return (
      <ReleasesPage
        search={search}
        onSearch={(next) => navigate({ search: { ...next, elenco: true }, replace: true })}
      />
    );
  },
});
// Decisioni del gate: i blocchi aperti in cima e lo storico (prima stavano in fondo a «Pianifica un rilascio»).
const decisioniGateRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/gate",
  component: lazyRouteComponent(() => import("./pages/DecisioniGate"), "DecisioniGatePage"),
});
const devsecopsRoutes = [
  cabDeskRoute,
  cabSessionRoute,
  cabFileRoute,
  releasesRoute,
  decisioniGateRoute,
  releaseRoute,
  certificationRoute,
  changeCalendarRoute,
  createRoute({ getParentRoute: () => rootRoute, path: "/configurazione/gate", component: GateConfigPage }),
  createRoute({ getParentRoute: () => rootRoute, path: "/devsecops", component: DeciderePage }),
  cruscottoRoute,
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/devsecops/pipeline",
    component: lazyRouteComponent(() => import("./pages/devsecops/Presidio"), "PipelinesPage"),
  }),
  sviluppoRoute,
  ambientiRoute,
  percorsoRoute,
  createRoute({ getParentRoute: () => rootRoute, path: "/configurazione/collegamenti", component: CollegamentiPage }),
  createRoute({ getParentRoute: () => rootRoute, path: "/configurazione/devsecops", component: DevsecopsConfigPage }),
  doraRoute,
];

// DevSecOps, fase 2 (vulnerabilità governate): cruscotto e configurazione di SLA ed escalation.
const VulnerabilitiesPage = lazyRouteComponent(() => import("./pages/Vulnerabilities"), "VulnerabilitiesPage");
const VulnerabilityConfigPage = lazyRouteComponent(
  () => import("./pages/VulnerabilityConfig"),
  "VulnerabilityConfigPage",
);
// «Prepara le vulnerabilità»: per ogni applicazione i passi perché Regia veda e governi le vulnerabilità.
const PreparaVulnPage = lazyRouteComponent(() => import("./pages/vulnerabilita/Prepara"), "PreparaPage");
type VistaVuln = "elenco" | "cve" | "correzioni" | "eccezioni" | "operazioni" | "campagne";
const VISTE_VULN: VistaVuln[] = ["elenco", "cve", "correzioni", "eccezioni", "operazioni", "campagne"];
type VulnSearch = {
  vista?: VistaVuln;
  q?: string;
  app?: string;
  tutte?: boolean;
  cve?: string;
  fx?: string;
  op?: string;
  cmp?: string;
};
const vulnerabilityRoutes = [
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/devsecops/vulnerabilita",
    // Senza vista: che cosa fare, per intervento (Interventi.tsx), con app (chiave) e tutte (anche medie e basse).
    // vista: le viste di dettaglio (Vulnerabilities.tsx). q: filtro iniziale dell'elenco; cve: la CVE aperta;
    // fx: la correzione (FX-n); op: l'azione chiesta (OP-n); cmp: la campagna (CMP-n).
    validateSearch: (s: Record<string, unknown>): VulnSearch => {
      const vista = VISTE_VULN.includes(s.vista as VistaVuln)
        ? (s.vista as VistaVuln)
        : testo(s.q)
          ? "elenco"
          : undefined;
      return {
        ...(vista ? { vista } : {}),
        ...(testo(s.q) ? { q: testo(s.q) } : {}),
        ...(!vista && testo(s.app) ? { app: testo(s.app) } : {}),
        ...(!vista && vero(s.tutte) ? { tutte: true } : {}),
        ...(vista === "cve" && testo(s.cve) ? { cve: testo(s.cve) } : {}),
        ...(vista === "correzioni" && testo(s.fx) ? { fx: testo(s.fx) } : {}),
        ...(vista === "operazioni" && testo(s.op) ? { op: testo(s.op) } : {}),
        ...(vista === "campagne" && testo(s.cmp) ? { cmp: testo(s.cmp) } : {}),
      };
    },
    // Indirizzi di prima: la vista per ambiente è Ambienti, gli aggiornamenti dei robot sono in Sviluppo.
    beforeLoad: ({ location }) => {
      const prima =
        (location.search as Record<string, unknown>).vista ?? new URLSearchParams(location.searchStr).get("vista");
      if (prima === "ambienti") throw redirect({ to: "/devsecops/ambienti" });
      if (prima === "aggiornamenti") throw redirect({ to: "/devsecops/sviluppo", search: { vista: "aggiornamenti" } });
    },
    component: function VulnRoute() {
      const search = useSearch({ strict: false }) as VulnSearch;
      const navigate = useNavigate();
      // Chi non legge le vulnerabilità ha solo l'elenco delle sue (lettura per modulo): la vista «che cosa fare» no.
      const perms = useMe().data?.active_tenant?.permissions ?? [];
      if (search.vista || !reads(perms, "vuln.read")) return <VulnerabilitiesPage />;
      return (
        <InterventiPage
          search={search}
          onSearch={(next) => navigate({ to: "/devsecops/vulnerabilita", search: next, replace: true })}
        />
      );
    },
  }),
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/configurazione/vulnerabilita",
    // scheda: la parte aperta (scadenze se manca): eccezioni, correzioni, azioni, renovate, storico.
    validateSearch: (s: Record<string, unknown>): { scheda?: SchedaVuln } =>
      SCHEDE_VULN.includes(s.scheda as SchedaVuln) ? { scheda: s.scheda as SchedaVuln } : {},
    component: function VulnerabilityConfigRoute() {
      const { scheda } = useSearch({ strict: false }) as { scheda?: SchedaVuln };
      return <VulnerabilityConfigPage scheda={scheda} />;
    },
  }),
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/devsecops/vulnerabilita/prepara",
    component: PreparaVulnPage,
  }),
];

// DevSecOps fase 3: politica centrale della pipeline (Configurazione) e aderenza (Governo).
const PipelinePolicyPage = lazyRouteComponent(() => import("./pages/PipelinePolicy"), "PipelinePolicyPage");
type PolicyTabKey = "matrice" | "versioni" | "adozione" | "aderenza";
const POLICY_TAB_KEYS: PolicyTabKey[] = ["matrice", "versioni", "adozione", "aderenza"];
export const pipelinePolicyRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/devsecops/politica",
  validateSearch: (s: Record<string, unknown>): { tab?: PolicyTabKey; da?: number } => ({
    tab: POLICY_TAB_KEYS.includes(s.tab as PolicyTabKey) ? (s.tab as PolicyTabKey) : undefined,
    da: Number.isInteger(Number(s.da)) && Number(s.da) > 0 ? Number(s.da) : undefined,
  }),
  component: function PipelinePolicyRoute() {
    const { tab, da } = pipelinePolicyRoute.useSearch();
    return <PipelinePolicyPage tab={tab ?? "matrice"} from={da} />;
  },
});
// Indirizzi di prima (segnalibri, avvisi già inviati): portano alla pagina che ha preso il loro posto.
const rimando = (path: string, to: string, search?: Record<string, string>) =>
  createRoute({
    getParentRoute: () => rootRoute,
    path,
    beforeLoad: () => {
      throw redirect({ to, search } as never);
    },
  });
const pipelineRoutes = [
  pipelinePolicyRoute,
  rimando("/devsecops/aderenza", "/configurazione/devsecops/politica", { tab: "aderenza" }),
  rimando("/devsecops/applicazioni", "/devsecops/ambienti"),
  rimando("/devsecops/installazioni", "/devsecops/ambienti", { vista: "installazioni" }),
];

// Pagina di dettaglio completa di un elemento (sdlc.md §10): /e/CHIAVE per tutti i tipi,
// /richieste/CHIAVE come alias per le richieste. La scheda aperta sta nella query.
type ElementSearch = { scheda?: TabKey };
const validateElementSearch = (s: Record<string, unknown>): ElementSearch => ({
  scheda: TAB_KEYS.includes(s.scheda as TabKey) ? (s.scheda as TabKey) : undefined,
});
export const elementRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/e/$key",
  validateSearch: validateElementSearch,
  component: function ElementRoute() {
    const { key } = elementRoute.useParams();
    const { scheda } = elementRoute.useSearch();
    const navigate = elementRoute.useNavigate();
    return (
      <ElementoOAltrove refKey={key}>
        <ElementPage
          key={key}
          refKey={key}
          tab={scheda}
          onTab={(t) => navigate({ search: { scheda: t }, replace: true })}
        />
      </ElementoOAltrove>
    );
  },
});
const requestPageRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/richieste/$key",
  validateSearch: validateElementSearch,
  component: function RequestPageRoute() {
    const { key } = requestPageRoute.useParams();
    const { scheda } = requestPageRoute.useSearch();
    const navigate = requestPageRoute.useNavigate();
    return (
      <ElementoOAltrove refKey={key}>
        <ElementPage
          key={key}
          refKey={key}
          tab={scheda}
          path="/richieste/$key"
          onTab={(t) => navigate({ search: { scheda: t }, replace: true })}
        />
      </ElementoOAltrove>
    );
  },
});
// Configurazione → indice per obiettivo (casa unica delle impostazioni), caricato alla prima visita.
const ConfigHome = lazyRouteComponent(() => import("./pages/ConfigHome"), "ConfigHome");
// Procedura guidata «Coinvolgi un team» (ondata semplicità).
const CoinvolgiPage = lazyRouteComponent(() => import("./pages/Coinvolgi"), "CoinvolgiPage");
const coinvolgiRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/coinvolgi",
  component: CoinvolgiPage,
});
// Azioni pronte: una pagina per tutte (/configurazione/azioni/<nome>?oggetto=<chiave>&fase=<fase>).
const AzionePageLazy = lazy(() => import("./pages/AzioniPronte").then((m) => ({ default: m.AzionePage })));
const azioneRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/azioni/$nome",
  validateSearch: (s: Record<string, unknown>): { oggetto?: string; fase?: string } => ({
    oggetto: typeof s.oggetto === "string" && s.oggetto ? s.oggetto : undefined,
    fase: typeof s.fase === "string" && s.fase ? s.fase : undefined,
  }),
  component: function AzioneRoute() {
    const { nome } = azioneRoute.useParams();
    const search = azioneRoute.useSearch();
    if (!isAzione(nome)) return <NotFound />;
    return (
      <Suspense fallback={<Loading className="px-4 py-6 text-muted md:px-7" />}>
        <AzionePageLazy key={nome} nome={nome} search={search} />
      </Suspense>
    );
  },
});
const configHomeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione",
  component: ConfigHome,
});
// Configurazione → Campi personalizzati (fields.admin o tenant.admin), caricata alla prima visita.
const FieldsConfig = lazyRouteComponent(() => import("./pages/FieldsConfig"), "FieldsConfig");
const fieldsConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/campi",
  validateSearch: (s: Record<string, unknown>): { campo?: string; tipo?: string } => ({
    campo: typeof s.campo === "string" && s.campo ? s.campo : undefined,
    tipo: typeof s.tipo === "string" && s.tipo ? s.tipo : undefined,
  }),
  component: FieldsConfig,
});
export { fieldsConfigRoute };
// Configurazione → Tipi di elemento (tenant.admin), caricata alla prima visita.
const TypesConfig = lazyRouteComponent(() => import("./pages/TypesConfig"), "TypesConfig");
const typesConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/tipi",
  validateSearch: (s: Record<string, unknown>): { tipo?: string } => ({
    tipo: typeof s.tipo === "string" && s.tipo ? s.tipo : undefined,
  }),
  component: TypesConfig,
});
export { typesConfigRoute };
const elementRoutes = [elementRoute, requestPageRoute, fieldsConfigRoute, typesConfigRoute];

// Work management (piano, passi 10 e 18): board dei team, backlog e sprint, il mio lavoro.
// Le pagine si caricano alla prima visita; lo spazio scelto e i filtri stanno nella query.
const BoardPage = lazy(() => import("./pages/Board").then((m) => ({ default: m.Board })));
const BacklogPage = lazy(() => import("./pages/Backlog").then((m) => ({ default: m.Backlog })));
const MyWorkPage = lazy(() => import("./pages/MyWork").then((m) => ({ default: m.MyWork })));
const workLoading = <Loading className="px-4 py-6 text-muted md:px-7" />;
const SWIMLANES = ["none", "assignee", "epic", "priority"] as const;
type DeliverySearch = { spazio?: string; sprint?: string; q?: string; corsie?: (typeof SWIMLANES)[number] };
const str = (v: unknown) => (typeof v === "string" && v ? v : undefined);
const boardRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/delivery/board",
  validateSearch: (s: Record<string, unknown>): DeliverySearch => ({
    spazio: str(s.spazio),
    sprint: str(s.sprint),
    q: str(s.q),
    corsie: SWIMLANES.includes(s.corsie as (typeof SWIMLANES)[number])
      ? (s.corsie as (typeof SWIMLANES)[number])
      : undefined,
  }),
  component: function BoardRoute() {
    const search = boardRoute.useSearch();
    const navigate = boardRoute.useNavigate();
    return (
      <Suspense fallback={workLoading}>
        <BoardPage search={search} onSearch={(s) => navigate({ search: s })} />
      </Suspense>
    );
  },
});
const backlogRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/delivery/backlog",
  validateSearch: (s: Record<string, unknown>): { spazio?: string; q?: string } => ({
    spazio: str(s.spazio),
    q: str(s.q),
  }),
  component: function BacklogRoute() {
    const search = backlogRoute.useSearch();
    const navigate = backlogRoute.useNavigate();
    return (
      <Suspense fallback={workLoading}>
        <BacklogPage search={search} onSearch={(s) => navigate({ search: s })} />
      </Suspense>
    );
  },
});
const myWorkRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/delivery/mio-lavoro",
  component: function MyWorkRoute() {
    return (
      <Suspense fallback={workLoading}>
        <MyWorkPage />
      </Suspense>
    );
  },
});
const workRoutes = [boardRoute, backlogRoute, myWorkRoute];

// Tempo e team (piano, passo 18): timesheet settimanale, report del tempo, team e capacità.
const TimesheetPage = lazy(() => import("./pages/Timesheet").then((m) => ({ default: m.Timesheet })));
const TimeReportPage = lazy(() => import("./pages/TimeReport").then((m) => ({ default: m.TimeReport })));
const TeamsPageC = lazy(() => import("./pages/TeamsPage").then((m) => ({ default: m.TeamsPage })));
const tempoRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/tempo",
  validateSearch: (s: Record<string, unknown>): { settimana?: string; persona?: string } => ({
    settimana: validDay(s.settimana),
    persona: str(s.persona),
  }),
  component: function TempoRoute() {
    const search = tempoRoute.useSearch();
    const navigate = tempoRoute.useNavigate();
    return (
      <Suspense fallback={workLoading}>
        <TimesheetPage search={search} onSearch={(s) => navigate({ search: s })} />
      </Suspense>
    );
  },
});
const tempoReportRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/tempo/report",
  component: function TempoReportRoute() {
    return (
      <Suspense fallback={workLoading}>
        <TimeReportPage />
      </Suspense>
    );
  },
});
const tempoTeamRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/tempo/team",
  component: function TempoTeamRoute() {
    return (
      <Suspense fallback={workLoading}>
        <TeamsPageC />
      </Suspense>
    );
  },
});
const tempoRoutes = [tempoRoute, tempoReportRoute, tempoTeamRoute];
// Avanzamento (piano, passi 13 e 14): cruscotto di portafoglio, portale del richiedente e
// configurazione; si caricano alla prima visita.
const Dashboard = lazyRouteComponent(() => import("./pages/Dashboard"), "Dashboard");
const PortalHome = lazyRouteComponent(() => import("./pages/Portal"), "PortalHome");
const PortalNew = lazyRouteComponent(() => import("./pages/Portal"), "PortalNew");
const PortalRequestPage = lazyRouteComponent(() => import("./pages/Portal"), "PortalRequestPage");
const ProgressConfig = lazyRouteComponent(() => import("./pages/ProgressConfig"), "ProgressConfig");
type DashSearch = { unit?: string; driver?: string; from?: string; to?: string };
export const dashboardRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/cruscotto",
  validateSearch: (s: Record<string, unknown>): DashSearch => ({
    unit: str(s.unit),
    driver: str(s.driver),
    from: validDay(s.from),
    to: validDay(s.to),
  }),
  component: function DashboardRoute() {
    const filter = dashboardRoute.useSearch();
    return <Dashboard filter={filter} />;
  },
});
const portalRoute = createRoute({ getParentRoute: () => rootRoute, path: "/portale", component: PortalHome });
export const portalNewRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/portale/nuova",
  validateSearch: (s: Record<string, unknown>): { tipo?: string; bozza?: string } => ({
    tipo: str(s.tipo),
    bozza: str(s.bozza),
  }),
  component: function PortalNewRoute() {
    const { tipo, bozza } = portalNewRoute.useSearch();
    return <PortalNew type={tipo} draftId={bozza} />;
  },
});
export const portalRequestRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/portale/richieste/$key",
  validateSearch: (s: Record<string, unknown>): { inviata?: boolean } => ({
    inviata: s.inviata === true || s.inviata === "true" ? true : undefined,
  }),
  component: function PortalRequestRoute() {
    const { key } = portalRequestRoute.useParams();
    const { inviata } = portalRequestRoute.useSearch();
    return <PortalRequestPage key={key} refKey={key} justSent={inviata} />;
  },
});
const PortalFirma = lazyRouteComponent(() => import("./pages/PortalFirma"), "PortalFirma");
export const portalFirmaRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/portale/firma/$step",
  component: function PortalFirmaRoute() {
    const { step } = portalFirmaRoute.useParams();
    return <PortalFirma key={step} step={step} />;
  },
});
// Documenti da scrivere dal portale: l'autore indicato dal piano documentale scrive la sola pagina del suo documento.
const PortalDocumento = lazyRouteComponent(() => import("./pages/PortalDocumenti"), "PortalDocumento");
export const portalDocumentoRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/portale/documenti/$key",
  component: function PortalDocumentoRoute() {
    const { key } = portalDocumentoRoute.useParams();
    return <PortalDocumento key={key} docKey={key} />;
  },
});
const progressConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/avanzamento",
  component: ProgressConfig,
});
// Fornitori delegati (internal/api/fornitori.go): gestione in Configurazione (?sel=<id> o «nuovo») e
// portale delle persone dei fornitori (/fornitore, con il suo guscio: shell.tsx e fornitori/Portale.tsx).
const FornitoriPage = lazyRouteComponent(() => import("./pages/fornitori/Gestione"), "FornitoriPage");
const FornitoreHome = lazyRouteComponent(() => import("./pages/fornitori/Portale"), "FornitoreHome");
const FornitoreProblema = lazyRouteComponent(() => import("./pages/fornitori/Portale"), "FornitoreProblema");
const FornitoreAvvisi = lazyRouteComponent(() => import("./pages/fornitori/Portale"), "FornitoreAvvisi");
const FornitoreProfilo = lazyRouteComponent(() => import("./pages/fornitori/Portale"), "FornitoreProfilo");
export const fornitoriRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/fornitori",
  validateSearch: (s: Record<string, unknown>): { sel?: string } => ({ sel: str(s.sel) }),
  component: function FornitoriRoute() {
    const { sel } = fornitoriRoute.useSearch();
    return <FornitoriPage selected={sel} />;
  },
});
export const fornitoreRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/fornitore",
  // ?app=<chiave>: solo i problemi di un'applicazione affidata.
  validateSearch: (s: Record<string, unknown>): { app?: string } => ({ app: str(s.app) }),
  component: function FornitoreRoute() {
    const { app } = fornitoreRoute.useSearch();
    return <FornitoreHome app={app} />;
  },
});
const fornitoreProblemaRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/fornitore/problemi/$id",
  component: function FornitoreProblemaRoute() {
    const { id } = fornitoreProblemaRoute.useParams();
    return <FornitoreProblema key={id} id={id} />;
  },
});
const fornitoreAvvisiRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/fornitore/avvisi",
  component: FornitoreAvvisi,
});
const fornitoreProfiloRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/fornitore/profilo",
  component: FornitoreProfilo,
});
const fornitoriRoutes = [
  fornitoriRoute,
  fornitoreRoute,
  fornitoreProblemaRoute,
  fornitoreAvvisiRoute,
  fornitoreProfiloRoute,
];
const PortalCatalogConfig = lazyRouteComponent(() => import("./pages/PortalCatalogConfig"), "PortalCatalogConfig");
const portalCatalogConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/portale",
  component: PortalCatalogConfig,
});
const ChiApprovaPage = lazyRouteComponent(() => import("./pages/chiApprova/ChiApprovaPage"), "ChiApprovaPage");
const chiApprovaPageRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/chi-approva",
  component: ChiApprovaPage,
});
// Deroghe ed eccezioni uniformi: classi (configurazione) e coda delle scadenze.
const DerogheClassiPage = lazyRouteComponent(() => import("./pages/DerogheClassi"), "DerogheClassiPage");
const derogheClassiRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/deroghe",
  component: DerogheClassiPage,
});
const ScadenzePage = lazyRouteComponent(() => import("./pages/Scadenze"), "ScadenzePage");
const scadenzeRoute = createRoute({ getParentRoute: () => rootRoute, path: "/scadenze", component: ScadenzePage });
// Quattro occhi: modifiche sensibili in attesa di una seconda approvazione.
const ModifichePage = lazyRouteComponent(() => import("./pages/QuattroOcchi"), "ModifichePage");
const ModificaPage = lazyRouteComponent(() => import("./pages/QuattroOcchi"), "ModificaPage");
const modificheRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/modifiche",
  component: ModifichePage,
});
const modificaRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/modifiche/$id",
  component: ModificaPage,
});
const AvvisiOrganizzazione = lazyRouteComponent(() => import("./pages/AvvisiOrg"), "AvvisiOrganizzazione");
const avvisiOrgRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/avvisi",
  component: AvvisiOrganizzazione,
});
const progressRoutes = [
  derogheClassiRoute,
  scadenzeRoute,
  modificheRoute,
  modificaRoute,
  avvisiOrgRoute,
  chiApprovaPageRoute,
  dashboardRoute,
  portalRoute,
  portalNewRoute,
  portalRequestRoute,
  portalFirmaRoute,
  portalDocumentoRoute,
  progressConfigRoute,
  portalCatalogConfigRoute,
];
// Persone e accessi, Registro di audit, Webhook (piano, passo 15) e pagine pubbliche dei
// link monouso (invito, password). Si caricano alla prima visita.
const AdminPage = lazyRouteComponent(() => import("./pages/Admin"), "AdminPage");
const AuditLog = lazyRouteComponent(() => import("./pages/AuditLog"), "AuditLog");
const WebhooksPage = lazyRouteComponent(() => withTexts("integrations", import("./pages/Webhooks")), "Webhooks");
const InvitePage = lazyRouteComponent(() => import("./pages/PublicLinks"), "InvitePage");
const PasswordPage = lazyRouteComponent(() => import("./pages/PublicLinks"), "PasswordPage");
type AdminTabKey = "membri" | "ruoli" | "compiti" | "gruppi" | "oggetti" | "responsabili" | "identita" | "sicurezza";
const ADMIN_TAB_KEYS: AdminTabKey[] = [
  "membri",
  "ruoli",
  "compiti",
  "gruppi",
  "oggetti",
  "responsabili",
  "identita",
  "sicurezza",
];
export const adminRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/persone",
  validateSearch: (s: Record<string, unknown>): { tab?: AdminTabKey; sel?: string } => ({
    tab: ADMIN_TAB_KEYS.includes(s.tab as AdminTabKey) ? (s.tab as AdminTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
  }),
  component: function AdminRoute() {
    const { tab, sel } = adminRoute.useSearch();
    return <AdminPage tab={tab ?? "membri"} selected={sel} />;
  },
});
// ?area= e ?entity_id= arrivano dal riquadro «Ultime modifiche qui» delle pagine di configurazione.
const auditRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/audit",
  validateSearch: (s: Record<string, unknown>): { area?: string; entity_id?: string } => ({
    area: typeof s.area === "string" && s.area ? s.area : undefined,
    entity_id: typeof s.entity_id === "string" && s.entity_id ? s.entity_id : undefined,
  }),
  component: AuditLog,
});
export const webhooksRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/webhook",
  validateSearch: (s: Record<string, unknown>): { sel?: string } => ({
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
  }),
  component: function WebhooksRoute() {
    const { sel } = webhooksRoute.useSearch();
    return <WebhooksPage selected={sel} />;
  },
});
const inviteRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/invito/$token",
  component: function InviteRoute() {
    const { token } = inviteRoute.useParams();
    return <InvitePage token={token} />;
  },
});
// Consenso al collegamento di un'app con OAuth (server MCP): /autorizza?richiesta=<id> o ?errore=<codice>.
const ConsentPage = lazyRouteComponent(() => import("./pages/AppCollegate"), "ConsentPage");
const consentRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/autorizza",
  validateSearch: (s: Record<string, unknown>): { richiesta?: string; errore?: string; motivo?: string } => ({
    richiesta: typeof s.richiesta === "string" && s.richiesta ? s.richiesta : undefined,
    errore: typeof s.errore === "string" && s.errore ? s.errore : undefined,
    motivo: typeof s.motivo === "string" && s.motivo ? s.motivo : undefined,
  }),
  component: function ConsentRoute() {
    const { richiesta, errore, motivo } = consentRoute.useSearch();
    return <ConsentPage request={richiesta} error={errore} reason={motivo} />;
  },
});
const passwordRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/password/$token",
  component: function PasswordRoute() {
    const { token } = passwordRoute.useParams();
    return <PasswordPage token={token} />;
  },
});
const ModulesConfig = lazyRouteComponent(() => import("./pages/ModulesConfig"), "ModulesConfig");
const modulesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/moduli",
  component: ModulesConfig,
});
// Primo avvio guidato (proposta 7B): «Inizia da qui», modelli per tipo di azienda e cosa è applicato.
const AvvioPage = lazyRouteComponent(() => import("./pages/Avvio"), "AvvioPage");
const AVVIO_TABS = ["guida", "passi", "modelli", "applicato"] as const;
const avvioRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/avvio",
  validateSearch: (s: Record<string, unknown>): { tab?: (typeof AVVIO_TABS)[number] } => ({
    tab: AVVIO_TABS.includes(s.tab as (typeof AVVIO_TABS)[number]) ? (s.tab as (typeof AVVIO_TABS)[number]) : undefined,
  }),
  component: function AvvioRoute() {
    const { tab } = avvioRoute.useSearch();
    return <AvvioPage tab={tab ?? "passi"} />;
  },
});
// Ambiente di prova e promuovi (ondata 3): tenant di prova collegato, confronto e promozione.
const ProvaPage = lazyRouteComponent(() => import("./pages/Prova"), "ProvaPage");
const provaRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/prova",
  component: ProvaPage,
});
// Mappa d'insieme dei processi (ondata «semplicità»). La guida di avvio è una sola, «Inizia da qui»:
// il vecchio indirizzo del percorso guidato rimanda lì.
const MappaProcessi = lazyRouteComponent(() => import("./pages/MappaProcessi"), "MappaProcessi");
const guidaAdminRoutes = [
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/configurazione/percorso",
    beforeLoad: () => {
      throw redirect({ to: "/configurazione/avvio", search: { tab: "passi" } as never });
    },
  }),
  createRoute({ getParentRoute: () => rootRoute, path: "/mappa-processi", component: MappaProcessi }),
];
// Organizzazioni (tenant) dall'interfaccia, solo per il superamministratore dell'istanza.
const OrganizationsPage = lazyRouteComponent(() => import("./pages/Organizations"), "OrganizationsPage");
const organizationsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/piattaforma/organizzazioni",
  component: OrganizationsPage,
});
// Revisione degli accessi (docs/sviluppo/revisione-accessi.md): campagne, conti delle applicazioni,
// scadenze e «Le mie revisioni» per i revisori.
const ReviewsPage = lazyRouteComponent(() => import("./pages/access/ReviewsPage"), "ReviewsPage");
const CampaignPage = lazyRouteComponent(() => import("./pages/access/CampaignPage"), "CampaignPage");
const AppAccountsPage = lazyRouteComponent(() => import("./pages/access/AppAccountsPage"), "AppAccountsPage");
const MyReviewsPage = lazyRouteComponent(() => import("./pages/access/MyReviewsPage"), "MyReviewsPage");
const REVIEW_TABS = ["campagne", "applicazioni", "scadenze"] as const;
type ReviewTab = (typeof REVIEW_TABS)[number];
const accessReviewsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/revisioni-accessi",
  validateSearch: (s: Record<string, unknown>): { tab?: ReviewTab } => ({
    tab: REVIEW_TABS.includes(s.tab as ReviewTab) ? (s.tab as ReviewTab) : undefined,
  }),
  component: function AccessReviewsRoute() {
    const { tab } = accessReviewsRoute.useSearch();
    return <ReviewsPage tab={tab ?? "campagne"} />;
  },
});
const accessCampaignRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/revisioni-accessi/$number",
  component: function AccessCampaignRoute() {
    const { number } = accessCampaignRoute.useParams();
    return <CampaignPage key={number} number={number} />;
  },
});
const accessAppRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/revisioni-accessi/applicazioni/$app",
  component: function AccessAppRoute() {
    const { app } = accessAppRoute.useParams();
    return <AppAccountsPage key={app} app={app} />;
  },
});
const myReviewsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/revisioni-accessi",
  component: MyReviewsPage,
});
const accessReviewRoutes = [accessReviewsRoute, accessCampaignRoute, accessAppRoute, myReviewsRoute];
const accessRoutes = [
  organizationsRoute,
  adminRoute,
  auditRoute,
  modulesRoute,
  avvioRoute,
  provaRoute,
  webhooksRoute,
  inviteRoute,
  passwordRoute,
  consentRoute,
  ...accessReviewRoutes,
];
// Governance → Rischi e incidenti (piano, passo 20): cruscotto, registri e configurazione.
const RisksPage = lazyRouteComponent(() => import("./pages/Risks"), "RisksPage");
type RiskTabKey = "cruscotto" | "rischi" | "fornitori" | "entita" | "incidenti" | "configurazione";
export type RisksSearch = {
  tab?: RiskTabKey;
  q?: string;
  fase?: string;
  livello?: string;
  trattamento?: string;
  categoria?: string;
  oltre?: boolean;
  cerca?: string;
  tutti?: boolean;
  gravi?: boolean;
  segnala?: boolean;
  /** Elemento (progetto o richiesta) a cui il rischio nuovo si collega fin dall'inizio. */
  per?: string;
};
const RISK_TAB_KEYS: RiskTabKey[] = ["rischi", "fornitori", "entita", "incidenti", "configurazione"];
export const risksRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/rischi",
  // I filtri dei registri stanno nell'indirizzo: tornando «indietro» da un rischio o da un
  // incidente l'elenco è come lo si era lasciato. Rischi: q, fase («tutte» = nessun filtro di fase),
  // livello, trattamento, categoria, oltre; incidenti: cerca, tutti (anche i chiusi), gravi.
  validateSearch: (s: Record<string, unknown>): RisksSearch => ({
    tab: RISK_TAB_KEYS.includes(s.tab as RiskTabKey) ? (s.tab as RiskTabKey) : undefined,
    q: str(s.q),
    fase: str(s.fase),
    livello: str(s.livello),
    trattamento: str(s.trattamento),
    categoria: str(s.categoria),
    oltre: s.oltre === true || s.oltre === "true" || s.oltre === 1 ? true : undefined,
    cerca: str(s.cerca),
    tutti: s.tutti === true || s.tutti === "true" || s.tutti === 1 ? true : undefined,
    gravi: s.gravi === true || s.gravi === "true" || s.gravi === 1 ? true : undefined,
    segnala: s.segnala === true || s.segnala === "true" || s.segnala === 1 ? true : undefined,
    per: str(s.per),
  }),
  component: function RisksRoute() {
    const { tab } = risksRoute.useSearch();
    return <RisksPage tab={tab ?? "cruscotto"} />;
  },
});

// Vista di crisi dell'incidente (replica/usabilita.md, proposta 3): una pagina sola, telefono prima.
const IncidentCrisisPage = lazy(() =>
  import("./pages/IncidentCrisis").then((m) => ({ default: m.IncidentCrisisPage })),
);
const crisisRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/crisi/$key",
  component: function CrisisRoute() {
    const { key } = crisisRoute.useParams();
    return (
      <Suspense fallback={workLoading}>
        <IncidentCrisisPage key={key} refKey={key} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo

// Knowledge (piano, passo 19): Documenti, spazi con l'albero delle pagine, pagina con storia e
// editor. Si caricano alla prima visita; vista, versioni e confronto stanno nella query.
const KnowledgeHome = lazyRouteComponent(() => import("./pages/Knowledge"), "KnowledgeHome");
const KnowledgeSpace = lazy(() => import("./pages/Knowledge").then((m) => ({ default: m.SpacePage })));
const KnowledgeSettings = lazy(() => import("./pages/Knowledge").then((m) => ({ default: m.SpaceSettings })));
const KnowledgePage = lazy(() => import("./pages/Knowledge").then((m) => ({ default: m.KnowledgePage })));
const PrivateEditor = lazyRouteComponent(() => withTexts("editor", import("./pages/KnowledgeEditor")), "PrivateEditor");
const GlobalSearch = lazyRouteComponent(() => import("./pages/GlobalSearch"), "GlobalSearch");
const globalSearchRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/cerca",
  validateSearch: (s: Record<string, unknown>) => ({ q: testo(s.q), tipo: testo(s.tipo) }),
  component: function SearchRoute() {
    return (
      <Suspense fallback={eaLoading}>
        <GlobalSearch {...globalSearchRoute.useSearch()} />
      </Suspense>
    );
  },
});

const kbDraftRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/documenti/bozze/$id",
  component: function DraftRoute() {
    const { id } = kbDraftRoute.useParams();
    return <PrivateEditor key={id} id={id} />;
  },
});
const kbHomeRoute = createRoute({ getParentRoute: () => rootRoute, path: "/documenti", component: KnowledgeHome });
const kbSpaceRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/documenti/spazi/$space",
  validateSearch: (s: Record<string, unknown>): { q?: string } => ({ q: str(s.q) }),
  component: function KnowledgeSpaceRoute() {
    const { space } = kbSpaceRoute.useParams();
    const { q } = kbSpaceRoute.useSearch();
    const navigate = kbSpaceRoute.useNavigate();
    return (
      <Suspense fallback={workLoading}>
        <KnowledgeSpace
          key={space}
          spaceKey={space}
          q={q}
          onSearch={(t) => navigate({ search: { q: t || undefined }, replace: true })}
        />
      </Suspense>
    );
  },
});
const kbSettingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/documenti/spazi/$space/impostazioni",
  component: function KnowledgeSettingsRoute() {
    const { space } = kbSettingsRoute.useParams();
    return (
      <Suspense fallback={workLoading}>
        <KnowledgeSettings key={space} spaceKey={space} />
      </Suspense>
    );
  },
});
type KbPageSearch = { vista?: "storia" | "modifica"; v?: number; da?: number; a?: number; approvata?: boolean };
const num = (v: unknown) => {
  const n = typeof v === "number" ? v : typeof v === "string" ? Number(v) : NaN;
  return Number.isInteger(n) && n > 0 ? n : undefined;
};
const kbPageRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/documenti/$key",
  validateSearch: (s: Record<string, unknown>): KbPageSearch => ({
    vista: s.vista === "storia" || s.vista === "modifica" ? s.vista : undefined,
    v: num(s.v),
    da: num(s.da),
    a: num(s.a),
    approvata:
      s.approvata === true || s.approvata === "true"
        ? true
        : s.approvata === false || s.approvata === "false"
          ? false
          : undefined,
  }),
  component: function KnowledgePageRoute() {
    const { key } = kbPageRoute.useParams();
    const search = kbPageRoute.useSearch();
    const navigate = kbPageRoute.useNavigate();
    return (
      <Suspense fallback={workLoading}>
        <KnowledgePage key={key} pageKey={key} search={search} onSearch={(s) => navigate({ search: s })} />
      </Suspense>
    );
  },
});
// Modelli comuni a tutti gli spazi (quinta ondata): dalla pagina Impostazioni, anche per chi ha solo
// l'area «Documenti».
const ModelliComuniPage = lazyRouteComponent(() => import("./pages/ModelliComuni"), "ModelliComuniPage");
const kbCommonTemplatesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/documenti/modelli-comuni",
  component: ModelliComuniPage,
});
const knowledgeRoutes = [kbHomeRoute, kbDraftRoute, kbCommonTemplatesRoute, kbSpaceRoute, kbSettingsRoute, kbPageRoute];
// Architettura enterprise (piano, passo 20): mappa del grafo, capability, dipendenze,
// razionalizzazione e diagrammi. Si caricano alla prima visita.
const EaMapPage = lazy(() => import("./pages/ea/MapPage").then((m) => ({ default: m.MapPage })));
const EaCapabilityPage = lazy(() => import("./pages/ea/CapabilityPage").then((m) => ({ default: m.CapabilityPage })));
const EaDependenciesPage = lazy(() =>
  import("./pages/ea/DependenciesPage").then((m) => ({ default: m.DependenciesPage })),
);
const EaRationalizationPage = lazy(() =>
  import("./pages/ea/RationalizationPage").then((m) => ({ default: m.RationalizationPage })),
);
const EaSettingsPage = lazy(() => import("./pages/ea/SettingsPage").then((m) => ({ default: m.SettingsPage })));
const EaDiagramsPage = lazy(() => import("./pages/ea/DiagramsPage").then((m) => ({ default: m.DiagramsPage })));
const EaDiagramPage = lazy(() => import("./pages/ea/DiagramsPage").then((m) => ({ default: m.DiagramPage })));
const eaLoading = <Loading className="px-4 py-6 text-muted md:px-7" />;
const eaMapRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/architettura/mappa",
  validateSearch: (s: Record<string, unknown>): { nodo?: string } => ({
    nodo: typeof s.nodo === "string" && s.nodo ? s.nodo : undefined,
  }),
  component: function EaMapRoute() {
    const { nodo } = eaMapRoute.useSearch();
    return (
      <Suspense fallback={eaLoading}>
        <EaMapPage focus={nodo} />
      </Suspense>
    );
  },
});
const eaPage = <P extends string>(path: P, Page: React.LazyExoticComponent<() => React.JSX.Element>) =>
  // i18n-ok: codice TypeScript letto come testo
  createRoute({
    getParentRoute: () => rootRoute,
    path,
    component: function EaRoute() {
      return (
        <Suspense fallback={eaLoading}>
          <Page />
        </Suspense>
      );
    },
  }); // i18n-ok: codice TypeScript letto come testo
const eaCapabilityRoute = eaPage("/architettura/capability", EaCapabilityPage);
const eaDependenciesRoute = eaPage("/architettura/dipendenze", EaDependenciesPage);
const eaRationalizationRoute = eaPage("/architettura/razionalizzazione", EaRationalizationPage);
const eaDiagramsRoute = eaPage("/architettura/diagrammi", EaDiagramsPage);
const eaSettingsRoute = eaPage("/architettura/impostazioni", EaSettingsPage);
const eaDiagramRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/architettura/diagrammi/$id",
  component: function EaDiagramRoute() {
    const { id } = eaDiagramRoute.useParams();
    return (
      <Suspense fallback={eaLoading}>
        <EaDiagramPage id={id} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
const eaRoutes = [
  eaMapRoute,
  eaCapabilityRoute,
  eaDependenciesRoute,
  eaRationalizationRoute,
  eaDiagramsRoute,
  eaDiagramRoute,
  eaSettingsRoute,
];
// Continuità operativa (docs/sviluppo/continuita.md): scheda di Architettura, BIA, piano dei test e configurazione.
const ContinuityPage = lazy(() =>
  import("./pages/continuita/ContinuityPage").then((m) => ({ default: m.ContinuityPage })),
); // i18n-ok: codice TypeScript letto come testo
const BiaListPage = lazy(() => import("./pages/continuita/BiaListPage").then((m) => ({ default: m.BiaListPage }))); // i18n-ok: codice TypeScript letto come testo
const TestPlanPage = lazy(() => import("./pages/continuita/TestPlanPage").then((m) => ({ default: m.TestPlanPage }))); // i18n-ok: codice TypeScript letto come testo
const ContinuityConfigPage = lazy(() =>
  import("./pages/continuita/ContinuityConfigPage").then((m) => ({ default: m.ContinuityConfigPage })),
); // i18n-ok: codice TypeScript letto come testo
const continuityRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/architettura/continuita",
  validateSearch: (s: Record<string, unknown>): { capability?: string; team?: string; tipo?: string } => ({
    capability: str(s.capability),
    team: str(s.team),
    tipo: str(s.tipo),
  }),
  component: function ContinuityRoute() {
    const search = continuityRoute.useSearch();
    return (
      <Suspense fallback={eaLoading}>
        <ContinuityPage search={search} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
const continuityBiaRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/architettura/continuita/bia",
  validateSearch: (s: Record<string, unknown>): { capability?: string } => ({ capability: str(s.capability) }),
  component: function ContinuityBiaRoute() {
    const { capability } = continuityBiaRoute.useSearch();
    return (
      <Suspense fallback={eaLoading}>
        <BiaListPage capability={capability} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
const continuityTestsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/architettura/continuita/test",
  validateSearch: (s: Record<string, unknown>): { anno?: number; riga?: string } => {
    const y = num(s.anno);
    return { anno: y && y >= 2000 && y <= 2100 ? y : undefined, riga: str(s.riga) };
  },
  component: function ContinuityTestsRoute() {
    const search = continuityTestsRoute.useSearch();
    return (
      <Suspense fallback={eaLoading}>
        <TestPlanPage search={search} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
const continuityConfigRoute = eaPage("/configurazione/continuita", ContinuityConfigPage);
// «/continuita» non è una pagina: chi la scrive a mano (o la trova in una nota) arriva alla scheda vera.
const continuityAliasRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/continuita",
  beforeLoad: () => {
    throw redirect({ to: "/architettura/continuita" });
  },
}); // i18n-ok: codice TypeScript letto come testo
const continuityRoutes = [
  continuityRoute,
  continuityBiaRoute,
  continuityTestsRoute,
  continuityConfigRoute,
  continuityAliasRoute,
];

// Gestione dei test (docs/sviluppo/test-management.md): piano dei test, cicli, esecuzione e configurazione.
const TestPlanPageTM = lazy(() => import("./pages/test/TestPlanPage").then((m) => ({ default: m.TestPlanPage }))); // i18n-ok: codice TypeScript letto come testo
const testPlanRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/test",
  validateSearch: (s: Record<string, unknown>): { spazio?: string; cartella?: string; q?: string } => ({
    spazio: str(s.spazio),
    cartella: str(s.cartella),
    q: str(s.q),
  }),
  component: function TestPlanRoute() {
    const search = testPlanRoute.useSearch();
    return (
      <Suspense fallback={eaLoading}>
        <TestPlanPageTM search={search} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
const CyclesPageTM = lazy(() => import("./pages/test/CyclesPage").then((m) => ({ default: m.CyclesPage }))); // i18n-ok: codice TypeScript letto come testo
const CyclePageTM = lazy(() => import("./pages/test/CyclePage").then((m) => ({ default: m.CyclePage }))); // i18n-ok: codice TypeScript letto come testo
const RunPageTM = lazy(() => import("./pages/test/RunPage").then((m) => ({ default: m.RunPage }))); // i18n-ok: codice TypeScript letto come testo
const testCyclesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/test/cicli",
  validateSearch: (
    s: Record<string, unknown>,
  ): {
    stato?: string;
    q?: string;
    tipo?: string;
    app?: string;
    change?: string;
    versione?: string;
    progetto?: string;
  } => ({
    stato: str(s.stato),
    q: str(s.q),
    tipo: str(s.tipo),
    app: str(s.app),
    change: str(s.change),
    versione: str(s.versione),
    progetto: str(s.progetto),
  }),
  component: function TestCyclesRoute() {
    const search = testCyclesRoute.useSearch();
    return (
      <Suspense fallback={eaLoading}>
        <CyclesPageTM search={search} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
const testCycleRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/test/cicli/$id",
  component: function TestCycleRoute() {
    const { id } = testCycleRoute.useParams();
    return (
      <Suspense fallback={eaLoading}>
        <CyclePageTM id={id} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
const testRunRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/test/esecuzioni/$id",
  component: function TestRunRoute() {
    const { id } = testRunRoute.useParams();
    return (
      <Suspense fallback={eaLoading}>
        <RunPageTM id={id} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
const TestConfigPageTM = lazy(() => import("./pages/test/TestConfigPage").then((m) => ({ default: m.TestConfigPage }))); // i18n-ok: codice TypeScript letto come testo
const testConfigRoute = eaPage("/configurazione/test", TestConfigPageTM);
const MigrationPageTM = lazy(() => import("./pages/test/MigrationPage").then((m) => ({ default: m.MigrationPage }))); // i18n-ok: codice TypeScript letto come testo
const testMigrationRoute = eaPage("/test/migrazione", MigrationPageTM);
// Test di sicurezza pianificati (modulo DevSecOps): scadenze ed elenco, scheda del test, configurazione.
const SicurezzaElencoPage = lazy(() =>
  import("./pages/sicurezza/TestSicurezzaElenco").then((m) => ({ default: m.TestSicurezzaElenco })),
); // i18n-ok: codice TypeScript letto come testo
const SicurezzaPage = lazy(() =>
  import("./pages/sicurezza/TestSicurezza").then((m) => ({ default: m.TestSicurezzaPage })),
); // i18n-ok: codice TypeScript letto come testo
const SicurezzaConfigPage = lazy(() =>
  import("./pages/sicurezza/TestSicurezzaConfig").then((m) => ({ default: m.TestSicurezzaConfig })),
); // i18n-ok: codice TypeScript letto come testo
const sicurezzaElencoRoute = eaPage("/sicurezza/test", SicurezzaElencoPage);
const sicurezzaTestRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/sicurezza/test/$key",
  component: function SicurezzaTestRoute() {
    const { key } = sicurezzaTestRoute.useParams();
    return (
      <Suspense fallback={eaLoading}>
        <SicurezzaPage refKey={key} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
const sicurezzaConfigRoute = eaPage("/configurazione/sicurezza-test", SicurezzaConfigPage);
const sicurezzaRoutes = [sicurezzaElencoRoute, sicurezzaTestRoute, sicurezzaConfigRoute];

const testingRoutes = [
  testPlanRoute,
  testCyclesRoute,
  testCycleRoute,
  testRunRoute,
  testConfigRoute,
  testMigrationRoute,
];

// DevSecOps: connettore GitHub e profili di pipeline (Configurazione → Integrazioni → GitHub).
const GitHubPage = lazyRouteComponent(() => withTexts("integrations", import("./pages/GitHub")), "GitHubPage");
type GitHubTabKey = "integrazioni" | "repository" | "profili" | "sincronizzazioni";
const GITHUB_TAB_KEYS: GitHubTabKey[] = ["integrazioni", "repository", "profili", "sincronizzazioni"];
export const githubRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/integrazioni/github",
  validateSearch: (
    s: Record<string, unknown>,
  ): { tab?: GitHubTabKey; sel?: string; integrazione?: string; app?: string; motivo?: string; tipo?: string } => ({
    tab: GITHUB_TAB_KEYS.includes(s.tab as GitHubTabKey) ? (s.tab as GitHubTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
    integrazione: typeof s.integrazione === "string" && s.integrazione ? s.integrazione : undefined,
    // Ritorno da GitHub dopo la creazione o l'installazione di una App (manifest.go).
    app: s.app === "installata" || s.app === "errore" ? s.app : undefined,
    motivo: typeof s.motivo === "string" && s.motivo ? s.motivo.slice(0, 300) : undefined,
    tipo: s.tipo === "read" || s.tipo === "actions" ? s.tipo : undefined,
  }),
  component: function GitHubRoute() {
    const { tab, sel, integrazione, app, motivo, tipo } = githubRoute.useSearch();
    // Al ritorno da GitHub si apre il pannello dell'integrazione appena collegata.
    const open = sel ?? (app && tab === undefined ? integrazione : undefined);
    return <GitHubPage tab={tab ?? "integrazioni"} sel={open} integration={integrazione} ret={{ app, motivo, tipo }} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// DevSecOps: connettore GitLab (Configurazione → Integrazioni → GitLab).
const GitLabPage = lazyRouteComponent(() => withTexts("integrations", import("./pages/GitLab")), "GitLabPage");
type GitLabTabKey = "integrazioni" | "progetti" | "profili" | "sincronizzazioni";
const GITLAB_TAB_KEYS: GitLabTabKey[] = ["integrazioni", "progetti", "profili", "sincronizzazioni"];
export const gitlabRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/integrazioni/gitlab",
  validateSearch: (s: Record<string, unknown>): { tab?: GitLabTabKey; sel?: string; integrazione?: string } => ({
    tab: GITLAB_TAB_KEYS.includes(s.tab as GitLabTabKey) ? (s.tab as GitLabTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
    integrazione: typeof s.integrazione === "string" && s.integrazione ? s.integrazione : undefined,
  }),
  component: function GitLabRoute() {
    const { tab, sel, integrazione } = gitlabRoute.useSearch();
    return <GitLabPage tab={tab ?? "integrazioni"} sel={sel} integration={integrazione} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// DevSecOps: connettore Gitea (Configurazione → Integrazioni → Gitea).
const GiteaPage = lazyRouteComponent(() => withTexts("integrations", import("./pages/Gitea")), "GiteaPage");
type GiteaTabKey = "integrazioni" | "repository" | "profili" | "sincronizzazioni";
const GITEA_TAB_KEYS: GiteaTabKey[] = ["integrazioni", "repository", "profili", "sincronizzazioni"];
export const giteaRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/integrazioni/gitea",
  validateSearch: (s: Record<string, unknown>): { tab?: GiteaTabKey; sel?: string; integrazione?: string } => ({
    tab: GITEA_TAB_KEYS.includes(s.tab as GiteaTabKey) ? (s.tab as GiteaTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
    integrazione: typeof s.integrazione === "string" && s.integrazione ? s.integrazione : undefined,
  }),
  component: function GiteaRoute() {
    const { tab, sel, integrazione } = giteaRoute.useSearch();
    return <GiteaPage tab={tab ?? "integrazioni"} sel={sel} integration={integrazione} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// DevSecOps: connettore ServiceNow in sola lettura (Configurazione → Integrazioni → ServiceNow).
const ServiceNowPage = lazyRouteComponent(() => import("./pages/ServiceNow"), "ServiceNowPage");
type ServiceNowTabKey = "integrazioni" | "servizi" | "incidenti" | "sincronizzazioni";
const SERVICENOW_TAB_KEYS: ServiceNowTabKey[] = ["integrazioni", "servizi", "incidenti", "sincronizzazioni"];
export const servicenowRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/integrazioni/servicenow",
  validateSearch: (s: Record<string, unknown>): { tab?: ServiceNowTabKey; sel?: string; integrazione?: string } => ({
    tab: SERVICENOW_TAB_KEYS.includes(s.tab as ServiceNowTabKey) ? (s.tab as ServiceNowTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
    integrazione: typeof s.integrazione === "string" && s.integrazione ? s.integrazione : undefined,
  }),
  component: function ServiceNowRoute() {
    const { tab, sel, integrazione } = servicenowRoute.useSearch();
    return <ServiceNowPage tab={tab ?? "integrazioni"} sel={sel} integration={integrazione} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// DevSecOps: connettore ALM / Quality Center in sola lettura (Configurazione → Integrazioni → ALM).
const AlmPage = lazyRouteComponent(() => import("./pages/Alm"), "AlmPage");
type AlmTabKey = "integrazioni" | "unita" | "testset" | "sincronizzazioni";
const ALM_TAB_KEYS: AlmTabKey[] = ["integrazioni", "unita", "testset", "sincronizzazioni"];
export const almRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/integrazioni/alm",
  validateSearch: (s: Record<string, unknown>): { tab?: AlmTabKey; sel?: string; integrazione?: string } => ({
    tab: ALM_TAB_KEYS.includes(s.tab as AlmTabKey) ? (s.tab as AlmTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
    integrazione: typeof s.integrazione === "string" && s.integrazione ? s.integrazione : undefined,
  }),
  component: function AlmRoute() {
    const { tab, sel, integrazione } = almRoute.useSearch();
    return <AlmPage tab={tab ?? "integrazioni"} sel={sel} integration={integrazione} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// DevSecOps: connettore SonarQube in sola lettura (Configurazione → Integrazioni → SonarQube).
const SonarPage = lazyRouteComponent(() => import("./pages/Sonar"), "SonarPage");
type SonarTabKey = "integrazioni" | "progetti" | "sincronizzazioni";
const SONAR_TAB_KEYS: SonarTabKey[] = ["integrazioni", "progetti", "sincronizzazioni"];
export const sonarRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/integrazioni/sonar",
  validateSearch: (s: Record<string, unknown>): { tab?: SonarTabKey; sel?: string; integrazione?: string } => ({
    tab: SONAR_TAB_KEYS.includes(s.tab as SonarTabKey) ? (s.tab as SonarTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
    integrazione: typeof s.integrazione === "string" && s.integrazione ? s.integrazione : undefined,
  }),
  component: function SonarRoute() {
    const { tab, sel, integrazione } = sonarRoute.useSearch();
    return <SonarPage tab={tab ?? "integrazioni"} sel={sel} integration={integrazione} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// Conformità (piano, passo 20): Governance → Conformità, caricata alla prima visita. Scheda,
// normativa, requisito aperto, perimetro e stato delle evidenze stanno nella query.
const CompliancePage = lazy(() => import("./pages/Compliance").then((m) => ({ default: m.Compliance }))); // i18n-ok: codice TypeScript letto come testo
const COMPLIANCE_TAB_KEYS = [
  "panoramica",
  "normative",
  "applicazioni",
  "controlli",
  "mappatura",
  "evidenze",
  "cataloghi",
  "regole",
] as const;
type ComplianceTabKey = (typeof COMPLIANCE_TAB_KEYS)[number];
export const complianceRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/conformita",
  validateSearch: (
    s: Record<string, unknown>,
  ): { tab?: ComplianceTabKey; normativa?: string; perimetro?: string; stato?: string; requisito?: string } => ({
    tab: COMPLIANCE_TAB_KEYS.includes(s.tab as ComplianceTabKey) ? (s.tab as ComplianceTabKey) : undefined,
    normativa: str(s.normativa),
    perimetro: str(s.perimetro),
    stato: str(s.stato),
    requisito: str(s.requisito),
  }),
  component: function ComplianceRoute() {
    const search = complianceRoute.useSearch();
    return (
      <Suspense fallback={workLoading}>
        <CompliancePage search={search} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
// Spazio dell'auditor (ondata 3, C6): incarico, avanzamento, campioni, richieste e rilievi.
const AuditSpace = lazyRouteComponent(() => import("./pages/AuditSpace"), "AuditSpace");
export const auditSpaceRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/audit-spazio",
  validateSearch: (s: Record<string, unknown>): { incarico?: string } => ({ incarico: str(s.incarico) }),
  component: function AuditSpaceRoute() {
    const { incarico } = auditSpaceRoute.useSearch();
    return <AuditSpace incarico={incarico} />;
  },
}); // i18n-ok: codice TypeScript letto come testo
// Vista DPO (ondata 3): trattamenti, DPIA, violazioni dei dati e flussi; si carica alla prima visita.
const PrivacyPage = lazy(() =>
  withTexts("privacy", import("./pages/Privacy")).then((m) => ({ default: m.PrivacyPage })),
); // i18n-ok: codice TypeScript letto come testo
const PRIVACY_TABS = ["trattamenti", "dpia", "violazioni", "flussi"] as const;
export const privacyRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/privacy",
  validateSearch: (s: Record<string, unknown>): { scheda?: (typeof PRIVACY_TABS)[number] } => ({
    scheda: PRIVACY_TABS.includes(s.scheda as (typeof PRIVACY_TABS)[number])
      ? (s.scheda as (typeof PRIVACY_TABS)[number])
      : undefined,
  }),
  component: function PrivacyRoute() {
    const { scheda } = privacyRoute.useSearch();
    return (
      <Suspense fallback={workLoading}>
        <PrivacyPage tab={scheda ?? "panoramica"} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
const grcRoutes = [complianceRoute, auditSpaceRoute, privacyRoute];
// Import di progetti da Jira, YouTrack e CSV (docs/import.md); si carica alla prima visita.
const ImportHub = lazyRouteComponent(() => withTexts("imports", import("./pages/ImportHub")), "ImportHub");
const IMPORT_WHAT = ["lavoro", "applicazioni", "costi", "organizzazione"] as const;
export const importRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/configurazione/import",
  validateSearch: (s: Record<string, unknown>): { run?: string; cosa?: (typeof IMPORT_WHAT)[number] } => ({
    run: typeof s.run === "string" && s.run ? s.run : undefined,
    cosa: IMPORT_WHAT.find((k) => k === s.cosa),
  }),
  component: function ImportRoute() {
    const { run, cosa } = importRoute.useSearch();
    return <ImportHub runId={run} cosa={cosa} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// Liste con filtri visuali, viste salvate e tabella generica: impatti, applicazioni, asset,
// rischi, incidenti, controlli, documenti (piano, passo 16; pages/Lists.tsx).
// Indice degli elenchi (menu snello): la voce «Elenchi» del menu porta qui.
const listsIndexRoute = createRoute({ getParentRoute: () => rootRoute, path: "/elenco", component: ListsIndex }); // i18n-ok: codice TypeScript letto come testo
export const listRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/elenco/$lista",
  validateSearch: validateListSearch,
  component: Lists,
}); // i18n-ok: codice TypeScript letto come testo

// Progetti (replica/progetti.md, passi 1 e 2): elenco, nuovo progetto, piano a tutta pagina, impostazioni.
const ProjectsPage = lazyRouteComponent(() => import("./pages/progetti/ProjectsList"), "ProjectsPage");
const NewProjectPage = lazyRouteComponent(() => import("./pages/progetti/ProjectsList"), "NewProjectPage");
const ProjectPlanRoute = lazyRouteComponent(() => import("./pages/progetti/ProjectPlan"), "ProjectPlanRoute");
const ProjectSettingsPage = lazyRouteComponent(() => import("./pages/progetti/ProjectSettings"), "ProjectSettingsPage");
const PianoDocConfigPage = lazyRouteComponent(
  () => import("./pages/progetti/PianoDocumentaleConfig"),
  "PianoDocumentaleConfigPage",
);
const ModelliPianoPage = lazyRouteComponent(() => import("./pages/progetti/ModelliPianoConfig"), "ModelliPianoPage");
const ConfigProgettoPage = lazyRouteComponent(() => import("./pages/ConfigProgetto"), "ConfigProgetto");
const FascicoloPage = lazyRouteComponent(() => import("./pages/progetti/Fascicolo"), "FascicoloPage");
const DocumentoStampaPage = lazyRouteComponent(() => import("./pages/progetti/Fascicolo"), "DocumentoStampaPage");
// Rimando: /progetti/PRJ-5 porta alla pagina vera del progetto (P13).
const progettoRimandoRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/progetti/$key",
  beforeLoad: ({ params }) => {
    throw redirect({ to: "/e/$key", params: { key: params.key } });
  },
}); // i18n-ok: codice TypeScript letto come testo
const projectRoutes = [
  createRoute({ getParentRoute: () => rootRoute, path: "/configurazione/progetto", component: ConfigProgettoPage }), // i18n-ok: codice TypeScript letto come testo
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/configurazione/piano-documentale",
    component: PianoDocConfigPage,
  }), // i18n-ok: codice TypeScript letto come testo
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/configurazione/modelli-di-piano",
    component: ModelliPianoPage,
  }), // i18n-ok: codice TypeScript letto come testo
  createRoute({ getParentRoute: () => rootRoute, path: "/progetti/$key/fascicolo", component: FascicoloPage }), // i18n-ok: codice TypeScript letto come testo
  createRoute({ getParentRoute: () => rootRoute, path: "/documenti/stampa/$key", component: DocumentoStampaPage }), // i18n-ok: codice TypeScript letto come testo
  createRoute({ getParentRoute: () => rootRoute, path: "/progetti", component: ProjectsPage }), // i18n-ok: codice TypeScript letto come testo
  createRoute({ getParentRoute: () => rootRoute, path: "/progetti/nuovo", component: NewProjectPage }), // i18n-ok: codice TypeScript letto come testo
  createRoute({ getParentRoute: () => rootRoute, path: "/progetti/$key/piano", component: ProjectPlanRoute }), // i18n-ok: codice TypeScript letto come testo
  progettoRimandoRoute,
  createRoute({ getParentRoute: () => rootRoute, path: "/configurazione/progetti", component: ProjectSettingsPage }), // i18n-ok: codice TypeScript letto come testo
];

// AI (replica/ai.md, ondata 1): impostazioni e consumo, per chi amministra l'organizzazione.
const AiConfigPage = lazyRouteComponent(() => import("./pages/AiConfig"), "AiConfig");
const AiUsagePage = lazyRouteComponent(() => import("./pages/AiUsage"), "AiUsage");
const aiRoutes = [
  createRoute({ getParentRoute: () => rootRoute, path: "/configurazione/ai", component: AiConfigPage }), // i18n-ok: codice TypeScript letto come testo
  createRoute({ getParentRoute: () => rootRoute, path: "/configurazione/ai/consumo", component: AiUsagePage }), // i18n-ok: codice TypeScript letto come testo
];

export const router = createRouter({
  routeTree: rootRoute.addChildren([
    indexRoute,
    listRoute,
    listsIndexRoute,
    requestsRoute,
    newRequestRoute,
    inboxRoute,
    stuckApprovalsRoute,
    todoRoute,
    processesRoute,
    processRoute,
    automazioniRoute,
    architectureRoute,
    roadmapRoute,
    planRoute,
    notificationsRoute,
    profileRoute,
    discoveryRoute,
    wikiRoute,
    wikiPageRoute,
    ...portfolioRoutes,
    financeRoute,
    budgetRoute,
    orgConfigRoute,
    calendariRoute,
    criticalityConfigRoute,
    modelliStandardRoute,
    indicatoriRoute,
    indicatoriConfigRoute,
    monitoraggioRoute,
    ...reviewRoutes,
    ...elementRoutes,
    ...workRoutes,
    ...tempoRoutes,
    ...progressRoutes,
    ...fornitoriRoutes,
    ...requirementRoutes,
    ...accessRoutes,
    githubRoute,
    gitlabRoute,
    giteaRoute,
    servicenowRoute,
    almRoute,
    sonarRoute,
    ...devsecopsRoutes,
    ...vulnerabilityRoutes,
    ...pipelineRoutes,
    globalSearchRoute,
    ...knowledgeRoutes,
    ...eaRoutes,
    ...continuityRoutes,
    ...testingRoutes,
    ...sicurezzaRoutes,
    risksRoute,
    crisisRoute,
    ...grcRoutes,
    importRoute,
    configHomeRoute,
    ...guidaAdminRoutes,
    coinvolgiRoute,
    azioneRoute,
    ...projectRoutes,
    ...aiRoutes,
  ]),
  defaultPreload: "intent",
  defaultNotFoundComponent: NotFound,
  scrollRestoration: scorrimentoDaGestire,
}); // i18n-ok: codice TypeScript letto come testo

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
