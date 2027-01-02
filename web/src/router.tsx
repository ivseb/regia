import { withTexts } from "./i18n/core";
import { validDay } from "./lib/badSearch";
import { createRootRoute, createRoute, createRouter, redirect } from "@tanstack/react-router";
import { Root, useMe } from "./shell";
import { reads } from "./lib/reads";
import { ElementOrElsewhere } from "./components/otherOrganizations";
import { scrollingToHandle } from "./lib/scroll";
import { lazyRouteComponent, useNavigate, useSearch } from "@tanstack/react-router";
import { SCHEDE_VULN, type VulnCard } from "./pages/vulnerabilities/vulnConfigTabs";
import { lazy, Suspense } from "react";
import { searchFlag, searchText, validateListSearch, type ListSearch, TAB_KEYS, type TabKey } from "./routeSearch";
import { validatePosture } from "./lib/posture";
import { validateLinks } from "./lib/connections";
import { validateReach } from "./lib/reach";
import { validateActions } from "./lib/actions";
import { validatePipelines } from "./lib/pipelines";
import { validateExternals } from "./lib/externals";
import { validateFleet } from "./lib/fleet";
import { NotFound } from "./components/NotFound";
import { PERIODI, SOLO, type DashboardSearch } from "./lib/dashboard";
import { isAction } from "./pages/guided/readyActionsModel";
import { Loading } from "./components/ui";
import type { Me } from "./api";
import type { OversightSearch } from "./pages/oversight/Oversight";
import { queryClient } from "./session";
import { validateChart } from "./lib/charts";
import { validateHome } from "./lib/home";
import { Landing, startPath } from "./pages/todo/landing";

const Requests = lazyRouteComponent(() => import("./pages/demand/Requests"), "Requests");
const NewRequest = lazyRouteComponent(() => import("./pages/demand/NewRequest"), "NewRequest");
const Inbox = lazyRouteComponent(() => import("./pages/todo/Inbox"), "Inbox");
const StalledApprovals = lazyRouteComponent(() => import("./pages/approvals/StalledApprovals"), "StalledApprovals");
const TodoBanner = lazyRouteComponent(() => import("./pages/todo/TodoBanner"), "TodoBanner");
const ProcessDetail = lazyRouteComponent(() => import("./pages/processes/Processes"), "ProcessDetail");
const Processes = lazyRouteComponent(() => import("./pages/processes/Processes"), "Processes");
const Architecture = lazyRouteComponent(() => import("./pages/ea/Architecture"), "Architecture");
const PlanPage = lazyRouteComponent(() => import("./pages/projects/Plan"), "PlanPage");
const Roadmap = lazyRouteComponent(() => import("./pages/programs/Roadmap"), "Roadmap");
const Notifications = lazyRouteComponent(() => import("./pages/todo/Notifications"), "Notifications");
const Profile = lazyRouteComponent(() => import("./pages/auth/Profile"), "Profile");
const ElementPage = lazyRouteComponent(() => import("./pages/elements/ElementPage"), "ElementPage");
const Lists = lazyRouteComponent(() => import("./pages/elements/Lists"), "Lists");
const ListsIndex = lazyRouteComponent(() => import("./pages/elements/ListsIndex"), "ListsIndex");
const DaFare = lazyRouteComponent(() => import("./pages/todo/DaFare"), "DaFare");
const HomePage = lazyRouteComponent(() => import("./pages/home/Home"), "Home");
const MyCharts = lazyRouteComponent(() => import("./pages/charts/MyCharts"), "MyCharts");
const ChartEditor = lazyRouteComponent(() => import("./pages/charts/ChartEditor"), "ChartEditor");
const Governance = lazyRouteComponent(() => import("./pages/committees/Governance"), "Governance");
const MeetingPage = lazyRouteComponent(() => import("./pages/committees/Governance"), "MeetingPage");

const rootRoute = createRootRoute({ component: Root });

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  // Ognuno parte dal proprio lavoro (landing.tsx): chi ha una vista dalla pagina iniziale, il revisore dal
  // suo spazio, gli altri da «Da fare». Senza sessione si resta qui: dopo l'accesso decide Partenza.
  beforeLoad: async () => {
    const to = await startPath(queryClient.getQueryData<Me>(["me"]));
    if (to) throw redirect({ to: to as never });
  },
  component: Landing,
});

// q: query; sel: anteprima; vista: lista o tabella; v: vista salvata; g: raggruppamento
// (piano, passo 16; views/ElementList.tsx).
export type RequestsSearch = ListSearch;

export const requestsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/requests",
  validateSearch: validateListSearch,
  component: Requests,
});

const newRequestRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/requests/new",
  component: NewRequest,
});
const inboxRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/approvals",
  component: () => (
    <>
      <TodoBanner />
      <Inbox />
    </>
  ),
});
// Approvazioni ferme: le richieste aperte degli iter che chi guarda amministra (engine/approval/stalled.go).
const stuckApprovalsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/approvals/stalled",
  component: StalledApprovals,
});
// «Da fare»: la pagina unica di ciò che aspetta la persona; le vecchie code rimandano qui.
const todoRoute = createRoute({ getParentRoute: () => rootRoute, path: "/todo", component: DaFare });

// La pagina iniziale con le viste per attività, e i grafici che ognuno si fa.
const homeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/home",
  validateSearch: validateHome,
  component: function HomeRoute() {
    const { view } = homeRoute.useSearch();
    const navigate = homeRoute.useNavigate();
    return <HomePage view={view} onView={(v) => void navigate({ search: { view: v } })} />;
  },
});
const chartsRoute = createRoute({ getParentRoute: () => rootRoute, path: "/charts", component: MyCharts });
const chartRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/charts/new",
  validateSearch: validateChart,
  component: function ChartRoute() {
    const search = chartRoute.useSearch();
    const navigate = chartRoute.useNavigate();
    return <ChartEditor key={search.v ?? ""} search={search} onSearch={(s) => void navigate({ search: s })} />;
  },
});

const roadmapRoute = createRoute({ getParentRoute: () => rootRoute, path: "/roadmap", component: Roadmap });
const planRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/requests/$key/plan",
  component: function PlanRoute() {
    const { key } = planRoute.useParams();
    return <PlanPage key={key} requestKey={key} />;
  },
});

type ArchTab = "asset" | "applications" | "team";
const architectureRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/architecture",
  // ?create apre il modulo di «Nuova applicazione» nell'elenco.
  validateSearch: (s: Record<string, unknown>): { tab?: ArchTab; create?: boolean } => ({
    tab: s.tab === "applications" || s.tab === "team" || s.tab === "asset" ? s.tab : undefined,
    create: searchFlag(s.create),
  }),
  component: function ArchitecturePage() {
    const { tab, create } = architectureRoute.useSearch();
    return <Architecture tab={tab} create={create} />;
  },
});

const processesRoute = createRoute({ getParentRoute: () => rootRoute, path: "/processes", component: Processes });
// Automazioni: impostazioni dell'organizzazione e registro delle esecuzioni (process.admin).
const AutomazioniPage = lazyRouteComponent(() => import("./pages/processes/Automations"), "AutomazioniPage");
const AUTOMAZIONI_ESITI = ["problems", "applied", "not_applied", "error"] as const;
type AutomationsOutcome = (typeof AUTOMAZIONI_ESITI)[number];
const automationsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/automations",
  // ?outcome=…&process=…&days=… (giorni: 1, 7, 30, 90; 0 = sempre; senza = 30).
  validateSearch: (s: Record<string, unknown>): { outcome?: AutomationsOutcome; process?: string; days?: number } => ({
    outcome: AUTOMAZIONI_ESITI.includes(s.outcome as AutomationsOutcome)
      ? (s.outcome as AutomationsOutcome)
      : undefined,
    process: typeof s.process === "string" && s.process ? s.process : undefined,
    days: s.days !== undefined && s.days !== "" && [0, 1, 7, 90].includes(Number(s.days)) ? Number(s.days) : undefined,
  }),
  component: function AutomationsRoute() {
    return <AutomazioniPage search={automationsRoute.useSearch()} />;
  },
});
const processRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/processes/$key",
  // Dalle valutazioni: ?rule=<chiave> apre una regola, ?create=open_review:<tipo> ne prepara una nuova.
  // Dall'editor: ?view=who-approves apre la scheda «Chi approva», ?policy=<id> la porta in vista.
  validateSearch: (
    s: Record<string, unknown>,
  ): { rule?: string; create?: string; view?: "who-approves"; policy?: string } => ({
    rule: typeof s.rule === "string" && s.rule ? s.rule : undefined,
    create: typeof s.create === "string" && s.create ? s.create : undefined,
    view: s.view === "who-approves" ? "who-approves" : undefined,
    policy: typeof s.policy === "string" && s.policy ? s.policy : undefined,
  }),
  component: function ProcessPage() {
    const { key } = processRoute.useParams();
    return <ProcessDetail key={key} processKey={key} />;
  },
});

// Notifiche in-app (piano, passo 3).
const notificationsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/notifications",
  component: Notifications,
});

// Profilo e token API (piano, passo 15).
const profileRoute = createRoute({ getParentRoute: () => rootRoute, path: "/profile", component: Profile });
// Wiki personale: le pagine della persona e quelle condivise con lei.
const WikiHomePage = lazy(() => import("./pages/knowledge/Wiki").then((m) => ({ default: m.WikiHome })));
const WikiPagePage = lazy(() => import("./pages/knowledge/Wiki").then((m) => ({ default: m.WikiPageView })));
const wikiLoading = <Loading className="px-4 py-6 text-muted md:px-7" />;
const Discovery = lazy(() => import("./pages/discovery/Discovery"));
const discoveryRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/discovery",
  validateSearch: (q: Record<string, unknown>): { id?: string; view?: string; item?: string } => ({
    id: searchText(q.id),
    view: searchText(q.view),
    item: searchText(q.item),
  }),
  component: function DiscoveryRoute() {
    const { id, view, item } = discoveryRoute.useSearch();
    return (
      <Suspense fallback={wikiLoading}>
        <Discovery key={id ?? "index"} id={id} view={view} item={item} />
      </Suspense>
    );
  },
});
const wikiRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/profile/wiki",
  component: () => (
    <Suspense fallback={wikiLoading}>
      <WikiHomePage />
    </Suspense>
  ),
});
const wikiPageRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/profile/wiki/$id",
  component: function WikiPageRoute() {
    const { id } = wikiPageRoute.useParams();
    return (
      <Suspense fallback={wikiLoading}>
        <WikiPagePage key={id} id={id} />
      </Suspense>
    );
  },
});

// Valutazione e priorità del portafoglio, governance.
// La vecchia pagina «Graduatoria» non c'è più: i link e i preferiti arrivano al Portafoglio con gli stessi filtri.
const rankingRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/ranking",
  validateSearch: (s: Record<string, unknown>): { view?: "scorecard"; unit?: string; period?: string } => ({
    view: s.view === "scorecard" ? "scorecard" : undefined,
    unit: typeof s.unit === "string" && s.unit ? s.unit : undefined,
    period: typeof s.period === "string" && s.period ? s.period : undefined,
  }),
  beforeLoad: ({ search }) => {
    throw redirect({ to: "/control-room", search });
  },
});
const governanceRoute = createRoute({ getParentRoute: () => rootRoute, path: "/governance", component: Governance });
const meetingRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/governance/meetings/$id",
  component: function MeetingRoute() {
    const { id } = meetingRoute.useParams();
    return <MeetingPage key={id} id={id} />;
  },
});
// Portafoglio: graduatoria, budget, capacità, roadmap e scenari insieme.
const CabinaPage = lazyRouteComponent(() => import("./pages/governance/ControlRoom"), "CabinaPage");
const controlRoomRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/control-room",
  validateSearch: (s: Record<string, unknown>): { view?: "scorecard"; unit?: string; period?: string } => ({
    view: s.view === "scorecard" ? "scorecard" : undefined,
    unit: typeof s.unit === "string" && s.unit ? s.unit : undefined,
    period: typeof s.period === "string" && s.period ? s.period : undefined,
  }),
  component: function ControlRoomRoute() {
    const { view: vista, unit: unita, period: periodo } = controlRoomRoute.useSearch();
    return <CabinaPage unit={unita} period={periodo} view={vista ?? "portfolio"} />;
  },
});
// Campagna di demand per esercizio.
const CampagnePage = lazyRouteComponent(() => import("./pages/campaigns/CampaignsList"), "CampagnePage");
const CampagnaPage = lazyRouteComponent(() => import("./pages/campaigns/CampaignPage"), "CampagnaPage");
const campaignsRoute = createRoute({ getParentRoute: () => rootRoute, path: "/campaigns", component: CampagnePage });
const campagnaRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/campaigns/$id",
  component: function CampagnaRoute() {
    const { id } = campagnaRoute.useParams();
    return <CampagnaPage key={id} id={id} />;
  },
});
const portfolioRoutes = [rankingRoute, controlRoomRoute, governanceRoute, meetingRoute, campaignsRoute, campagnaRoute];

// Budget e costi: pagina riservata a finance.read, caricata alla prima visita.
const Finance = lazyRouteComponent(() => import("./pages/finance/Finance"), "Finance");
type FinTabKey = "budget" | "costs" | "rates" | "structure";
const FIN_TABS: FinTabKey[] = ["budget", "costs", "rates", "structure"];
export const financeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/finance",
  validateSearch: (s: Record<string, unknown>): { tab?: FinTabKey; request?: string } => ({
    tab: FIN_TABS.includes(s.tab as FinTabKey) ? (s.tab as FinTabKey) : undefined,
    request: typeof s.request === "string" && s.request ? s.request : undefined,
  }),
  component: function FinanceRoute() {
    const { tab, request: richiesta } = financeRoute.useSearch();
    return <Finance tab={tab ?? "budget"} richiesta={richiesta} />;
  },
});
// Il budget per area e l'organizzazione, caricati alla prima visita.
const AreasPage = lazyRouteComponent(() => import("./pages/budget/AreasPage"), "AreasPage");
const budgetRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/budget",
  validateSearch: (s: Record<string, unknown>): { period?: string } => ({
    period: typeof s.period === "string" && s.period ? s.period : undefined,
  }),
  component: function BudgetRoute() {
    const { period: periodo } = budgetRoute.useSearch();
    return <AreasPage period={periodo} />;
  },
});
const OrganizationPage = lazyRouteComponent(() => import("./pages/organization/OrganizationPage"), "OrganizationPage");
const orgConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/organization",
  validateSearch: (s: Record<string, unknown>): { unit?: string; show?: "advice" | "import" | "add" } => ({
    unit: searchText(s.unit),
    show: s.show === "advice" || s.show === "import" || s.show === "add" ? s.show : undefined,
  }),
  component: function OrganizationRoute() {
    return <OrganizationPage {...orgConfigRoute.useSearch()} />;
  },
});
const MyUnitsPage = lazyRouteComponent(() => import("./pages/organization/MyUnitsPage"), "MyUnitsPage");
const myUnitsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/my-units",
  validateSearch: (s: Record<string, unknown>): { unit?: string } => ({ unit: searchText(s.unit) }),
  component: function MyUnitsRoute() {
    return <MyUnitsPage {...myUnitsRoute.useSearch()} />;
  },
});
const Reorgs = lazyRouteComponent(() => import("./pages/organization/Reorgs"), "Reorgs");
const reorgsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/organization/reorgs",
  component: Reorgs,
});
// Valutazioni con questionari (piano, passo 4): si caricano alla prima visita.
const ReviewInbox = lazyRouteComponent(() => import("./pages/reviews/Reviews"), "ReviewInbox");
const ReviewPage = lazyRouteComponent(() => import("./pages/reviews/Reviews"), "ReviewPage");
const ReviewConfigPage = lazyRouteComponent(() => import("./pages/reviews/ReviewConfig"), "ReviewConfigPage");
const reviewInboxRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/assessments",
  component: () => (
    <>
      <TodoBanner />
      <ReviewInbox />
    </>
  ),
});
const reviewRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/assessments/$key",
  component: function ReviewRoute() {
    const { key } = reviewRoute.useParams();
    return <ReviewPage key={key} reviewKey={key} />;
  },
});
type ReviewConfigTab = "types" | "models";
const reviewConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/assessments",
  validateSearch: (s: Record<string, unknown>): { tab?: ReviewConfigTab; model?: string } => ({
    tab: s.tab === "types" || s.tab === "models" ? s.tab : undefined,
    model: typeof s.model === "string" ? s.model : undefined,
  }),
  component: function ReviewConfigRoute() {
    const { tab, model: modello } = reviewConfigRoute.useSearch();
    return <ReviewConfigPage tab={tab ?? "types"} template={modello} />;
  },
});
const reviewRoutes = [reviewInboxRoute, reviewRoute, reviewConfigRoute];

// Requisiti: inbox «Da verificare» e configurazione, alla prima visita.
const VerifyInbox = lazyRouteComponent(() => import("./pages/grc/Requirements"), "VerifyInbox");
const RequirementsConfigPage = lazyRouteComponent(
  () => import("./pages/grc/RequirementsConfig"),
  "RequirementsConfigPage",
);
const verifyInboxRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/requirements",
  component: () => (
    <>
      <TodoBanner />
      <VerifyInbox />
    </>
  ),
});
type RequirementsConfigTab = "catalogs" | "waivers";
const requirementsConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/requirements",
  validateSearch: (s: Record<string, unknown>): { tab?: RequirementsConfigTab; catalog?: string } => ({
    tab: s.tab === "catalogs" || s.tab === "waivers" ? s.tab : undefined,
    catalog: typeof s.catalog === "string" && s.catalog ? s.catalog : undefined,
  }),
  component: function RequirementsConfigRoute() {
    const { tab, catalog: catalogo } = requirementsConfigRoute.useSearch();
    return <RequirementsConfigPage tab={tab ?? "catalogs"} catalog={catalogo} />;
  },
});
const requirementRoutes = [verifyInboxRoute, requirementsConfigRoute];

// DevSecOps (piano, passo 21): portafoglio e configurazione, caricati alla prima visita.
const DeciderePage = lazyRouteComponent(() => import("./pages/devsecops/Decide"), "DeciderePage");
const SviluppoPage = lazyRouteComponent(() => import("./pages/devsecops/Development"), "SviluppoPage");
const AmbientiPage = lazyRouteComponent(() => import("./pages/devsecops/Environments"), "AmbientiPage");
const CruscottoPage = lazyRouteComponent(() => import("./pages/devsecops/Dashboard"), "CruscottoPage");
const InterventiPage = lazyRouteComponent(() => import("./pages/devsecops/Interventions"), "InterventiPage");
const PercorsoApplicazionePage = lazyRouteComponent(
  () => import("./pages/devsecops/ApplicationPath"),
  "PercorsoApplicazionePage",
);
const LinksPage = lazyRouteComponent(() => import("./pages/devsecops/Links"), "LinksPage");
const linksRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/links",
  validateSearch: validateLinks,
  component: function LinksRoute() {
    const search = linksRoute.useSearch();
    const navigate = linksRoute.useNavigate();
    return <LinksPage search={search} onSearch={(next) => navigate({ search: next })} />;
  },
});
const cruscottoRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/dashboard",
  validateSearch: (s: Record<string, unknown>): DashboardSearch => ({
    asset: searchText(s.asset),
    area: searchText(s.area),
    env: searchText(s.env),
    app: searchText(s.app),
    only: SOLO.find((x) => x === s.only),
    by: s.by === "area" || s.by === "asset" || s.by === "app" ? s.by : undefined,
    days: PERIODI.find((x) => x === Number(s.days)),
  }),
  component: function CruscottoRoute() {
    const search = cruscottoRoute.useSearch();
    const navigate = cruscottoRoute.useNavigate();
    return <CruscottoPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const SecurityPosturePage = lazyRouteComponent(() => import("./pages/posture/SecurityPosture"), "SecurityPosturePage");
const postureRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/posture",
  validateSearch: validatePosture,
  component: function PostureRoute() {
    const search = postureRoute.useSearch();
    const navigate = postureRoute.useNavigate();
    return <SecurityPosturePage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const ReachPage = lazyRouteComponent(() => import("./pages/reach/ReachPage"), "ReachPage");
const reachRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/reach",
  validateSearch: validateReach,
  component: function ReachRoute() {
    const search = reachRoute.useSearch();
    const navigate = reachRoute.useNavigate();
    return <ReachPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const MapPage = lazyRouteComponent(() => import("./pages/fleet/MapPage"), "MapPage");
const mapRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/map",
  validateSearch: validateFleet,
  component: function MapRoute() {
    const search = mapRoute.useSearch();
    const navigate = mapRoute.useNavigate();
    return <MapPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const ApplicationsPage = lazyRouteComponent(() => import("./pages/fleet/ApplicationsPage"), "ApplicationsPage");
const applicationsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/applications",
  validateSearch: validateFleet,
  component: function ApplicationsRoute() {
    const search = applicationsRoute.useSearch();
    const navigate = applicationsRoute.useNavigate();
    return <ApplicationsPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const ActionsPage = lazyRouteComponent(() => import("./pages/actions/ActionsPage"), "ActionsPage");
const actionsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/actions",
  validateSearch: validateActions,
  component: function ActionsRoute() {
    const search = actionsRoute.useSearch();
    const navigate = actionsRoute.useNavigate();
    return <ActionsPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const PipelinesPage = lazyRouteComponent(() => import("./pages/pipelines/PipelinesPage"), "PipelinesPage");
const pipelinesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/pipeline",
  validateSearch: validatePipelines,
  component: function PipelinesRoute() {
    const search = pipelinesRoute.useSearch();
    const navigate = pipelinesRoute.useNavigate();
    return <PipelinesPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const ExternalServicesPage = lazyRouteComponent(
  () => import("./pages/externals/ExternalServicesPage"),
  "ExternalServicesPage",
);
const externalServicesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/external-services",
  validateSearch: validateExternals,
  component: function ExternalServicesRoute() {
    const search = externalServicesRoute.useSearch();
    const navigate = externalServicesRoute.useNavigate();
    return <ExternalServicesPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const ExternalPage = lazyRouteComponent(() => import("./pages/externals/ExternalPage"), "ExternalPage");
const externalServiceRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/external-services/$id",
  component: function ExternalServiceRoute() {
    const { id } = externalServiceRoute.useParams();
    return <ExternalPage key={id} id={id} />;
  },
});
const developmentRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/development",
  validateSearch: (
    s: Record<string, unknown>,
  ): { view?: "updates"; app?: string; who?: "people" | "bots"; attention?: boolean } => ({
    view: s.view === "updates" ? s.view : undefined,
    app: searchText(s.app),
    who: s.who === "people" || s.who === "bots" ? s.who : undefined,
    attention: searchFlag(s.attention),
  }),
  component: function DevelopmentRoute() {
    const search = developmentRoute.useSearch();
    const navigate = developmentRoute.useNavigate();
    return <SviluppoPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const environmentsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/environments",
  validateSearch: (
    s: Record<string, unknown>,
  ): { kind?: "production" | "others" | "all"; app?: string; view?: "installations" } => ({
    kind: s.kind === "production" || s.kind === "others" || s.kind === "all" ? s.kind : undefined,
    app: searchText(s.app),
    view: s.view === "installations" ? s.view : undefined,
  }),
  component: function EnvironmentsRoute() {
    const search = environmentsRoute.useSearch();
    const navigate = environmentsRoute.useNavigate();
    return <AmbientiPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
const pathRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/applications/$key",
  component: function PathRoute() {
    return <PercorsoApplicazionePage application={pathRoute.useParams().key} />;
  },
});
const DevsecopsConfigPage = lazyRouteComponent(() => import("./pages/devsecops/Devsecops"), "DevsecopsConfigPage");
const GateConfigPage = lazyRouteComponent(() => import("./pages/devsecops/GateConfig"), "GateConfigPage");
const CalendariPage = lazyRouteComponent(() => import("./pages/configuration/Calendars"), "CalendariPage");
const calendarsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/calendars",
  component: CalendariPage,
});
// Configurazione → Applicazioni: i nomi della criticità scelti dall'azienda.
const CriticalityConfigPage = lazyRouteComponent(
  () => import("./pages/configuration/CriticalityConfig"),
  "CriticalityConfig",
);
const criticalityConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/applications",
  component: CriticalityConfigPage,
});
// Configurazione → Change → Modelli standard: quando un change si autorizza da solo.
const ModelliStandardPage = lazyRouteComponent(() => import("./pages/cab/StandardModels"), "ModelliStandardPage");
const IndicatoriPage = lazyRouteComponent(() => import("./pages/indicators/Indicators"), "IndicatoriPage");
const IndicatoriConfigPage = lazyRouteComponent(() => import("./pages/indicators/Settings"), "IndicatoriConfigPage");
const MonitoraggioPage = lazyRouteComponent(() => import("./pages/monitoring/Monitoring"), "MonitoraggioPage");
const indicatorsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/indicators",
  component: IndicatoriPage,
});
const indicatorsConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/indicators",
  component: IndicatoriConfigPage,
});
const monitoringRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/monitoring",
  component: MonitoraggioPage,
});
const standardModelsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/change/models",
  component: ModelliStandardPage,
});
// Metriche di consegna (fase 5a): le quattro chiavi DORA, con periodo, ambito e soggetto nella query.
const DoraPage = lazyRouteComponent(() => import("./pages/risk/Dora"), "DoraPage");
const DORA_PERIODS = ["week", "month", "quarter"];
const DORA_SCOPES = ["tenant", "team", "application", "asset", "service"];
const doraRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/metrics",
  validateSearch: (
    s: Record<string, unknown>,
  ): {
    period?: "week" | "month" | "quarter";
    scope?: "tenant" | "team" | "application" | "asset" | "service";
    subject?: string;
    compare?: "team" | "application" | "asset" | "service";
  } => ({
    period: DORA_PERIODS.includes(s.period as string) ? (s.period as "week" | "month" | "quarter") : undefined,
    scope: DORA_SCOPES.includes(s.scope as string) ? (s.scope as "tenant") : undefined,
    subject: typeof s.subject === "string" && s.subject ? s.subject : undefined,
    compare: DORA_SCOPES.includes(s.compare as string) && s.compare !== "tenant" ? (s.compare as "team") : undefined,
  }),
  component: function DoraRoute() {
    const search = doraRoute.useSearch();
    const navigate = doraRoute.useNavigate();
    return <DoraPage search={search} onSearch={(next) => navigate({ search: next, replace: true })} />;
  },
});
// Rilasci: gli elementi di un rilascio con le note, e la certificazione del rilascio per numero di
// change (indirizzo stabile, da mettere nella change; ?version=N mostra un'istantanea generata).
const ReleasePage = lazyRouteComponent(() => import("./pages/devsecops/Release"), "ReleasePage");
const CertificationPage = lazyRouteComponent(() => import("./pages/change/Certification"), "CertificationPage");
const releaseRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/releases/$id",
  component: function ReleaseRoute() {
    const { id } = releaseRoute.useParams();
    return <ReleasePage id={id} />;
  },
});
const certificationRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/change/$number/certification",
  validateSearch: (s: Record<string, unknown>): { version?: number } =>
    Number.isInteger(Number(s.version)) && Number(s.version) > 0 ? { version: Number(s.version) } : {},
  component: function CertificationRoute() {
    const { number: numero } = certificationRoute.useParams();
    const { version: versione } = certificationRoute.useSearch();
    const navigate = certificationRoute.useNavigate();
    return (
      <CertificationPage
        number={numero}
        version={versione}
        onVersion={(v) => navigate({ search: v ? { version: v } : {} })}
      />
    );
  },
});
// Calendario dei change: finestre, blocchi dei rilasci, sedute del CAB e conflitti.
const changeCalendarRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/change/calendar",
  validateSearch: (s: Record<string, unknown>): { create?: boolean; view?: "log"; filter?: string; q?: string } => ({
    create: searchFlag(s.create),
    view: s.view === "log" ? "log" : undefined,
    filter: typeof s.filter === "string" ? s.filter : undefined,
    q: typeof s.q === "string" ? s.q.slice(0, 140) : undefined,
  }),
  component: lazyRouteComponent(() => import("./pages/change/ChangeCalendar"), "ChangeCalendarPage"),
});
// «Rilasci e certificazioni»: il pannello; con ?list o un filtro, l'elenco di tutti i rilasci e «Pianifica un rilascio».
const ReleasesPanel = lazyRouteComponent(() => import("./pages/devsecops/ReleasesPanel"), "ReleasesPanel");
const ReleasesPage = lazyRouteComponent(() => import("./pages/devsecops/Releases"), "ReleasesPage");
const RELEASE_STATI = ["planned", "published", "released", "production", "cancelled"];
const CabDesk = lazyRouteComponent(() => import("./pages/cab/CabDesk"), "CabDesk");
const cabDeskRoute = createRoute({ getParentRoute: () => rootRoute, path: "/change/cab", component: CabDesk });
const cabSessionRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/change/cab/meetings/$id",
  component: function CabMeeting() {
    const { id } = cabSessionRoute.useParams();
    return <MeetingPage key={id} id={id} cab />;
  },
});
const cabFileRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/change/cab/dossier/$ref",
  component: lazyRouteComponent(() => import("./pages/cab/CabFile"), "CabFile"),
});
const releasesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/releases",
  validateSearch: (
    s: Record<string, unknown>,
  ): {
    change?: string;
    environment?: string;
    status?: "planned" | "published" | "released" | "production" | "cancelled";
    plan?: boolean;
    application?: string;
    version?: string;
    asset?: string;
    edit?: string;
    app?: string;
    list?: boolean;
    page?: number;
    q?: string;
    release?: string;
    day?: string;
    view?: "planning";
    filter?: string;
    plan_id?: string;
  } => {
    return {
      view: s.view === "planning" ? "planning" : undefined,
      filter: searchText(s.filter),
      plan_id: searchText(s.plan_id),
      list: searchFlag(s.list),
      release: searchText(s.release),
      q: searchText(s.q),
      page:
        Number.isSafeInteger(Number(s.page)) && Number(s.page) > 0 && Number(s.page) < 10000000
          ? Number(s.page)
          : undefined,
      app: searchText(s.app),
      change: searchText(s.change),
      environment: searchText(s.environment),
      status: RELEASE_STATI.includes(s.status as string) ? (s.status as "planned") : undefined,
      plan: searchFlag(s.plan),
      application: searchText(s.application),
      version: searchText(s.version),
      asset: searchText(s.asset),
      edit: searchText(s.edit),
      day: typeof s.day === "string" && /^\d{4}-\d{2}-\d{2}$/.test(s.day) ? s.day : undefined,
    };
  },
  component: function ReleasesRoute() {
    const search = releasesRoute.useSearch();
    const navigate = releasesRoute.useNavigate();
    const elenco =
      search.list ||
      search.q ||
      search.page ||
      search.change ||
      search.environment ||
      search.status ||
      search.app ||
      search.plan;
    if (!elenco)
      return (
        <ReleasesPanel
          aperto={search.release}
          planning={search.view === "planning"}
          filter={search.filter}
          selected={search.plan_id}
        />
      );
    return (
      <ReleasesPage search={search} onSearch={(next) => navigate({ search: { ...next, list: true }, replace: true })} />
    );
  },
});
// Decisioni del gate: i blocchi aperti in cima e lo storico (prima stavano in fondo a «Pianifica un rilascio»).
const gateDecisionsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/devsecops/gate",
  component: lazyRouteComponent(() => import("./pages/devsecops/GateDecisions"), "DecisioniGatePage"),
});
const devsecopsRoutes = [
  cabDeskRoute,
  cabSessionRoute,
  cabFileRoute,
  releasesRoute,
  gateDecisionsRoute,
  releaseRoute,
  certificationRoute,
  changeCalendarRoute,
  createRoute({ getParentRoute: () => rootRoute, path: "/settings/gate", component: GateConfigPage }),
  createRoute({ getParentRoute: () => rootRoute, path: "/devsecops", component: DeciderePage }),
  cruscottoRoute,
  postureRoute,
  reachRoute,
  mapRoute,
  applicationsRoute,
  actionsRoute,
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/my-applications",
    component: lazyRouteComponent(() => import("./pages/posture/MyApplications"), "MyApplicationsPage"),
  }),
  pipelinesRoute,
  externalServicesRoute,
  externalServiceRoute,
  developmentRoute,
  environmentsRoute,
  pathRoute,
  linksRoute,
  createRoute({ getParentRoute: () => rootRoute, path: "/settings/devsecops", component: DevsecopsConfigPage }),
  doraRoute,
];

// DevSecOps, fase 2 (vulnerabilità governate): cruscotto e configurazione di SLA ed escalation.
const VulnerabilitiesPage = lazyRouteComponent(
  () => import("./pages/vulnerabilities/Vulnerabilities"),
  "VulnerabilitiesPage",
);
const VulnerabilityConfigPage = lazyRouteComponent(
  () => import("./pages/vulnerabilities/VulnerabilityConfig"),
  "VulnerabilityConfigPage",
);
// «Prepara le vulnerabilità»: per ogni applicazione i passi perché Regia veda e governi le vulnerabilità.
const PrepareVulnPage = lazyRouteComponent(() => import("./pages/vulnerabilities/Prepare"), "PreparaPage");
type VistaVuln = "list" | "cve" | "fixes" | "exceptions" | "operations" | "campaigns";
const VISTE_VULN: VistaVuln[] = ["list", "cve", "fixes", "exceptions", "operations", "campaigns"];
type VulnSearch = {
  view?: VistaVuln;
  q?: string;
  app?: string;
  all?: boolean;
  cve?: string;
  fx?: string;
  category?: string;
  op?: string;
  cmp?: string;
};
const vulnerabilityRoutes = [
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/devsecops/vulnerabilities",
    // Senza vista: che cosa fare, per intervento (Interventions.tsx), con app (chiave) e tutte (anche medie e basse).
    // vista: le viste di dettaglio (Vulnerabilities.tsx). q: filtro iniziale dell'elenco; cve: la CVE aperta;
    // fx: la correzione (FX-n); category: il tipo di problema; op: l'azione chiesta (OP-n); cmp: la campagna (CMP-n).
    validateSearch: (s: Record<string, unknown>): VulnSearch => {
      const vista = VISTE_VULN.includes(s.view as VistaVuln)
        ? (s.view as VistaVuln)
        : searchText(s.q)
          ? "list"
          : undefined;
      return {
        ...(vista ? { view: vista } : {}),
        ...(searchText(s.q) ? { q: searchText(s.q) } : {}),
        ...(!vista && searchText(s.app) ? { app: searchText(s.app) } : {}),
        ...(!vista && searchFlag(s.all) ? { all: true } : {}),
        ...((!vista || vista === "list") && searchText(s.category) ? { category: searchText(s.category) } : {}),
        ...(vista === "cve" && searchText(s.cve) ? { cve: searchText(s.cve) } : {}),
        ...(vista === "fixes" && searchText(s.fx) ? { fx: searchText(s.fx) } : {}),
        ...(vista === "operations" && searchText(s.op) ? { op: searchText(s.op) } : {}),
        ...(vista === "campaigns" && searchText(s.cmp) ? { cmp: searchText(s.cmp) } : {}),
      };
    },
    // Indirizzi di prima: la vista per ambiente è Ambienti, gli aggiornamenti dei robot sono in Sviluppo.
    beforeLoad: ({ location }) => {
      const prima =
        (location.search as Record<string, unknown>).view ?? new URLSearchParams(location.searchStr).get("view");
      if (prima === "environments") throw redirect({ to: "/devsecops/environments" });
      if (prima === "updates") throw redirect({ to: "/devsecops/development", search: { view: "updates" } });
    },
    component: function VulnRoute() {
      const search = useSearch({ strict: false }) as VulnSearch;
      const navigate = useNavigate();
      // Chi non legge le vulnerabilità ha solo l'elenco delle sue (lettura per modulo): la vista «che cosa fare» no.
      const perms = useMe().data?.active_tenant?.permissions ?? [];
      if (search.view || !reads(perms, "vuln.read")) return <VulnerabilitiesPage />;
      return (
        <InterventiPage
          search={search}
          onSearch={(next) => navigate({ to: "/devsecops/vulnerabilities", search: next, replace: true })}
        />
      );
    },
  }),
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/settings/vulnerabilities",
    // scheda: la parte aperta (scadenze se manca): eccezioni, correzioni, azioni, renovate, storico.
    validateSearch: (s: Record<string, unknown>): { tab?: VulnCard } =>
      SCHEDE_VULN.includes(s.tab as VulnCard) ? { tab: s.tab as VulnCard } : {},
    component: function VulnerabilityConfigRoute() {
      const { tab: scheda } = useSearch({ strict: false }) as { tab?: VulnCard };
      return <VulnerabilityConfigPage scheda={scheda} />;
    },
  }),
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/devsecops/vulnerabilities/prepare",
    component: PrepareVulnPage,
  }),
];

// DevSecOps fase 3: politica centrale della pipeline (Configurazione) e aderenza (Governo).
const PipelinePolicyPage = lazyRouteComponent(() => import("./pages/adherence/PipelinePolicy"), "PipelinePolicyPage");
type PolicyTabKey = "matrix" | "versions" | "adoption" | "adherence";
const POLICY_TAB_KEYS: PolicyTabKey[] = ["matrix", "versions", "adoption", "adherence"];
export const pipelinePolicyRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/devsecops/policy",
  validateSearch: (s: Record<string, unknown>): { tab?: PolicyTabKey; from?: number } => ({
    tab: POLICY_TAB_KEYS.includes(s.tab as PolicyTabKey) ? (s.tab as PolicyTabKey) : undefined,
    from: Number.isInteger(Number(s.from)) && Number(s.from) > 0 ? Number(s.from) : undefined,
  }),
  component: function PipelinePolicyRoute() {
    const { tab, from: da } = pipelinePolicyRoute.useSearch();
    return <PipelinePolicyPage tab={tab ?? "matrix"} from={da} />;
  },
});
// Indirizzi di prima (segnalibri, avvisi già inviati): portano alla pagina che ha preso il loro posto.
const deferral = (path: string, to: string, search?: Record<string, string>) =>
  createRoute({
    getParentRoute: () => rootRoute,
    path,
    beforeLoad: () => {
      throw redirect({ to, search } as never);
    },
  });
const pipelineRoutes = [
  pipelinePolicyRoute,
  deferral("/devsecops/adherence", "/settings/devsecops/policy", { tab: "adherence" }),
  deferral("/devsecops/installations", "/devsecops/environments", { view: "installations" }),
];

// Pagina di dettaglio completa di un elemento: /e/CHIAVE per tutti i tipi,
// /requests/CHIAVE come alias per le richieste. La scheda aperta sta nella query.
type ElementSearch = { tab?: TabKey };
const validateElementSearch = (s: Record<string, unknown>): ElementSearch => ({
  tab: TAB_KEYS.includes(s.tab as TabKey) ? (s.tab as TabKey) : undefined,
});
export const elementRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/e/$key",
  validateSearch: validateElementSearch,
  component: function ElementRoute() {
    const { key } = elementRoute.useParams();
    const { tab: scheda } = elementRoute.useSearch();
    const navigate = elementRoute.useNavigate();
    return (
      <ElementOrElsewhere refKey={key}>
        <ElementPage
          key={key}
          refKey={key}
          tab={scheda}
          onTab={(t) => navigate({ search: { tab: t }, replace: true })}
        />
      </ElementOrElsewhere>
    );
  },
});
const requestPageRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/requests/$key",
  validateSearch: validateElementSearch,
  component: function RequestPageRoute() {
    const { key } = requestPageRoute.useParams();
    const { tab: scheda } = requestPageRoute.useSearch();
    const navigate = requestPageRoute.useNavigate();
    return (
      <ElementOrElsewhere refKey={key}>
        <ElementPage
          key={key}
          refKey={key}
          tab={scheda}
          path="/requests/$key"
          onTab={(t) => navigate({ search: { tab: t }, replace: true })}
        />
      </ElementOrElsewhere>
    );
  },
});
// Configurazione → indice per obiettivo (casa unica delle impostazioni), caricato alla prima visita.
const ConfigHome = lazyRouteComponent(() => import("./pages/configuration/ConfigHome"), "ConfigHome");
// Procedura guidata «Coinvolgi un team».
const CoinvolgiPage = lazyRouteComponent(() => import("./pages/guided/InvolveTeam"), "CoinvolgiPage");
const involveRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/involve",
  component: CoinvolgiPage,
});
// Azioni pronte: una pagina per tutte (/settings/actions/<nome>?object=<chiave>&stage=<fase>).
const ActionPageLazy = lazy(() => import("./pages/guided/ReadyActions").then((m) => ({ default: m.ActionPage })));
const actionRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/actions/$name",
  validateSearch: (s: Record<string, unknown>): { object?: string; stage?: string } => ({
    object: typeof s.object === "string" && s.object ? s.object : undefined,
    stage: typeof s.stage === "string" && s.stage ? s.stage : undefined,
  }),
  component: function ActionRoute() {
    const { name: nome } = actionRoute.useParams();
    const search = actionRoute.useSearch();
    if (!isAction(nome)) return <NotFound />;
    return (
      <Suspense fallback={<Loading className="px-4 py-6 text-muted md:px-7" />}>
        <ActionPageLazy key={nome} nome={nome} search={search} />
      </Suspense>
    );
  },
});
const configHomeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings",
  component: ConfigHome,
});
// Configurazione → Campi personalizzati (fields.admin o tenant.admin), caricata alla prima visita.
const FieldsConfig = lazyRouteComponent(() => import("./pages/elements/FieldsConfig"), "FieldsConfig");
const fieldsConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/fields",
  validateSearch: (s: Record<string, unknown>): { field?: string; kind?: string } => ({
    field: typeof s.field === "string" && s.field ? s.field : undefined,
    kind: typeof s.kind === "string" && s.kind ? s.kind : undefined,
  }),
  component: FieldsConfig,
});
export { fieldsConfigRoute };
// Configurazione → Tipi di elemento (tenant.admin), caricata alla prima visita.
const TypesConfig = lazyRouteComponent(() => import("./pages/elements/TypesConfig"), "TypesConfig");
const typesConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/types",
  validateSearch: (s: Record<string, unknown>): { kind?: string } => ({
    kind: typeof s.kind === "string" && s.kind ? s.kind : undefined,
  }),
  component: TypesConfig,
});
export { typesConfigRoute };
// Configurazione → Come funzionano gli elementi: percorso, dati e legami di ogni elemento in un punto solo.
const ElementsHome = lazyRouteComponent(() => import("./pages/elementPanel/ElementsHome"), "ElementsHome");
const elementsHomeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/elements",
  component: ElementsHome,
});
const ElementPanel = lazyRouteComponent(() => import("./pages/elementPanel/ElementPanel"), "ElementPanel");
const elementPanelRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/elements/$type",
  validateSearch: (
    s: Record<string, unknown>,
  ): { tab?: "reviews" | "data" | "links"; phase?: string; from?: string; review?: string; process?: string } => ({
    tab: s.tab === "reviews" || s.tab === "data" || s.tab === "links" ? s.tab : undefined,
    phase: typeof s.phase === "string" && s.phase ? s.phase : undefined,
    from: typeof s.from === "string" && s.from ? s.from : undefined,
    review: typeof s.review === "string" && s.review ? s.review : undefined,
    process: typeof s.process === "string" && s.process ? s.process : undefined,
  }),
  component: ElementPanel,
});
export { elementPanelRoute };
const elementRoutes = [
  elementRoute,
  requestPageRoute,
  fieldsConfigRoute,
  typesConfigRoute,
  elementsHomeRoute,
  elementPanelRoute,
];

// Work management: board dei team, backlog e sprint, il mio lavoro.
// Le pagine si caricano alla prima visita; lo spazio scelto e i filtri stanno nella query.
const BoardPage = lazy(() => import("./pages/work/Board").then((m) => ({ default: m.Board })));
const BacklogPage = lazy(() => import("./pages/work/Backlog").then((m) => ({ default: m.Backlog })));
const MyWorkPage = lazy(() => import("./pages/work/MyWork").then((m) => ({ default: m.MyWork })));
const workLoading = <Loading className="px-4 py-6 text-muted md:px-7" />;
const SWIMLANES = ["none", "assignee", "epic", "priority"] as const;
type DeliverySearch = { space?: string; sprint?: string; q?: string; swimlanes?: (typeof SWIMLANES)[number] };
const boardRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/delivery/board",
  validateSearch: (s: Record<string, unknown>): DeliverySearch => ({
    space: searchText(s.space),
    sprint: searchText(s.sprint),
    q: searchText(s.q),
    swimlanes: SWIMLANES.includes(s.swimlanes as (typeof SWIMLANES)[number])
      ? (s.swimlanes as (typeof SWIMLANES)[number])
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
  validateSearch: (s: Record<string, unknown>): { space?: string; q?: string } => ({
    space: searchText(s.space),
    q: searchText(s.q),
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
  path: "/delivery/my-work",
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
const TimesheetPage = lazy(() => import("./pages/work/Timesheet").then((m) => ({ default: m.Timesheet })));
const TimeReportPage = lazy(() => import("./pages/work/TimeReport").then((m) => ({ default: m.TimeReport })));
const TeamsPageC = lazy(() => import("./pages/work/TeamsPage").then((m) => ({ default: m.TeamsPage })));
const tempoRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/time",
  validateSearch: (s: Record<string, unknown>): { week?: string; person?: string } => ({
    week: validDay(s.week),
    person: searchText(s.person),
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
  path: "/time/report",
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
  path: "/time/team",
  component: function TempoTeamRoute() {
    return (
      <Suspense fallback={workLoading}>
        <TeamsPageC />
      </Suspense>
    );
  },
});
const tempoRoutes = [tempoRoute, tempoReportRoute, tempoTeamRoute];
// Avanzamento: cruscotto di portafoglio, portale del richiedente e
// configurazione; si caricano alla prima visita.
const Dashboard = lazyRouteComponent(() => import("./pages/governance/Dashboard"), "Dashboard");
const PortalHome = lazyRouteComponent(() => import("./pages/portal/Portal"), "PortalHome");
const PortalNew = lazyRouteComponent(() => import("./pages/portal/Portal"), "PortalNew");
const PortalRequestPage = lazyRouteComponent(() => import("./pages/portal/Portal"), "PortalRequestPage");
const ProgressConfig = lazyRouteComponent(() => import("./pages/configuration/ProgressConfig"), "ProgressConfig");
type DashSearch = { unit?: string; driver?: string; from?: string; to?: string };
export const dashboardRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/dashboard",
  validateSearch: (s: Record<string, unknown>): DashSearch => ({
    unit: searchText(s.unit),
    driver: searchText(s.driver),
    from: validDay(s.from),
    to: validDay(s.to),
  }),
  component: function DashboardRoute() {
    const filter = dashboardRoute.useSearch();
    return <Dashboard filter={filter} />;
  },
});
const portalRoute = createRoute({ getParentRoute: () => rootRoute, path: "/portal", component: PortalHome });
export const portalNewRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/portal/new",
  validateSearch: (s: Record<string, unknown>): { kind?: string; draft?: string } => ({
    kind: searchText(s.kind),
    draft: searchText(s.draft),
  }),
  component: function PortalNewRoute() {
    const { kind: tipo, draft: bozza } = portalNewRoute.useSearch();
    return <PortalNew type={tipo} draftId={bozza} />;
  },
});
export const portalRequestRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/portal/requests/$key",
  validateSearch: (s: Record<string, unknown>): { sent?: boolean } => ({
    sent: s.sent === true || s.sent === "true" ? true : undefined,
  }),
  component: function PortalRequestRoute() {
    const { key } = portalRequestRoute.useParams();
    const { sent: inviata } = portalRequestRoute.useSearch();
    return <PortalRequestPage key={key} refKey={key} justSent={inviata} />;
  },
});
const PortalSignature = lazyRouteComponent(() => import("./pages/portal/PortalSignature"), "PortalSignature");
export const portalSignatureRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/portal/signature/$step",
  component: function PortalSignatureRoute() {
    const { step } = portalSignatureRoute.useParams();
    return <PortalSignature key={step} step={step} />;
  },
});
// Documenti da scrivere dal portale: l'autore indicato dal piano documentale scrive la sola pagina del suo documento.
const PortalDocumento = lazyRouteComponent(() => import("./pages/portal/PortalDocuments"), "PortalDocumento");
export const portalDocumentRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/portal/documents/$key",
  component: function PortalDocumentRoute() {
    const { key } = portalDocumentRoute.useParams();
    return <PortalDocumento key={key} docKey={key} />;
  },
});
const progressConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/progress",
  component: ProgressConfig,
});
// Fornitori delegati (internal/api/suppliers/suppliers.go): gestione in Configurazione (?sel=<id> o «nuovo») e
// portale delle persone dei fornitori (/supplier, con il suo guscio: shell.tsx e fornitori/Portal.tsx).
const FornitoriPage = lazyRouteComponent(() => import("./pages/suppliers/Management"), "FornitoriPage");
const FornitoreHome = lazyRouteComponent(() => import("./pages/suppliers/Portal"), "FornitoreHome");
const FornitoreProblema = lazyRouteComponent(() => import("./pages/suppliers/Portal"), "FornitoreProblema");
const FornitoreAvvisi = lazyRouteComponent(() => import("./pages/suppliers/Portal"), "FornitoreAvvisi");
const FornitoreProfilo = lazyRouteComponent(() => import("./pages/suppliers/Portal"), "FornitoreProfilo");
export const providersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/suppliers",
  validateSearch: (s: Record<string, unknown>): { sel?: string } => ({ sel: searchText(s.sel) }),
  component: function ProvidersRoute() {
    const { sel } = providersRoute.useSearch();
    return <FornitoriPage selected={sel} />;
  },
});
export const providerRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/supplier",
  // ?app=<chiave>: solo i problemi di un'applicazione affidata.
  validateSearch: (s: Record<string, unknown>): { app?: string } => ({ app: searchText(s.app) }),
  component: function ProviderRoute() {
    const { app } = providerRoute.useSearch();
    return <FornitoreHome app={app} />;
  },
});
const providerIssueRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/supplier/problems/$id",
  component: function ProviderProblemRoute() {
    const { id } = providerIssueRoute.useParams();
    return <FornitoreProblema key={id} id={id} />;
  },
});
const providerNoticesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/supplier/notices",
  component: FornitoreAvvisi,
});
const providerProfileRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/supplier/profile",
  component: FornitoreProfilo,
});
const providersRoutes = [providersRoute, providerRoute, providerIssueRoute, providerNoticesRoute, providerProfileRoute];
const PortalCatalogConfig = lazyRouteComponent(
  () => import("./pages/portal/PortalCatalogConfig"),
  "PortalCatalogConfig",
);
const portalCatalogConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/portal",
  component: PortalCatalogConfig,
});
const WhoApprovesPage = lazyRouteComponent(() => import("./pages/whoApproves/WhoApprovesPage"), "WhoApprovesPage");
const whoApprovesPageRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/who-approves",
  component: WhoApprovesPage,
});
// Deroghe ed eccezioni uniformi: classi (configurazione) e coda delle scadenze.
const DerogheClassiPage = lazyRouteComponent(() => import("./pages/devsecops/WaiverClasses"), "DerogheClassiPage");
const waiverClassesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/waivers",
  component: DerogheClassiPage,
});
const ScadenzePage = lazyRouteComponent(() => import("./pages/governance/Deadlines"), "ScadenzePage");
const deadlinesRoute = createRoute({ getParentRoute: () => rootRoute, path: "/deadlines", component: ScadenzePage });
// Quattro occhi: modifiche sensibili in attesa di una seconda approvazione.
const ModifichePage = lazyRouteComponent(() => import("./pages/approvals/FourEyes"), "ModifichePage");
const ModificaPage = lazyRouteComponent(() => import("./pages/approvals/FourEyes"), "ModificaPage");
const changesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/proposals",
  component: ModifichePage,
});
const editRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/proposals/$id",
  component: ModificaPage,
});
const AvvisiOrganizzazione = lazyRouteComponent(() => import("./pages/admin/OrgNotices"), "AvvisiOrganizzazione");
const noticesOrgRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/notices",
  component: AvvisiOrganizzazione,
});
const progressRoutes = [
  waiverClassesRoute,
  deadlinesRoute,
  changesRoute,
  editRoute,
  noticesOrgRoute,
  whoApprovesPageRoute,
  dashboardRoute,
  portalRoute,
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/portal/programs",
    component: lazyRouteComponent(() => import("./pages/programs/ProgramPage"), "ProgramPage"),
  }),
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/settings/programs",
    validateSearch: (s: Record<string, unknown>): { unit?: string; id?: string } => ({
      unit: typeof s.unit === "string" ? s.unit : undefined,
      id: typeof s.id === "string" ? s.id : undefined,
    }),
    component: lazyRouteComponent(() => import("./pages/programs/ProgramSettings"), "ProgramSettings"),
  }),
  portalNewRoute,
  portalRequestRoute,
  portalSignatureRoute,
  portalDocumentRoute,
  progressConfigRoute,
  portalCatalogConfigRoute,
];
// Persone e accessi, Registro di audit, Webhook (piano, passo 15) e pagine pubbliche dei
// link monouso (invito, password). Si caricano alla prima visita.
const AdminPage = lazyRouteComponent(() => import("./pages/admin/Admin"), "AdminPage");
const AuditLog = lazyRouteComponent(() => import("./pages/audit/AuditLog"), "AuditLog");
const WebhooksPage = lazyRouteComponent(() => withTexts("integrations", import("./pages/admin/Webhooks")), "Webhooks");
const InvitePage = lazyRouteComponent(() => import("./pages/auth/PublicLinks"), "InvitePage");
const PasswordPage = lazyRouteComponent(() => import("./pages/auth/PublicLinks"), "PasswordPage");
const AccessSettings = lazyRouteComponent(() => import("./pages/admin/AccessSettings"), "AccessSettings");
const ObjectRolesPage = lazyRouteComponent(() => import("./pages/admin/ObjectRolesPage"), "ObjectRolesPage");
type AdminTabKey = "members" | "groups" | "duties" | "roles" | "owners";
/** Schede che hanno cambiato casa: i collegamenti salvati portano alla pagina nuova. */
type MovedTabKey = "identity" | "security" | "objects";
const MOVED_TAB_KEYS: MovedTabKey[] = ["identity", "security", "objects"];
const ADMIN_TAB_KEYS: AdminTabKey[] = ["members", "groups", "duties", "roles", "owners"];
export const adminRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/people",
  validateSearch: (s: Record<string, unknown>): { tab?: AdminTabKey; moved?: MovedTabKey; sel?: string } => ({
    tab: ADMIN_TAB_KEYS.includes(s.tab as AdminTabKey) ? (s.tab as AdminTabKey) : undefined,
    moved: MOVED_TAB_KEYS.find((k) => k === s.tab || k === s.moved),
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
  }),
  beforeLoad: ({ search: { moved } }) => {
    if (moved === "objects") throw redirect({ to: "/settings/element-roles" });
    if (moved) throw redirect({ to: "/settings/access", search: { tab: moved } });
  },
  component: function AdminRoute() {
    const { tab, sel } = adminRoute.useSearch();
    return <AdminPage tab={tab ?? "members"} selected={sel} />;
  },
});
const accessSettingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/access",
  validateSearch: (s: Record<string, unknown>): { tab?: "identity" | "security" } => ({
    tab: s.tab === "security" ? "security" : s.tab === "identity" ? "identity" : undefined,
  }),
  component: function AccessSettingsRoute() {
    return <AccessSettings tab={accessSettingsRoute.useSearch().tab ?? "identity"} />;
  },
});
const objectRolesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/element-roles",
  component: ObjectRolesPage,
});
// ?area= e ?entity_id= arrivano dal riquadro «Ultime modifiche qui» delle pagine di configurazione.
const auditRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/audit",
  validateSearch: (s: Record<string, unknown>): { area?: string; entity_id?: string } => ({
    area: typeof s.area === "string" && s.area ? s.area : undefined,
    entity_id: typeof s.entity_id === "string" && s.entity_id ? s.entity_id : undefined,
  }),
  component: AuditLog,
});
export const webhooksRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/webhooks",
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
  path: "/invite/$token",
  component: function InviteRoute() {
    const { token } = inviteRoute.useParams();
    return <InvitePage token={token} />;
  },
});
// Consenso al collegamento di un'app con OAuth (server MCP): /authorize?request=<id> o ?error=<codice>.
const ConsentPage = lazyRouteComponent(() => import("./pages/admin/ConnectedApps"), "ConsentPage");
const consentRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/authorize",
  validateSearch: (s: Record<string, unknown>): { request?: string; error?: string; reason?: string } => ({
    request: typeof s.request === "string" && s.request ? s.request : undefined,
    error: typeof s.error === "string" && s.error ? s.error : undefined,
    reason: typeof s.reason === "string" && s.reason ? s.reason : undefined,
  }),
  component: function ConsentRoute() {
    const { request: richiesta, error: errore, reason: motivo } = consentRoute.useSearch();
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
const ModulesConfig = lazyRouteComponent(() => import("./pages/configuration/ModulesConfig"), "ModulesConfig");
const modulesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/modules",
  component: ModulesConfig,
});
const DiscoveryConfig = lazyRouteComponent(() => import("./pages/configuration/DiscoveryConfig"), "DiscoveryConfig");
const discoveryConfigRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/discovery",
  component: DiscoveryConfig,
});
// «Inizia da qui»: una pagina sola. Gli indirizzi delle vecchie schede restano validi.
const AvvioPage = lazyRouteComponent(() => import("./pages/setup/Setup"), "AvvioPage");
type SetupTabKey = "start" | "applied" | "list";
const SETUP_TABS: Record<string, SetupTabKey> = {
  start: "start",
  applied: "applied",
  list: "list",
  models: "start",
  steps: "list",
};
const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/setup",
  validateSearch: (s: Record<string, unknown>): { tab?: SetupTabKey } => ({ tab: SETUP_TABS[String(s.tab)] }),
  component: function SetupRoute() {
    return <AvvioPage tab={setupRoute.useSearch().tab} />;
  },
});
// Ambiente di prova e promuovi: tenant di prova collegato, confronto e promozione.
const ProvaPage = lazyRouteComponent(() => import("./pages/setup/Sandbox"), "ProvaPage");
const sandboxRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/sandbox",
  component: ProvaPage,
});
// Mappa d'insieme dei processi. La guida di avvio è una sola, «Inizia da qui»:
// il vecchio indirizzo del percorso guidato rimanda lì.
const ProcessMapPage = lazyRouteComponent(() => import("./pages/processes/ProcessMapPage"), "ProcessMapPage");
const guideAdminRoutes = [
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/settings/path",
    beforeLoad: () => {
      throw redirect({ to: "/settings/setup" });
    },
  }),
  createRoute({ getParentRoute: () => rootRoute, path: "/process-map", component: ProcessMapPage }),
];
// Organizzazioni (tenant) dall'interfaccia, solo per il superamministratore dell'istanza.
const OrganizationsPage = lazyRouteComponent(() => import("./pages/admin/Organizations"), "OrganizationsPage");
const organizationsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/platform/organizations",
  component: OrganizationsPage,
});
// Revisione degli accessi (docs/development/access-review.md): campagne, conti delle applicazioni,
// scadenze e «Le mie revisioni» per i revisori.
const ReviewsPage = lazyRouteComponent(() => import("./pages/access/ReviewsPage"), "ReviewsPage");
const CampaignPage = lazyRouteComponent(() => import("./pages/access/CampaignPage"), "CampaignPage");
const AppAccountsPage = lazyRouteComponent(() => import("./pages/access/AppAccountsPage"), "AppAccountsPage");
const MyReviewsPage = lazyRouteComponent(() => import("./pages/access/MyReviewsPage"), "MyReviewsPage");
const REVIEW_TABS = ["campaigns", "applications", "deadlines"] as const;
type ReviewTab = (typeof REVIEW_TABS)[number];
const accessReviewsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/access-reviews",
  validateSearch: (s: Record<string, unknown>): { tab?: ReviewTab } => ({
    tab: REVIEW_TABS.includes(s.tab as ReviewTab) ? (s.tab as ReviewTab) : undefined,
  }),
  component: function AccessReviewsRoute() {
    const { tab } = accessReviewsRoute.useSearch();
    return <ReviewsPage tab={tab ?? "campaigns"} />;
  },
});
const accessCampaignRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/access-reviews/$number",
  component: function AccessCampaignRoute() {
    const { number } = accessCampaignRoute.useParams();
    return <CampaignPage key={number} number={number} />;
  },
});
const accessAppRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/access-reviews/applications/$app",
  component: function AccessAppRoute() {
    const { app } = accessAppRoute.useParams();
    return <AppAccountsPage key={app} app={app} />;
  },
});
const EmergencyPage = lazyRouteComponent(() => import("./pages/access/EmergencyPage"), "EmergencyPage");
const emergencyRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/access-emergency",
  component: EmergencyPage,
});
const myReviewsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/access-reviews",
  component: MyReviewsPage,
});
const accessReviewRoutes = [accessReviewsRoute, accessCampaignRoute, accessAppRoute, myReviewsRoute, emergencyRoute];
const accessRoutes = [
  organizationsRoute,
  adminRoute,
  accessSettingsRoute,
  objectRolesRoute,
  auditRoute,
  modulesRoute,
  discoveryConfigRoute,
  setupRoute,
  sandboxRoute,
  webhooksRoute,
  inviteRoute,
  passwordRoute,
  consentRoute,
  ...accessReviewRoutes,
];
// Governance → Rischi e incidenti (piano, passo 20): cruscotto, registri e configurazione.
const RisksPage = lazyRouteComponent(() => import("./pages/risk/Risks"), "RisksPage");
type RiskTabKey = "dashboard" | "risks" | "providers" | "entities" | "incidents" | "settings";
export type RisksSearch = {
  tab?: RiskTabKey;
  q?: string;
  stage?: string;
  level?: string;
  treatment?: string;
  category?: string;
  over?: boolean;
  search?: string;
  all?: boolean;
  severe?: boolean;
  report?: boolean;
  /** Elemento (progetto o richiesta) a cui il rischio nuovo si collega fin dall'inizio. */
  element?: string;
};
const RISK_TAB_KEYS: RiskTabKey[] = ["risks", "providers", "entities", "incidents", "settings"];
export const risksRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/risks",
  // I filtri dei registri stanno nell'indirizzo: tornando «indietro» da un rischio o da un
  // incidente l'elenco è come lo si era lasciato. Rischi: q, fase («tutte» = nessun filtro di fase),
  // livello, trattamento, categoria, oltre; incidenti: cerca, tutti (anche i chiusi), gravi.
  validateSearch: (s: Record<string, unknown>): RisksSearch => ({
    tab: RISK_TAB_KEYS.includes(s.tab as RiskTabKey) ? (s.tab as RiskTabKey) : undefined,
    q: searchText(s.q),
    stage: searchText(s.stage),
    level: searchText(s.level),
    treatment: searchText(s.treatment),
    category: searchText(s.category),
    over: s.over === true || s.over === "true" || s.over === 1 ? true : undefined,
    search: searchText(s.search),
    all: s.all === true || s.all === "true" || s.all === 1 ? true : undefined,
    severe: s.severe === true || s.severe === "true" || s.severe === 1 ? true : undefined,
    report: s.report === true || s.report === "true" || s.report === 1 ? true : undefined,
    element: searchText(s.element),
  }),
  component: function RisksRoute() {
    const { tab } = risksRoute.useSearch();
    return <RisksPage tab={tab ?? "dashboard"} />;
  },
});

// Vista di crisi dell'incidente: una pagina sola, telefono prima.
const IncidentCrisisPage = lazy(() =>
  import("./pages/risk/IncidentCrisis").then((m) => ({ default: m.IncidentCrisisPage })),
);
const crisisRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/crisis/$key",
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
const KnowledgeHome = lazyRouteComponent(() => import("./pages/knowledge/Knowledge"), "KnowledgeHome");
const KnowledgeSpace = lazy(() => import("./pages/knowledge/Knowledge").then((m) => ({ default: m.SpacePage })));
const KnowledgeSettings = lazy(() => import("./pages/knowledge/Knowledge").then((m) => ({ default: m.SpaceSettings })));
const KnowledgePage = lazy(() => import("./pages/knowledge/Knowledge").then((m) => ({ default: m.KnowledgePage })));
const PrivateEditor = lazyRouteComponent(
  () => withTexts("editor", import("./pages/knowledge/KnowledgeEditor")),
  "PrivateEditor",
);
const GlobalSearch = lazyRouteComponent(() => import("./pages/search/GlobalSearch"), "GlobalSearch");
const globalSearchRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/search",
  validateSearch: (s: Record<string, unknown>) => ({ q: searchText(s.q), kind: searchText(s.kind) }),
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
  path: "/documents/drafts/$id",
  component: function DraftRoute() {
    const { id } = kbDraftRoute.useParams();
    return <PrivateEditor key={id} id={id} />;
  },
});
const kbHomeRoute = createRoute({ getParentRoute: () => rootRoute, path: "/documents", component: KnowledgeHome });
const kbSpaceRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/documents/spaces/$space",
  validateSearch: (s: Record<string, unknown>): { q?: string } => ({ q: searchText(s.q) }),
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
  path: "/documents/spaces/$space/settings",
  component: function KnowledgeSettingsRoute() {
    const { space } = kbSettingsRoute.useParams();
    return (
      <Suspense fallback={workLoading}>
        <KnowledgeSettings key={space} spaceKey={space} />
      </Suspense>
    );
  },
});
type KbPageSearch = { view?: "history" | "edit"; v?: number; from?: number; to?: number; approved?: boolean };
const num = (v: unknown) => {
  const n = typeof v === "number" ? v : typeof v === "string" ? Number(v) : NaN;
  return Number.isInteger(n) && n > 0 ? n : undefined;
};
const kbPageRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/documents/$key",
  validateSearch: (s: Record<string, unknown>): KbPageSearch => ({
    view: s.view === "history" || s.view === "edit" ? s.view : undefined,
    v: num(s.v),
    from: num(s.from),
    to: num(s.to),
    approved:
      s.approved === true || s.approved === "true"
        ? true
        : s.approved === false || s.approved === "false"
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
// Modelli comuni a tutti gli spazi: dalla pagina Impostazioni, anche per chi ha solo
// l'area «Documenti».
const ModelliComuniPage = lazyRouteComponent(() => import("./pages/knowledge/CommonModels"), "ModelliComuniPage");
const kbCommonTemplatesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/documents/common-templates",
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
  path: "/architecture/map",
  // ?node= parte da un elemento (chiave, codice o identificativo), con ?stop=1 mostra già chi risente del suo fermo;
  // ?view=network apre la rete completa.
  validateSearch: (s: Record<string, unknown>): { node?: string; view?: "network"; stop?: true } => ({
    node: typeof s.node === "string" && s.node ? s.node : undefined,
    stop: searchFlag(s.stop),
    view: s.view === "network" ? "network" : undefined,
  }),
  component: function EaMapRoute() {
    const { node, view, stop } = eaMapRoute.useSearch();
    return (
      <Suspense fallback={eaLoading}>
        <EaMapPage focus={node} stop={stop} network={view === "network"} />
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
const eaCapabilityRoute = eaPage("/architecture/capability", EaCapabilityPage);
const eaDependenciesRoute = eaPage("/architecture/dependencies", EaDependenciesPage);
const eaRationalizationRoute = eaPage("/architecture/rationalization", EaRationalizationPage);
const eaDiagramsRoute = eaPage("/architecture/diagrams", EaDiagramsPage);
const eaSettingsRoute = eaPage("/architecture/settings", EaSettingsPage);
const eaDiagramRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/architecture/diagrams/$id",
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
// Continuità operativa (docs/development/continuity.md): scheda di Architettura, BIA, piano dei test e configurazione.
const ContinuityPage = lazy(() =>
  import("./pages/continuity/ContinuityPage").then((m) => ({ default: m.ContinuityPage })),
); // i18n-ok: codice TypeScript letto come testo
const BiaListPage = lazy(() => import("./pages/continuity/BiaListPage").then((m) => ({ default: m.BiaListPage }))); // i18n-ok: codice TypeScript letto come testo
const TestPlanPage = lazy(() => import("./pages/continuity/TestPlanPage").then((m) => ({ default: m.TestPlanPage }))); // i18n-ok: codice TypeScript letto come testo
const ContinuityConfigPage = lazy(() =>
  import("./pages/continuity/ContinuityConfigPage").then((m) => ({ default: m.ContinuityConfigPage })),
); // i18n-ok: codice TypeScript letto come testo
const continuityRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/architecture/continuity",
  validateSearch: (s: Record<string, unknown>): { capability?: string; team?: string; kind?: string } => ({
    capability: searchText(s.capability),
    team: searchText(s.team),
    kind: searchText(s.kind),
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
  path: "/architecture/continuity/bia",
  validateSearch: (s: Record<string, unknown>): { capability?: string } => ({ capability: searchText(s.capability) }),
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
  path: "/architecture/continuity/test",
  validateSearch: (s: Record<string, unknown>): { year?: number; row?: string } => {
    const y = num(s.year);
    return { year: y && y >= 2000 && y <= 2100 ? y : undefined, row: searchText(s.row) };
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
const continuityConfigRoute = eaPage("/settings/continuity", ContinuityConfigPage);
// «/continuity» non è una pagina: chi la scrive a mano (o la trova in una nota) arriva alla scheda vera.
const continuityAliasRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/continuity",
  beforeLoad: () => {
    throw redirect({ to: "/architecture/continuity" });
  },
}); // i18n-ok: codice TypeScript letto come testo
const continuityRoutes = [
  continuityRoute,
  continuityBiaRoute,
  continuityTestsRoute,
  continuityConfigRoute,
  continuityAliasRoute,
];

// Gestione dei test (docs/development/test-management.md): piano dei test, cicli, esecuzione e configurazione.
const TestPlanPageTM = lazy(() => import("./pages/test/TestPlanPage").then((m) => ({ default: m.TestPlanPage }))); // i18n-ok: codice TypeScript letto come testo
const testPlanRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/test",
  validateSearch: (s: Record<string, unknown>): { space?: string; folder?: string; q?: string; verifies?: string } => ({
    space: searchText(s.space),
    folder: searchText(s.folder),
    q: searchText(s.q),
    verifies: searchText(s.verifies),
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
  path: "/test/cycles",
  validateSearch: (
    s: Record<string, unknown>,
  ): {
    status?: string;
    q?: string;
    kind?: string;
    app?: string;
    change?: string;
    version?: string;
    progetto?: string;
  } => ({
    status: searchText(s.status),
    q: searchText(s.q),
    kind: searchText(s.kind),
    app: searchText(s.app),
    change: searchText(s.change),
    version: searchText(s.version),
    progetto: searchText(s.progetto),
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
  path: "/test/cycles/$id",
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
  path: "/test/runs/$id",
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
const testConfigRoute = eaPage("/settings/test", TestConfigPageTM);
const MigrationPageTM = lazy(() => import("./pages/test/MigrationPage").then((m) => ({ default: m.MigrationPage }))); // i18n-ok: codice TypeScript letto come testo
const testMigrationRoute = eaPage("/test/migration", MigrationPageTM);
// Test di sicurezza pianificati (modulo DevSecOps): scadenze ed elenco, scheda del test, configurazione.
const SecurityListPage = lazy(() =>
  import("./pages/security/SecurityTestList").then((m) => ({ default: m.SecurityTestList })),
); // i18n-ok: codice TypeScript letto come testo
const SecurityPage = lazy(() => import("./pages/security/SecurityTest").then((m) => ({ default: m.TestSecurityPage }))); // i18n-ok: codice TypeScript letto come testo
const SecurityConfigPage = lazy(() =>
  import("./pages/security/SecurityTestConfig").then((m) => ({ default: m.SecurityTestConfig })),
); // i18n-ok: codice TypeScript letto come testo
const securityListRoute = eaPage("/security/test", SecurityListPage);
const securityTestRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/security/test/$key",
  component: function SecurityTestRoute() {
    const { key } = securityTestRoute.useParams();
    return (
      <Suspense fallback={eaLoading}>
        <SecurityPage refKey={key} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
const securityConfigRoute = eaPage("/settings/security-tests", SecurityConfigPage);
const securityRoutes = [securityListRoute, securityTestRoute, securityConfigRoute];

const testingRoutes = [
  testPlanRoute,
  testCyclesRoute,
  testCycleRoute,
  testRunRoute,
  testConfigRoute,
  testMigrationRoute,
];

// DevSecOps: connettore GitHub e profili di pipeline (Configurazione → Integrazioni → GitHub).
const GitHubPage = lazyRouteComponent(
  () => withTexts("integrations", import("./pages/devsecops/GitHub")),
  "GitHubPage",
);
type GitHubTabKey = "integrations" | "repository" | "profiles" | "syncs";
const GITHUB_TAB_KEYS: GitHubTabKey[] = ["integrations", "repository", "profiles", "syncs"];
export const githubRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/integrations/github",
  validateSearch: (
    s: Record<string, unknown>,
  ): { tab?: GitHubTabKey; sel?: string; integration?: string; app?: string; reason?: string; kind?: string } => ({
    tab: GITHUB_TAB_KEYS.includes(s.tab as GitHubTabKey) ? (s.tab as GitHubTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
    integration: typeof s.integration === "string" && s.integration ? s.integration : undefined,
    // Ritorno da GitHub dopo la creazione o l'installazione di una App (manifest.go).
    app: s.app === "installed" || s.app === "error" ? s.app : undefined,
    reason: typeof s.reason === "string" && s.reason ? s.reason.slice(0, 300) : undefined,
    kind: s.kind === "read" || s.kind === "actions" ? s.kind : undefined,
  }),
  component: function GitHubRoute() {
    const { tab, sel, integration: integrazione, app, reason: motivo, kind: tipo } = githubRoute.useSearch();
    // Al ritorno da GitHub si apre il pannello dell'integrazione appena collegata.
    const open = sel ?? (app && tab === undefined ? integrazione : undefined);
    return (
      <GitHubPage
        tab={tab ?? "integrations"}
        sel={open}
        integration={integrazione}
        ret={{ app, reason: motivo, kind: tipo }}
      />
    );
  },
}); // i18n-ok: codice TypeScript letto come testo

// DevSecOps: connettore GitLab (Configurazione → Integrazioni → GitLab).
const GitLabPage = lazyRouteComponent(
  () => withTexts("integrations", import("./pages/devsecops/GitLab")),
  "GitLabPage",
);
type GitLabTabKey = "integrations" | "projects" | "profiles" | "syncs";
const GITLAB_TAB_KEYS: GitLabTabKey[] = ["integrations", "projects", "profiles", "syncs"];
export const gitlabRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/integrations/gitlab",
  validateSearch: (s: Record<string, unknown>): { tab?: GitLabTabKey; sel?: string; integration?: string } => ({
    tab: GITLAB_TAB_KEYS.includes(s.tab as GitLabTabKey) ? (s.tab as GitLabTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
    integration: typeof s.integration === "string" && s.integration ? s.integration : undefined,
  }),
  component: function GitLabRoute() {
    const { tab, sel, integration: integrazione } = gitlabRoute.useSearch();
    return <GitLabPage tab={tab ?? "integrations"} sel={sel} integration={integrazione} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// DevSecOps: connettore Gitea (Configurazione → Integrazioni → Gitea).
const GiteaPage = lazyRouteComponent(() => withTexts("integrations", import("./pages/devsecops/Gitea")), "GiteaPage");
type GiteaTabKey = "integrations" | "repository" | "profiles" | "syncs";
const GITEA_TAB_KEYS: GiteaTabKey[] = ["integrations", "repository", "profiles", "syncs"];
export const giteaRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/integrations/gitea",
  validateSearch: (s: Record<string, unknown>): { tab?: GiteaTabKey; sel?: string; integration?: string } => ({
    tab: GITEA_TAB_KEYS.includes(s.tab as GiteaTabKey) ? (s.tab as GiteaTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
    integration: typeof s.integration === "string" && s.integration ? s.integration : undefined,
  }),
  component: function GiteaRoute() {
    const { tab, sel, integration: integrazione } = giteaRoute.useSearch();
    return <GiteaPage tab={tab ?? "integrations"} sel={sel} integration={integrazione} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// DevSecOps: connettore ServiceNow in sola lettura (Configurazione → Integrazioni → ServiceNow).
const ServiceNowPage = lazyRouteComponent(() => import("./pages/devsecops/ServiceNow"), "ServiceNowPage");
type ServiceNowTabKey = "integrations" | "services" | "incidents" | "syncs";
const SERVICENOW_TAB_KEYS: ServiceNowTabKey[] = ["integrations", "services", "incidents", "syncs"];
export const servicenowRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/integrations/servicenow",
  validateSearch: (s: Record<string, unknown>): { tab?: ServiceNowTabKey; sel?: string; integration?: string } => ({
    tab: SERVICENOW_TAB_KEYS.includes(s.tab as ServiceNowTabKey) ? (s.tab as ServiceNowTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
    integration: typeof s.integration === "string" && s.integration ? s.integration : undefined,
  }),
  component: function ServiceNowRoute() {
    const { tab, sel, integration: integrazione } = servicenowRoute.useSearch();
    return <ServiceNowPage tab={tab ?? "integrations"} sel={sel} integration={integrazione} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// DevSecOps: connettore ALM / Quality Center in sola lettura (Configurazione → Integrazioni → ALM).
const AlmPage = lazyRouteComponent(() => import("./pages/devsecops/Alm"), "AlmPage");
type AlmTabKey = "integrations" | "units" | "testset" | "syncs";
const ALM_TAB_KEYS: AlmTabKey[] = ["integrations", "units", "testset", "syncs"];
export const almRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/integrations/alm",
  validateSearch: (s: Record<string, unknown>): { tab?: AlmTabKey; sel?: string; integration?: string } => ({
    tab: ALM_TAB_KEYS.includes(s.tab as AlmTabKey) ? (s.tab as AlmTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
    integration: typeof s.integration === "string" && s.integration ? s.integration : undefined,
  }),
  component: function AlmRoute() {
    const { tab, sel, integration: integrazione } = almRoute.useSearch();
    return <AlmPage tab={tab ?? "integrations"} sel={sel} integration={integrazione} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// DevSecOps: connettore SonarQube in sola lettura (Configurazione → Integrazioni → SonarQube).
const SonarPage = lazyRouteComponent(() => import("./pages/devsecops/Sonar"), "SonarPage");
type SonarTabKey = "integrations" | "projects" | "syncs";
const SONAR_TAB_KEYS: SonarTabKey[] = ["integrations", "projects", "syncs"];
export const sonarRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/integrations/sonar",
  validateSearch: (s: Record<string, unknown>): { tab?: SonarTabKey; sel?: string; integration?: string } => ({
    tab: SONAR_TAB_KEYS.includes(s.tab as SonarTabKey) ? (s.tab as SonarTabKey) : undefined,
    sel: typeof s.sel === "string" && s.sel ? s.sel : undefined,
    integration: typeof s.integration === "string" && s.integration ? s.integration : undefined,
  }),
  component: function SonarRoute() {
    const { tab, sel, integration: integrazione } = sonarRoute.useSearch();
    return <SonarPage tab={tab ?? "integrations"} sel={sel} integration={integrazione} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// Conformità (piano, passo 20): Governance → Conformità, caricata alla prima visita. Scheda,
// normativa, requisito aperto, perimetro e stato delle evidenze stanno nella query.
const CompliancePage = lazy(() => import("./pages/grc/Compliance").then((m) => ({ default: m.Compliance }))); // i18n-ok: codice TypeScript letto come testo
const COMPLIANCE_TAB_KEYS = [
  "overview",
  "regulations",
  "applications",
  "controls",
  "mapping",
  "evidence",
  "catalogs",
  "rules",
] as const;
type ComplianceTabKey = (typeof COMPLIANCE_TAB_KEYS)[number];
export const complianceRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/compliance",
  validateSearch: (
    s: Record<string, unknown>,
  ): { tab?: ComplianceTabKey; regulation?: string; perimeter?: string; status?: string; requirement?: string } => ({
    tab: COMPLIANCE_TAB_KEYS.includes(s.tab as ComplianceTabKey) ? (s.tab as ComplianceTabKey) : undefined,
    regulation: searchText(s.regulation),
    perimeter: searchText(s.perimeter),
    status: searchText(s.status),
    requirement: searchText(s.requirement),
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
// Spazio dell'auditor: incarico, avanzamento, campioni, richieste e rilievi.
const AuditSpace = lazyRouteComponent(() => import("./pages/audit/AuditSpace"), "AuditSpace");
export const auditSpaceRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/audit-space",
  validateSearch: (s: Record<string, unknown>): { assignment?: string } => ({ assignment: searchText(s.assignment) }),
  component: function AuditSpaceRoute() {
    const { assignment: incarico } = auditSpaceRoute.useSearch();
    return <AuditSpace incarico={incarico} />;
  },
}); // i18n-ok: codice TypeScript letto come testo
// Vista DPO: trattamenti, DPIA, violazioni dei dati e flussi; si carica alla prima visita.
const PrivacyPage = lazy(() =>
  withTexts("privacy", import("./pages/privacy/Privacy")).then((m) => ({ default: m.PrivacyPage })),
); // i18n-ok: codice TypeScript letto come testo
const PRIVACY_TABS = ["processing", "dpia", "breaches", "flows"] as const;
export const privacyRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/privacy",
  validateSearch: (s: Record<string, unknown>): { tab?: (typeof PRIVACY_TABS)[number] } => ({
    tab: PRIVACY_TABS.includes(s.tab as (typeof PRIVACY_TABS)[number])
      ? (s.tab as (typeof PRIVACY_TABS)[number])
      : undefined,
  }),
  component: function PrivacyRoute() {
    const { tab: scheda } = privacyRoute.useSearch();
    return (
      <Suspense fallback={workLoading}>
        <PrivacyPage tab={scheda ?? "overview"} />
      </Suspense>
    );
  },
}); // i18n-ok: codice TypeScript letto come testo
const grcRoutes = [complianceRoute, auditSpaceRoute, privacyRoute];
// Import di progetti da Jira, YouTrack e CSV (docs/import.md); si carica alla prima visita.
const ImportHub = lazyRouteComponent(() => withTexts("imports", import("./pages/importer/ImportHub")), "ImportHub");
const IMPORT_WHAT = ["work", "applications", "costs", "organization", "groups"] as const;
export const importRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings/import",
  validateSearch: (s: Record<string, unknown>): { run?: string; what?: (typeof IMPORT_WHAT)[number] } => ({
    run: typeof s.run === "string" && s.run ? s.run : undefined,
    what: IMPORT_WHAT.find((k) => k === s.what),
  }),
  component: function ImportRoute() {
    const { run, what: cosa } = importRoute.useSearch();
    return <ImportHub runId={run} cosa={cosa} />;
  },
}); // i18n-ok: codice TypeScript letto come testo

// Liste con filtri visuali, viste salvate e tabella generica: impatti, applicazioni, asset,
// rischi, incidenti, controlli, documenti (piano, passo 16; pages/elements/Lists.tsx).
// Indice degli elenchi (menu snello): la voce «Elenchi» del menu porta qui.
const listsIndexRoute = createRoute({ getParentRoute: () => rootRoute, path: "/lists", component: ListsIndex }); // i18n-ok: codice TypeScript letto come testo
export const listRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/lists/$list",
  validateSearch: validateListSearch,
  component: Lists,
}); // i18n-ok: codice TypeScript letto come testo

// Progetti: elenco, nuovo progetto, piano a tutta pagina, impostazioni.
const ProjectsPage = lazyRouteComponent(() => import("./pages/projects/ProjectsList"), "ProjectsPage");
const NewProjectPage = lazyRouteComponent(() => import("./pages/projects/ProjectsList"), "NewProjectPage");
const ProjectPlanRoute = lazyRouteComponent(() => import("./pages/projects/ProjectPlan"), "ProjectPlanRoute");
const ProjectSettingsPage = lazyRouteComponent(() => import("./pages/projects/ProjectSettings"), "ProjectSettingsPage");
const PianoDocConfigPage = lazyRouteComponent(
  () => import("./pages/projects/DocumentPlanConfig"),
  "PianoDocumentaleConfigPage",
);
const ModelliPianoPage = lazyRouteComponent(() => import("./pages/projects/PlanModelsConfig"), "ModelliPianoPage");
const ProjectConfigPage = lazyRouteComponent(() => import("./pages/configuration/ConfigProject"), "ConfigProject");
const FascicoloPage = lazyRouteComponent(() => import("./pages/projects/Dossier"), "FascicoloPage");
const DocumentoStampaPage = lazyRouteComponent(() => import("./pages/projects/Dossier"), "DocumentoStampaPage");
const OversightPage = lazyRouteComponent(() => import("./pages/oversight/Oversight"), "OversightPage");
export const oversightRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/projects/oversight",
  validateSearch: (s: Record<string, unknown>): OversightSearch => ({
    tab: s.tab === "waits" || s.tab === "skipped" || s.tab === "times" ? s.tab : undefined,
    project: searchText(s.project),
    pm: searchText(s.pm),
    unit: searchText(s.unit),
  }),
  component: OversightPage,
}); // i18n-ok: codice TypeScript letto come testo
// Rimando: /projects/PRJ-5 porta alla pagina vera del progetto.
const projectDeferralRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/projects/$key",
  beforeLoad: ({ params }) => {
    throw redirect({ to: "/e/$key", params: { key: params.key } });
  },
}); // i18n-ok: codice TypeScript letto come testo
const projectRoutes = [
  createRoute({ getParentRoute: () => rootRoute, path: "/settings/project", component: ProjectConfigPage }), // i18n-ok: codice TypeScript letto come testo
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/settings/document-plan",
    component: PianoDocConfigPage,
  }), // i18n-ok: codice TypeScript letto come testo
  createRoute({
    getParentRoute: () => rootRoute,
    path: "/settings/plan-templates",
    component: ModelliPianoPage,
  }), // i18n-ok: codice TypeScript letto come testo
  createRoute({ getParentRoute: () => rootRoute, path: "/projects/$key/dossier", component: FascicoloPage }), // i18n-ok: codice TypeScript letto come testo
  createRoute({ getParentRoute: () => rootRoute, path: "/documents/print/$key", component: DocumentoStampaPage }), // i18n-ok: codice TypeScript letto come testo
  createRoute({ getParentRoute: () => rootRoute, path: "/projects", component: ProjectsPage }), // i18n-ok: codice TypeScript letto come testo
  createRoute({ getParentRoute: () => rootRoute, path: "/projects/new", component: NewProjectPage }), // i18n-ok: codice TypeScript letto come testo
  createRoute({ getParentRoute: () => rootRoute, path: "/projects/$key/plan", component: ProjectPlanRoute }), // i18n-ok: codice TypeScript letto come testo
  projectDeferralRoute,
  oversightRoute,
  createRoute({ getParentRoute: () => rootRoute, path: "/settings/projects", component: ProjectSettingsPage }), // i18n-ok: codice TypeScript letto come testo
];

// AI: impostazioni e consumo, per chi amministra l'organizzazione.
const AiConfigPage = lazyRouteComponent(() => import("./pages/ai/AiConfig"), "AiConfig");
const AiUsagePage = lazyRouteComponent(() => import("./pages/ai/AiUsage"), "AiUsage");
const aiRoutes = [
  createRoute({ getParentRoute: () => rootRoute, path: "/settings/ai", component: AiConfigPage }), // i18n-ok: codice TypeScript letto come testo
  createRoute({ getParentRoute: () => rootRoute, path: "/settings/ai/usage", component: AiUsagePage }), // i18n-ok: codice TypeScript letto come testo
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
    homeRoute,
    chartsRoute,
    chartRoute,
    processesRoute,
    processRoute,
    automationsRoute,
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
    myUnitsRoute,
    reorgsRoute,
    calendarsRoute,
    criticalityConfigRoute,
    standardModelsRoute,
    indicatorsRoute,
    indicatorsConfigRoute,
    monitoringRoute,
    ...reviewRoutes,
    ...elementRoutes,
    ...workRoutes,
    ...tempoRoutes,
    ...progressRoutes,
    ...providersRoutes,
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
    ...securityRoutes,
    risksRoute,
    crisisRoute,
    ...grcRoutes,
    importRoute,
    configHomeRoute,
    ...guideAdminRoutes,
    involveRoute,
    actionRoute,
    ...projectRoutes,
    ...aiRoutes,
  ]),
  defaultPreload: "intent",
  defaultNotFoundComponent: NotFound,
  scrollRestoration: scrollingToHandle,
}); // i18n-ok: codice TypeScript letto come testo

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
