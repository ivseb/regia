import { RelatedDiagrams } from "./ea/Proposal";
import { PlanField } from "./Scope";
// Pagina di dettaglio completa di un elemento (/e/CHIAVE, alias /richieste/CHIAVE), valida
// per tutti i tipi. Desktop: intestazione con titolo modificabile, fase e passaggi; colonna
// principale con descrizione e schede; colonna laterale stretta con fase, campi, persone,
// date, collegamenti e osservatori. Telefono: una colonna, i campi in alto e le schede in una
// barra scorrevole. Riusa le sezioni del dettaglio (ElementSections, Collaboration, ecc.).
import type { TabKey } from "../routeSearch";
export type { TabKey } from "../routeSearch";

import { centerTab } from "../TabRail";
import { Fragment, Suspense, lazy, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { reviewsApi } from "../reviewsApi";
import { api, collab, type ElementDetail } from "../api";
import { aiApi } from "../aiApi";
import { fieldsApi, type AddLinkType, type LinkedElement } from "../fieldsApi";
import {
  CLICK_TO_EDIT,
  CustomFields,
  EditLink,
  ReadOnlyProvider,
  readOnlyReason,
  useCanEditData,
  useReadOnlyReason,
  useSaveField,
} from "../fields";
import { hasDataElsewhere } from "./CampiAltrove";
import { CosaSiChiede, senzaCosaSiChiede } from "./CosaSiChiede";
import { Markdown } from "../markdown";
import { EntitySelect, Select } from "../select";
import type { Key } from "../i18n/core";
import { ConfidentialLabel } from "../riservatezza";
import { ConfidentialSide } from "./Riservatezza";
import { ElementTitle, ErrorNote, SectionTitle, StageGate, date, euro, Loading, mainPath, useInvioUnico } from "../ui";
import { CatalogId } from "../catalogId";
import { ImpactFacts, TechnicalAnalysis } from "./Analysis";
import { Attachments, CommentComposer, CommentItem, FollowButton, useScrollToHash } from "./Collaboration";
import {
  ApplicationFacts,
  Approvals,
  DemandFacts,
  awaitsMyDecision,
  describe,
  fieldNamesOf,
  useRefreshElement,
} from "./ElementSections";
import { gruppoDi, raggruppa } from "./schedeGruppi";
import { Transitions, backLine, vaInAltro } from "./Passaggi";
import type { Passaggio } from "../indietroApi";
import { CorreggiFaseFatto, CorreggiFasePanel } from "./CorreggiFase";
import { useCorreggiDaBlocco } from "./Blocchi";
import { REMEDY_EVENT, announceRemedy, remedyTarget, takeRemedy, type Remedy, type RemedyEvent } from "./Rimedio";
import { ProposteProcesso } from "./ProposteProcesso";
import { ChiediRitiro } from "./ChiediRitiro";
import { ProponiComitato, useProposteComitato } from "./ProponiComitato";
import { ChiediChiarimento, useChiarimenti } from "./ChiediChiarimento";
import { indietroApi } from "../indietroApi";
import { useStateName } from "../stateLabels";
import { useMe } from "../shell";
import { moduleOn } from "../modules";
import { Evaluation } from "./Evaluation";
import { IncidentBand } from "./IncidentBand";
import { adminApproval, yourApproval } from "./DecidiPasso";
import { RequestFinance } from "./RequestFinance";
import { useNarrow } from "./timeline";
import { WorkSidebar } from "./WorkSections";
import { FollowersList, LabelsSide, WorkActionPanel, useWorkActions, type WorkAction } from "./LavoroGestibile";
import { roleKeys, ruoliApi } from "../ruoliApi";
import { Benefici } from "./Benefici";
import { CriteriInVista, RegistraOre } from "./LavoroInVista";
// Persone e ruoli con l'editor dei ruoli e il Responsabile (verifica di usabilità, N1 e G14).
import { PeopleRoles } from "./PeopleRoles";
// Sintesi di scheda (proposta 2): richiesta «decisione prima» e applicazione 360.
import { Application360, RequestSummaryTab } from "./Scheda";
import { PercorsoPanel } from "./Percorso";
// Knowledge (piano, passo 19): documenti collegati; le pagine si aprono nella vista dei documenti.
import { LinkedDocuments } from "./KnowledgeSections";
import { Navigate } from "@tanstack/react-router";
import { ago } from "../ui";
import { useT } from "../i18n/react";
import { fmtDateTime } from "../i18n/format";
import { useTypeNames, useWorkTypes } from "../typesApi";
import { FaseChip } from "../faseChip";
import { FaseProgetto } from "./progetti/FaseProgetto";
import { LavoroAree } from "./progetti/LavoroAree";
import { PartiFerme, usePartiFerme } from "./progetti/PartiFerme";
import { TypeMark } from "./work-ui";
import { TermHint, type TermKey } from "../help";
// Vista breve della richiesta e del progetto per chi non pianifica (verifica di usabilità, G15).
import { BRIEF_TYPES, BriefSwitch, useBriefPref } from "./VistaBreveScelta";
import { Altro } from "../pulizia";
const RequestBrief = lazy(() => import("./VistaBreve").then((m) => ({ default: m.RequestBrief })));
const ProjectBrief = lazy(() => import("./VistaBreve").then((m) => ({ default: m.ProjectBrief })));

type T = ReturnType<typeof useT>;

const ReviewsSection = lazy(() => import("./ReviewsSection"));
// Assistente nella scheda (AI, ondata 3): si carica solo con l'AI accesa e le funzioni pronte.
const WikiAdd = lazy(() => import("./WikiAdd").then((m) => ({ default: m.WikiAdd })));
const CardAssistant = lazy(() => import("./CardAssistant").then((m) => ({ default: m.CardAssistant })));
const CodiceSection = lazy(() => import("./CodiceSection"));
// Status report della richiesta (piano, passo 13): scheda «Stato», caricata alla prima apertura.
const StatusReportsTab = lazy(() => import("./StatusReports").then((m) => ({ default: m.StatusReportsTab })));

// Requisiti, verifica e deroghe (piano, passi 5 e 6): si caricano alla prima apertura.
const RequirementsSection = lazy(() => import("./Requirements"));
const ProjectRequirements = lazy(() => import("./progetti/RequisitiProgetto"));
const TestSicurezzaBody = lazy(() =>
  import("./sicurezza/TestSicurezza").then((m) => ({ default: m.TestSicurezzaBody })),
);
const RequirementDetail = lazy(() => import("./Requirements").then((m) => ({ default: m.RequirementDetail })));
const ExceptionDetail = lazy(() => import("./Requirements").then((m) => ({ default: m.ExceptionDetail })));
// Architettura enterprise (piano, passo 20): capability, dipendenze, TIME e tecnologie.
const RiunitaIn = lazy(() => import("./devsecops/RiunisciProdotto").then((m) => ({ default: m.RiunitaIn })));
const SchedaTerzeParti = lazy(() =>
  import("./devsecops/SchedaTerzeParti").then((m) => ({ default: m.SchedaTerzeParti })),
);
const ContestoApplicazione = lazy(() =>
  import("./ContestoApplicazione").then((m) => ({ default: m.ContestoApplicazione })),
);
const EaSection = lazy(() => import("./ea/EaSection").then((m) => ({ default: m.EaSection })));
// Continuità operativa: «Impatto nel tempo» della BIA ed «Esito» del test di resilienza.
const BiaSection = lazy(() => import("./continuita/BiaSection").then((m) => ({ default: m.BiaSection })));
const TestSection = lazy(() => import("./continuita/TestSection").then((m) => ({ default: m.TestSection })));
// Rischi, incidenti e fornitori ICT (piano, passo 20).
const GrcDetail = lazy(() => import("./RiskDetail"));
const GRC_TYPES = ["risk", "incident", "ict_provider"];
// GRC assistito (AI, ondata 5): solo con l'AI accesa e la funzione «grc» pronta.
const GrcElementAssist = lazy(() => import("./GrcAssistant"));

// DevSecOps (piano, passo 21): scheda «Produzione» dell'asset e «Servizi e rilasci» dell'applicazione.
const ProductionPanel = lazy(() => import("./Devsecops").then((m) => ({ default: m.ProductionPanel })));
// Gate di rilascio (fase 4): scheda dell'applicazione e della richiesta.
const GatePanel = lazy(() => import("./GatePanel").then((m) => ({ default: m.GatePanel })));
// Metriche di consegna DORA (fase 5a): riquadro sopra il pannello dell'applicazione e dell'asset.
const DoraCard = lazy(() => import("./Dora").then((m) => ({ default: m.DoraCard })));
// ServiceNow (sola lettura): ultimi incidenti e change dell'applicazione, solo se ce ne sono.
const ServiceNowAppSection = lazy(() =>
  import("./ServiceNowRecords").then((m) => ({ default: m.ServiceNowAppSection })),
);
// DevSecOps: qualità del codice dal connettore Sonar in sola lettura (SonarQuality.tsx).
const SonarAppSection = lazy(() => import("./SonarQuality").then((m) => ({ default: m.SonarAppSection })));

// Eliminare un elemento di catalogo senza storia (verifica di usabilità, F20).
const EliminaElemento = lazy(() => import("./EliminaElemento"));
const DELETABLE_TYPES = ["application", "logical_asset", "risk", "ict_provider", "control"];

// Conformità (piano, passo 20): sezioni del controllo, dell'evidenza, dell'applicazione e del requisito.
const ControlSection = lazy(() => import("./ComplianceSections").then((m) => ({ default: m.ControlSection })));
const EvidenceSection = lazy(() => import("./ComplianceSections").then((m) => ({ default: m.EvidenceSection })));
const ApplicationCompliance = lazy(() =>
  import("./ComplianceSections").then((m) => ({ default: m.ApplicationCompliance })),
);
const RequirementLinks = lazy(() => import("./ComplianceSections").then((m) => ({ default: m.RequirementLinks })));

import {
  AGENDA_TYPES,
  PortaAComitato,
  PrenotazioniElemento,
  useNumeroPrenotazioni,
  usePortaAComitato,
} from "./agenda/AgendaElemento";

// Gestione dei test (docs/sviluppo/test-management.md): passi del caso e copertura di story, epic, bug e requisiti.
const ChangeGuide = lazy(() => import("./change/DeliveryGuide").then((m) => ({ default: m.ChangeGuide })));
const ChangeSection = lazy(() => import("./change/ChangeSection").then((m) => ({ default: m.ChangeSection })));
const CaseFactsSide = lazy(() => import("./test/CaseSection").then((m) => ({ default: m.CaseFactsSide })));
const CaseSection = lazy(() => import("./test/CaseSection").then((m) => ({ default: m.CaseSection })));
const CoverageBlock = lazy(() => import("./test/CoverageBlock").then((m) => ({ default: m.CoverageBlock })));
const TraceabilityTab = lazy(() => import("./test/Accettazione").then((m) => ({ default: m.TraceabilityTab })));
const COVERED_TYPES = ["story", "epic", "bug", "requirement"];
// Story proposte dall'AI nella scheda di un epic, sotto la descrizione (funzione «story», docs/sviluppo/ai.md).
const AiStoryProposals = lazy(() => import("./AiStoryProposals").then((m) => ({ default: m.AiStoryProposals })));

// Progetti (replica/progetti.md, passi 1 e 2): Panoramica del PM, Piano, Work package e Milestone del
// progetto; «Dettagli» delle voci di piano; il progetto della richiesta nella scheda «Piano».
const ProjectOverview = lazy(() => import("./progetti/ProjectOverview").then((m) => ({ default: m.ProjectOverview })));
const ProgramOverview = lazy(() => import("./progetti/ProgramOverview").then((m) => ({ default: m.ProgramOverview })));
const ProjectPlanTab = lazy(() => import("./progetti/ProjectPlan").then((m) => ({ default: m.ProjectPlanTab })));
const WorkPackagesTab = lazy(() => import("./progetti/ProjectTables").then((m) => ({ default: m.WorkPackagesTab })));
const MilestonesTab = lazy(() => import("./progetti/ProjectTables").then((m) => ({ default: m.MilestonesTab })));
const PlanItemPanel = lazy(() => import("./progetti/PlanItemPanel").then((m) => ({ default: m.PlanItemPanel })));
const RequestProjectBanner = lazy(() =>
  import("./progetti/RequestProject").then((m) => ({ default: m.RequestProjectBanner })),
);
const WorkDoneNow = lazy(() => import("./LavoroFinito").then((m) => ({ default: m.WorkDoneNow })));
const ApplicationProjects = lazy(() =>
  import("./progetti/ApplicationProjects").then((m) => ({ default: m.ApplicationProjects })),
);
const ProjectDocuments = lazy(() =>
  import("./progetti/ProjectDocuments").then((m) => ({ default: m.ProjectDocuments })),
);
const PLAN_ITEM_TYPES = ["work_package", "plan_activity", "milestone"];

type Tab = { key: TabKey; label: string; count?: number };

/**
 * La richiesta ha già raggiunto la fase indicata del percorso principale? Vero anche se il processo non ha
 * quella fase o se la richiesta è fuori percorso (sospesa, respinta): lì non si nasconde nulla.
 */
/** La richiesta ha raggiunto la fase con quel significato (bozza, valutazione, approvata…: lo dichiara il processo). */
function reached(d: ElementDetail, meaning: string): boolean {
  const path = mainPath(d.phases);
  const target = path.findIndex((p) => p.meaning === meaning);
  const at = path.findIndex((p) => p.name === d.element.state);
  return target < 0 || at < 0 || at >= target;
}

/**
 * Schede presenti per tipo di elemento. Nella richiesta (G15) Requisiti compare dalla Valutazione, Piano e
 * Gate di rilascio dalla Pianificazione; la scheda chiesta dal link (only) resta sempre.
 */
function tabsFor(
  t: T,
  d: ElementDetail,
  tn: ReturnType<typeof useTypeNames>,
  projectsOn = false,
  testingOn = false,
  only?: TabKey,
  bookings = 0,
  noReviews = false,
): Tab[] {
  const ty = d.element.type;
  const tabs: Tab[] = [];
  const req = ty === "business_request";
  // Quando è il progetto a portare avanti la richiesta (project_led), requisiti, impatti nel tempo e gate di rilascio
  // stanno sul progetto: sulla richiesta la scheda c'è solo se un indirizzo la chiede.
  const led = req && !!d.project_led;
  const show = (k: TabKey, meaning: string, onProject = false) =>
    !req || k === only || (reached(d, meaning) && !(onProject && led));
  // La sintesi apre la richiesta («decisione prima») e l'applicazione (vista 360).
  if (ty === "business_request" || ty === "application") tabs.push({ key: "sintesi", label: t("scheda.tab") });
  // Il progetto si apre sulla Panoramica del PM; Piano, Work package e Milestone vengono dopo l'attività.
  // Il programma, come il progetto, si apre sulla Panoramica (numeri aggregati e roadmap dei suoi progetti).
  if (ty === "project" || ty === "program") tabs.push({ key: "panoramica", label: t("progetti.tab.overview") });
  // Il work package è la parte del progetto di chi la segue: si apre sul suo cruscotto, poi piano, conti e dati.
  if (ty === "work_package")
    tabs.push(
      { key: "panoramica", label: t("progetti.cruscotto.tab.part") },
      { key: "piano", label: t("progetti.cruscotto.tab.plan") },
      { key: "conti", label: t("progetti.cruscotto.tab.money") },
    );
  if (PLAN_ITEM_TYPES.includes(ty))
    tabs.push({
      key: "dettagli",
      label: ty === "work_package" ? t("progetti.cruscotto.tab.data") : t("lavoro.elementpage.tabDetails"),
    });
  tabs.push({ key: "attivita", label: t("lavoro.elementpage.tabActivity") });
  if (
    ty === "business_request" ||
    d.impact ||
    d.application ||
    ty === "review" ||
    ty === "requirement" ||
    ty === "exception"
  )
    tabs.push({
      key: "dettagli",
      label:
        ty === "requirement"
          ? t("lavoro.elementpage.tabVerification")
          : req
            ? t("lavoro.elementpage.tabRequestData")
            : t("lavoro.elementpage.tabDetails"),
    });
  if (GRC_TYPES.includes(ty) && !tabs.some((x) => x.key === "dettagli"))
    tabs.push({ key: "dettagli", label: t("lavoro.elementpage.tabDetails") });
  // Asset logico e capability: la scheda con l'architettura (EaSection) era disegnata ma senza scheda che la aprisse.
  if ((ty === "logical_asset" || ty === "capability") && !tabs.some((x) => x.key === "dettagli"))
    tabs.push({ key: "dettagli", label: t("lavoro.elementpage.tabDetails") });
  // Conformità (piano, passo 20): controlli ed evidenze hanno la loro scheda di dettaglio.
  if (ty === "control" || ty === "evidence")
    tabs.push({
      key: "dettagli",
      label: ty === "control" ? t("lavoro.elementpage.tabCompliance") : t("lavoro.elementpage.tabEvidence"),
    });
  if (ty === "bia") tabs.push({ key: "dettagli", label: t("continuita.biaSection.title") });
  if (ty === "resilience_test") tabs.push({ key: "dettagli", label: t("continuita.test.title") });
  if (ty === "test_case") tabs.push({ key: "dettagli", label: t("testing.steps.title") });
  if (ty === "change") tabs.push({ key: "dettagli", label: t("change.tab") });
  if (ty === "security_test") tabs.push({ key: "dettagli", label: t("sicurezza.summary") });
  if (testingOn && COVERED_TYPES.includes(ty)) tabs.push({ key: "test", label: t("testing.coverage.title") });
  if (ty === "business_request")
    tabs.push({ key: "analisi", label: led ? t("lavoro.elementpage.tabAreas") : t("lavoro.elementpage.tabAnalysis") });
  // Senza valutazioni sulla richiesta (le fa il progetto) la scheda sarebbe vuota: non c'è, salvo che sia chiesta dal link.
  const reviewsHere = !(req && noReviews && only !== "valutazioni");
  if ((ty === "business_request" && reviewsHere) || ty === "impact")
    tabs.push({ key: "valutazioni", label: t("lavoro.elementpage.tabReviews") });
  // Valutazioni sul progetto e sul work package (docs/sviluppo/valutazioni-progetto.md).
  if (ty === "project" || ty === "work_package")
    tabs.push({ key: "valutazioni", label: t("lavoro.elementpage.tabReviews") });
  if ((ty === "business_request" && reviewsHere && show("requisiti", "valutazione", true)) || ty === "impact")
    tabs.push({ key: "requisiti", label: t("lavoro.elementpage.tabRequirements") });
  // Il progetto può avere requisiti propri anche senza una richiesta di origine.
  if (ty === "project") tabs.push({ key: "requisiti", label: t("lavoro.elementpage.tabRequirements") });
  if ((ty === "business_request" && show("piano", "approvata", true)) || ty === "project")
    tabs.push({ key: "piano", label: req ? t("ondata2.c.plan.tab") : t("lavoro.elementpage.tabPlan") });
  if (ty === "project")
    tabs.push(
      { key: "wp", label: tn.plural("work_package", t("progetti.tab.workPackages")) },
      { key: "milestone", label: t("progetti.tab.milestones") },
    );
  // Lo status report passa sul progetto (progetti.md, passo 5): la scheda «Stato» c'è anche lì.
  if (ty === "business_request" || ty === "project")
    tabs.push({ key: "stato", label: t("lavoro.elementpage.tabStatus") });
  if (ty === "logical_asset") tabs.push({ key: "produzione", label: t("lavoro.elementpage.tabProduction") });
  if (ty === "application") tabs.push({ key: "produzione", label: t("lavoro.elementpage.tabServices") });
  // Il gate sta dove si lavora: sull'applicazione, sulla richiesta e sul change (il release manager porta avanti il change).
  if (ty === "application" || ty === "change" || (ty === "business_request" && show("gate", "approvata", true)))
    tabs.push({ key: "gate", label: t("lavoro.elementpage.tabGate") });
  // Passo 6 dei progetti: i progetti che toccano l'applicazione, nel tempo, con i conflitti.
  if (ty === "application" && projectsOn)
    tabs.push({ key: "progetti", label: tn.plural("project", t("progetti.passo6.app.tab")) });
  // Le prenotazioni agli organi si vedono dove sta il passo: nelle approvazioni (P14), anche se non c'è un'approvazione.
  if (ty === "business_request" || d.approvals.length > 0 || (AGENDA_TYPES.includes(ty) && bookings > 0))
    tabs.push({ key: "approvazioni", label: t("lavoro.elementpage.tabApprovals"), count: d.approvals.length });
  if (ty === "project") tabs.push({ key: "documenti", label: t("progetti.documenti.tab") });
  if (ty === "project" && testingOn) tabs.push({ key: "tracciabilita", label: t("tracciabilita.tab") });
  tabs.push({ key: "allegati", label: t("lavoro.elementpage.tabAttachments") });
  return tabs;
}

/**
 * Scheda con cui si apre il dettaglio quando il link non ne indica una: la decisione in attesa per chi
 * deve decidere; poi «Dettagli» per gli incidenti e «Conformità» per i controlli; poi la scheda utile per il ruolo
 * che ha sull'elemento; altrimenti la sintesi (richiesta e applicazione) o l'attività (con i commenti).
 * Un link a #commenti (notifiche, menzioni) apre l'attività, dove stanno i commenti.
 */
function defaultTab(d: ElementDetail, tabs: Tab[], memberId?: string): TabKey {
  const has = (k: TabKey) => tabs.some((t) => t.key === k);
  if (window.location.hash === "#commenti") return "attivita";
  if (awaitsMyDecision(d) && has("approvazioni")) return "approvazioni";
  // Incidente, controllo, BIA, prova… e i tipi il cui pannello «Campi» rimanda a «Dettagli» (rischio, fornitore, evidenza):
  // la sostanza sta lì, non nei commenti.
  if (
    (hasDataElsewhere(d.element.type) ||
      d.element.type === "test_case" ||
      d.element.type === "change" ||
      d.element.type === "security_test") &&
    has("dettagli")
  )
    return "dettagli";
  const mine = new Set(d.stakeholders.filter((s) => memberId && s.member_id === memberId).map((s) => s.role));
  if (
    d.element.type === "business_request" &&
    mine.size > 0 &&
    [...mine].every((r) => r === "requester" || r === "business_owner") &&
    has("stato")
  )
    return "stato";
  if (mine.has("compliance") && has("gate")) return "gate";
  if (
    ["reviewer", "review_lead", "review_owner", "review_compiler", "compliance"].some((r) => mine.has(r)) &&
    has("requisiti")
  )
    return "requisiti";
  if (has("panoramica")) return "panoramica";
  if (PLAN_ITEM_TYPES.includes(d.element.type) && has("dettagli")) return "dettagli";
  return has("sintesi") ? "sintesi" : "attivita";
}

/** Chi può leggere gli elementi vede anche la scheda DevSecOps dell'applicazione (permesso del backend: element.read). */
const canReadDevsecops = (perms: string[]) =>
  perms.some((p) => p === "*" || p === "tenant.admin" || p === "element.read");

// Una chiave scritta a mano o in un link (DEM-12, WP-3; non un id né un codice di catalogo).
const ELEMENT_KEY = /^[A-Za-z][A-Za-z0-9_]*-[1-9][0-9]*$/;

export function ElementPage({
  refKey,
  tab: tabParam,
  onTab,
  path = "/e/$key",
}: {
  refKey: string;
  tab?: TabKey;
  onTab: (t?: TabKey) => void;
  path?: "/e/$key" | "/richieste/$key";
}) {
  const t = useT();
  const tn = useTypeNames();
  const detail = useQuery({ queryKey: ["element", refKey], queryFn: () => api.element(refKey) });
  const d = detail.data;
  const narrow = useNarrow();
  const me = useMe();
  // Il vecchio indirizzo ?scheda=agenda porta alle prenotazioni, che ora stanno nelle approvazioni (Avanzamento).
  const tab: TabKey | undefined = tabParam === "agenda" ? "approvazioni" : tabParam;
  const nBookings = useNumeroPrenotazioni(refKey);
  // Sulla richiesta le valutazioni ci sono solo se l'organizzazione ha tipi con quell'ambito: altrimenti la scheda è vuota.
  const isRequest = d?.element.type === "business_request";
  const reviewsOn = useQuery({
    queryKey: ["reviews", "element", refKey],
    queryFn: () => reviewsApi.forElement(refKey),
    enabled: isRequest,
    retry: false,
  });
  // Lo stesso se è il progetto a portare avanti la richiesta e sulla richiesta non ne è stata aperta nessuna.
  const noReviews =
    isRequest &&
    !!reviewsOn.data &&
    reviewsOn.data.items.length === 0 &&
    (reviewsOn.data.types.length === 0 || !!d?.project_led);
  const [briefPref, setBriefPref] = useBriefPref(me.data?.active_tenant?.permissions ?? []);
  // «Vista breve» scelta qui: vale anche quando una decisione aspetta la persona.
  const [askedBrief, setAskedBrief] = useState(false);
  useEffect(() => {
    if (d) document.title = `${d.element.key} ${d.element.title} · Regia`;
    return () => {
      document.title = "Regia";
    };
  }, [d]);
  if (detail.isPending) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  if (!d)
    return (
      <div className="px-4 py-6 md:px-7">
        <ErrorNote error={detail.error} />
      </div>
    );
  if (d.element.type === "page" && d.element.key)
    return <Navigate to="/documenti/$key" params={{ key: d.element.key }} replace />;
  // Una chiave di prima (alias: l'elemento è stato rinumerato con il prefisso del tipo, es. PRJ-7 → WP-3):
  // l'indirizzo passa alla chiave di oggi, senza una voce in più nella cronologia.
  if (d.element.key && ELEMENT_KEY.test(refKey) && refKey.toUpperCase() !== d.element.key) {
    return <Navigate to={path} params={{ key: d.element.key }} search={{ scheda: tab }} replace />;
  }
  const tabs = tabsFor(
    t,
    d,
    tn,
    moduleOn(me.data, "projects"),
    moduleOn(me.data, "testing"),
    tab,
    nBookings,
    noReviews,
  ).filter(({ key }) => {
    if (key === "documenti") return moduleOn(me.data, "knowledge");
    if (key === "stato" || key === "valutazioni") return moduleOn(me.data, "demand");
    if (key === "produzione" || key === "gate") return moduleOn(me.data, "devsecops");
    return true;
  });
  const active = tabs.find((x) => x.key === tab)?.key ?? defaultTab(d, tabs, me.data?.active_tenant?.member_id);
  // Vista breve (G15): per richiesta e progetto, se la persona la preferisce e il link non chiede una scheda.
  // Chi deve decidere un'approvazione arriva invece sui pulsanti della decisione, come prima.
  const hasBrief = BRIEF_TYPES.includes(d.element.type);
  // Nella richiesta la descrizione va in cima (C34), tranne quando c'è una decisione in attesa: quella resta la prima cosa.
  const decideHere = d.approvals.some((r) => r.status === "pending");
  const brief = hasBrief && !tab && briefPref && (askedBrief || !awaitsMyDecision(d));
  const setBrief = (b: boolean) => {
    setBriefPref(b);
    setAskedBrief(b);
    if (b) onTab(undefined);
  };
  // Nella vista breve l'interruttore è in testata; in quella completa «Vista breve» sta in «Altro».
  const briefSwitch = hasBrief ? <BriefSwitch brief={brief} onChange={setBrief} /> : null;
  const req = d.element.type === "business_request";
  const project = d.element.type === "project";
  if (brief) {
    return (
      <article className="flex min-w-0 flex-1 flex-col" aria-label={`${d.element.key} ${d.element.title}`}>
        <Header detail={d} active={active} onTab={onTab} brief switcher={briefSwitch} />
        <div className="flex min-w-0 flex-col gap-5 border-t border-hair px-4 py-5 md:px-7">
          <Suspense fallback={<Loading className="text-muted" />}>
            {d.element.type === "project" ? (
              <ProjectBrief detail={d} onTab={onTab} onFull={() => setBrief(false)} />
            ) : (
              <RequestBrief detail={d} onTab={onTab} onFull={() => setBrief(false)} />
            )}
          </Suspense>
        </div>
      </article>
    );
  }
  return (
    <ReadOnlyProvider value={readOnlyReason(d)}>
      <article className="flex min-w-0 flex-1 flex-col" aria-label={`${d.element.key} ${d.element.title}`}>
        <Header detail={d} active={active} onTab={onTab} onBrief={hasBrief ? () => setBrief(true) : undefined} />
        {d.element.type === "incident" && (
          <IncidentBand refKey={d.element.key || d.element.id} detail={d} onOpen={() => onTab("dettagli")} />
        )}
        <div className="grid min-w-0 flex-1 grid-cols-1 border-t border-hair lg:grid-cols-[minmax(0,1fr)_340px]">
          <aside
            aria-label={t("lavoro.elementpage.sidebarLabel")}
            className="order-2 flex min-w-0 flex-col gap-5 border-t border-hair px-4 py-5 md:px-7 lg:order-none lg:col-start-2 lg:row-start-1 lg:border-t-0 lg:border-l lg:px-5"
          >
            <Sidebar
              detail={req && active === "sintesi" ? senzaCosaSiChiede(d) : d}
              narrow={narrow}
              onTab={onTab}
              testingOn={moduleOn(me.data, "testing")}
            />
          </aside>
          <div className="order-1 flex min-w-0 flex-col gap-5 px-4 py-5 md:px-7 lg:order-none lg:col-start-1 lg:row-start-1">
            {/* Nella richiesta le schede stanno subito sotto la testata; ciò che segue è la Sintesi. Nelle altre schede il
              Percorso è in una riga, così si vede subito il contenuto scelto. */}
            {(req || project) && <SchedeElemento type={d.element.type} tabs={tabs} active={active} onTab={onTab} />}
            {/* C34: la descrizione è la prima cosa della Sintesi (le prime righe, il resto dietro «Mostra tutta la descrizione»),
              tranne quando c'è una decisione in attesa. */}
            {d.element.key && moduleOn(me.data, "architecture") && <RelatedDiagrams refKey={d.element.key} />}
            {req && active === "sintesi" && !decideHere && <CosaSiChiede detail={d} />}
            {(req || d.element.type === "impact") && (
              <PercorsoPanel
                refKey={d.element.key || d.element.id}
                onTab={onTab}
                compact={active === "approvazioni" || (req && active !== "sintesi")}
              />
            )}
            {moduleOn(me.data, "work") && (d.element.type === "epic" || d.element.type === "work_package") && (
              <Suspense fallback={null}>
                <WorkDoneNow detail={d} />
              </Suspense>
            )}
            {/* La descrizione viene prima dell'assistente: si legge di cosa si tratta, poi si chiede aiuto. Nella richiesta
              sta subito sotto stato e prossimo passo (C34): è ciò che il demand manager vuole leggere per primo. Nelle
              altre schede con la sintesi (applicazione) resta sotto. */}
            {/* Con una decisione in attesa la si trova per prima; la descrizione segue nella sintesi. */}
            {moduleOn(me.data, "work") && <RegistraOre detail={d} />}
            {active !== "sintesi" && !req && !project && <Description detail={d} />}
            {req && active === "sintesi" && <Benefici key={d.element.id} detail={d} />}
            <CriteriInVista detail={d} />
            {/* Nella richiesta, fuori dalla Sintesi o in attesa di decisione sul telefono, prima viene il lavoro. Resta lo
              stesso componente, così una risposta già chiesta non si perde passando da una scheda all'altra. */}
            <CardAssistantGate
              detail={d}
              onTab={onTab}
              className={req && active !== "sintesi" ? "order-last" : req && decideHere ? "max-md:order-last" : ""}
            />
            {/* Epic: story proposte dall'AI sotto la descrizione (compare solo con la funzione pronta). */}
            {d.element.type === "epic" && d.element.key && (
              <Suspense fallback={null}>
                <AiStoryProposals epic={d.element.key} />
              </Suspense>
            )}
            {!req && !project && <SchedeElemento type={d.element.type} tabs={tabs} active={active} onTab={onTab} />}
            <div
              role="tabpanel"
              id={`scheda-${active}`}
              aria-labelledby={`tab-${active}`}
              className="flex min-w-0 flex-col gap-6"
            >
              {project && active === "panoramica" && (
                <LavoroAree key={d.element.id} refKey={d.element.key || d.element.id} />
              )}
              {project && active === "panoramica" && <Description detail={d} clamp />}
              <TabBody detail={d} tab={active} onTab={onTab} />
            </div>
            {active === "sintesi" &&
              (!req || decideHere) &&
              (req ? <CosaSiChiede detail={d} /> : <Description detail={d} />)}
          </div>
        </div>
      </article>
    </ReadOnlyProvider>
  );
}

/** Senza AI accesa (o senza funzioni della scheda pronte) non compare nulla: la scheda resta identica. */
function CardAssistantGate({
  detail,
  onTab,
  className,
}: {
  detail: ElementDetail;
  onTab: (t: TabKey) => void;
  className: string;
}) {
  const me = useMe();
  const status = useQuery({
    queryKey: ["ai-status"],
    queryFn: aiApi.status,
    enabled: !!me.data?.active_tenant,
    staleTime: 60_000,
    retry: false,
  });
  const st = status.data;
  const f = st?.enabled ? (st.features ?? {}) : {};
  if (!f.riassunti && !f.mancanze && !f.bozze) return null;
  return (
    <div className={`min-w-0 ${className}`}>
      <Suspense fallback={null}>
        <CardAssistant detail={detail} onTab={onTab} />
      </Suspense>
    </div>
  );
}

// ---------------------------------------------------------------------
// Intestazione

/** I tipi con un «?» accanto all'intestazione: la definizione del glossario e il link a «Come si collegano le cose». */
const TERM_OF_TYPE: Partial<Record<string, TermKey>> = {
  business_request: "richiesta",
  impact: "impatto",
  project: "progetto",
  work_package: "workpackage",
  epic: "epic",
  story: "story",
};

function Header({
  detail,
  active,
  onTab,
  brief = false,
  switcher,
  onBrief,
}: {
  detail: ElementDetail;
  active: TabKey;
  onTab: (t: TabKey) => void;
  brief?: boolean;
  switcher?: ReactNode;
  onBrief?: () => void;
}) {
  const t = useT();
  const tn = useTypeNames();
  const el = detail.element;
  const key = el.key || el.id;
  const refresh = useRefreshElement(key);
  const narrow = useNarrow();
  const readOnly = useReadOnlyReason(detail);
  // La richiesta di approvazione in cui la persona deve decidere (se c'è): la riga in testata la porta lì.
  const waiting = yourApproval(detail);
  const byAdmin = adminApproval(detail);
  // «Correggi la fase» (G3): per ogni tipo con processo, a chi amministra il processo o ne è responsabile.
  const correction = useQuery({
    queryKey: ["element", key, "correzione"],
    queryFn: () => indietroApi.correction(key),
    enabled: !!detail.process,
    retry: false,
  });
  const stateName = useStateName();
  const nm = (name: string) => stateName(name, detail.phases?.find((p) => p.name === name)?.labels);
  const [correcting, setCorrecting] = useState(false);
  const [proposing, setProposing] = useState(false);
  const [asking, setAsking] = useState(false);
  // Nel progetto e nella richiesta i passaggi indietro o di uscita («Respingi», «Sospendi», «Ritira») stanno in «Altro»:
  // la scelta apre la conferma sotto la testata.
  const [pick, setPick] = useState<{ to: string; n: number } | null>(null);
  // «Porta a un comitato…» (P14): la prenotazione fuori dal processo; dentro il processo la offre il blocco che aspetta l'organo.
  const [booking, setBooking] = useState(false);
  // Elimina, sposta in un altro team, cambia tipo (lavoro dei team): la conferma si apre sotto la testata.
  const [workAction, setWorkAction] = useState<WorkAction | null>(null);
  const workActions = useWorkActions(detail);
  const porta = usePortaAComitato(detail);
  // I passaggi in uscita (sospendere, annullare, respingere) stanno in «Altro»: in vista resta il passo avanti. Negli altri
  // tipi solo se qualcosa resta in vista: un incidente chiuso con il solo «Riapri» lo tiene come pulsante.
  const moves = detail.transitions as Passaggio[];
  const held = usePartiFerme(key, el.type === "project");
  // Se il lavoro aspetta una fase, la normale transizione del progetto si trova in Altro.
  // Restano visibili i blocchi e i passaggi eccezionali che richiedono una spiegazione.
  const gateFirst = !!held && held.status !== "pending" && !brief;
  // Anche nelle richieste e nei progetti, da una fase fuori percorso ancora aperta («Progetto annullato»: chiudi o
  // rimetti in portafoglio): se nessun passaggio resta in vista, quelli che ci sono sono il modo di uscirne.
  const parked = !!detail.phases?.find(
    (p) => p.name === el.state && p.off_path && p.category !== "done" && p.category !== "cancelled",
  );
  const anyInView = moves.some((x) => !vaInAltro(x));
  const inAltro = ((el.type === "project" || el.type === "business_request") && !parked) || anyInView;
  const exits = parked && !anyInView;
  const quietMoves = (inAltro ? moves.filter((x) => vaInAltro(x, gateFirst)) : []).map((x) => ({
    to: x.to,
    label: x.label,
    line: backLine(x, detail, nm, t),
    blocked: x.blocked.length > 0 && !x.can_override ? x.blocked.join("; ") : null,
  }));
  const chiarimenti = useChiarimenti(detail);
  const proposte = useProposteComitato(detail);
  const [corrected, setCorrected] = useState<string | null>(null);
  // La fase proposta quando la correzione si apre da un campo bloccato (Blocchi.tsx).
  const [correctTo, setCorrectTo] = useState<string | undefined>(undefined);
  const c = correction.data;
  const openCorrection = (to?: string) => {
    setCorrected(null);
    setCorrectTo(to);
    setCorrecting(true);
  };
  // Il messaggio dice il vero: «riaprilo» solo se un passaggio riporta in una fase aperta.
  const canReopen = detail.transitions.some((tv) => {
    const ph = detail.phases?.find((p) => p.name === tv.to);
    return !!ph && ph.category !== "done" && ph.category !== "cancelled";
  });
  const closedText = canReopen
    ? t("accordatura.a.closed")
    : c && c.targets.length > 0
      ? t("accordatura2.a.closedFinalCorrect")
      : t("accordatura2.a.closedFinal");
  useCorreggiDaBlocco(!!c && c.targets.length > 0, (to) => openCorrection(to));
  useEffect(() => {
    // Arrivati da un campo bloccato di un'altra pagina: il rimedio annunciato prima che la scheda ci fosse.
    if (c && c.targets.length > 0) {
      const r = takeRemedy("correct_phase");
      if (r?.target) openCorrection(r.target);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [!!c]);
  const haFasi = (detail.phases ?? []).length > 0;
  const obbligo = detail.demand?.is_mandatory ? (
    <span className="pillola pillola-flag self-start font-semibold">
      {detail.demand.regulatory_deadline
        ? t("lavoro.elementpage.mandatoryDeadline", { date: date(detail.demand.regulatory_deadline) })
        : t("lavoro.elementpage.mandatory")}
    </span>
  ) : null;
  return (
    <header className="ux-element flex flex-col gap-2 px-4 pt-3.5 pb-3 md:px-7">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <span className="ux-key inline-flex flex-wrap items-center gap-1.5 text-[12px] font-semibold text-muted">
          <TypeMark type={el.type} />
          {el.type === "business_request" ? (
            <Link to="/richieste" className="text-muted no-underline hover:text-fg">
              {t("shell.nav.section.demand").toLocaleLowerCase()}
            </Link>
          ) : (
            // In minuscolo, come il percorso in testa alle altre pagine («rischi e conformità / conformità»).
            tn.name(el.type, el.type_name).toLocaleLowerCase()
          )}{" "}
          /{" "}
          <span className="font-medium text-accent">
            {detail.application?.code ? (
              <CatalogId code={detail.application.code} itemKey={el.key} />
            ) : (
              el.key || t("lavoro.elementpage.draft")
            )}
          </span>
          {el.type === "business_request" && <span> · {tn.name(el.type, el.type_name)}</span>}
          {detail.previous_keys && detail.previous_keys.length > 0 && (
            <span data-testid="chiavi-precedenti" title={t("chiavi.precedenti.spiega")}>
              {" · "}
              {t("chiavi.precedenti.etichetta", { keys: detail.previous_keys.join(", ") })}
            </span>
          )}
        </span>
        {TERM_OF_TYPE[el.type] && <TermHint k={TERM_OF_TYPE[el.type]!} />}
        <span className="ml-auto flex flex-wrap items-center justify-end gap-2">
          {switcher}
          <FollowButton refKey={key} />
          <MoreMenu
            detail={detail}
            onBrief={onBrief}
            onCorrect={c && c.targets.length > 0 ? () => openCorrection() : undefined}
            onPropose={proposte.canPropose ? () => setProposing(true) : undefined}
            onAsk={chiarimenti.canAsk ? () => setAsking(true) : undefined}
            onBook={porta.canBook ? () => setBooking(true) : undefined}
            moves={quietMoves}
            onMove={(to) => setPick({ to, n: (pick?.n ?? 0) + 1 })}
            workActions={workActions}
            onWorkAction={setWorkAction}
          />
        </span>
      </div>
      <Title detail={detail} />
      {el.type === "change" && (
        <Suspense fallback={null}>
          <ChangeGuide detail={detail} active={active} onTab={onTab} />
        </Suspense>
      )}
      {readOnly === "closed" && (
        <p className="m-0 text-[12.5px] text-muted" data-testid="chiuso-sola-lettura">
          {closedText}
        </p>
      )}
      {readOnly === "approval" && (
        <p className="m-0 text-[12.5px] text-muted" data-testid="in-approvazione-sola-lettura">
          {t("accordatura2.a.inApproval")}
        </p>
      )}
      {readOnly === "frozen" && (
        <p className="m-0 text-[12.5px] text-muted" data-testid="in-portafoglio-ferma">
          {t("richieste.ferma.line")}
        </p>
      )}
      {detail.element.confidential && <ConfidentialLabel />}
      {!haFasi && obbligo}
      {/* Nella vista breve la decisione è in «Cosa tocca a te». */}
      {waiting && el.type !== "change" && !brief && (
        <div
          role="status"
          className="flex max-w-3xl flex-wrap items-center gap-x-4 gap-y-2 border-l-[3px] border-accent bg-sel/40 px-3 py-2"
        >
          <span className="flex min-w-0 flex-col">
            <span className="font-semibold">{t("lavoro.elementpage.awaitingDecision")}</span>
            <span className="text-[12.5px] text-muted">
              {t("lavoro.elementpage.stage", { stage: waiting.stage })}
              {waiting.amount_cents ? ` · ${euro(waiting.amount_cents)}` : null}
            </span>
          </span>
          {active !== "approvazioni" && (
            <button type="button" className="btn btn-primary touch-44 ml-auto" onClick={() => onTab("approvazioni")}>
              {t("lavoro.elementpage.goToDecision")}
            </button>
          )}
        </div>
      )}
      {/* Tocca ad altri, ma chi amministra la può decidere d'ufficio: lo dice qui, con chi si aspetta. */}
      {!waiting && byAdmin && el.type !== "change" && active !== "approvazioni" && (
        <div
          role="status"
          className="flex max-w-3xl flex-wrap items-center gap-x-4 gap-y-2 border-l-[3px] border-hair px-3 py-2"
          data-testid="approvazione-di-altri"
        >
          <span className="flex min-w-0 flex-1 basis-60 flex-col">
            <span className="font-semibold">
              {t("separazione.aspetta", { stage: byAdmin.request.stage, who: byAdmin.step.approver })}
            </span>
            <span className="text-[12.5px] text-muted">{t("separazione.puoi")}</span>
          </span>
          <button type="button" className="btn touch-44" onClick={() => onTab("approvazioni")}>
            {t("separazione.decidi")}
          </button>
        </div>
      )}
      {haFasi && (
        <div className="flex max-w-4xl flex-col gap-1.5">
          {/* Richiesta e impatto hanno le fasi nel Percorso, sotto: qui solo la fase attuale (G15). La barra resta
              dove il Percorso è chiuso in una riga (scheda Approvazioni, telefono) e nella vista breve. */}
          {/* P1: nel progetto la fase che conta è quella del piano; il ciclo di vita è un'etichetta. */}
          {el.type === "project" ? (
            <FaseProgetto
              highlighted={gateFirst ? held?.phase : undefined}
              refKey={key}
              onPlan={() => onTab("piano")}
            />
          ) : (
            (brief ||
              narrow ||
              active === "approvazioni" ||
              (el.type !== "business_request" && el.type !== "impact")) && (
              <StageGate states={detail.phases} current={el.state} size="lg" names />
            )
          )}
          <p className="m-0 flex flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px] text-muted">
            {obbligo}
            <span>
              {el.type === "project" ? t("progetti.head.state") : t("lavoro.elementpage.currentStage")}{" "}
              <FaseChip states={detail.phases} current={el.state} bare />
            </span>
            {detail.process && (
              <span>
                {t("lavoro.elementpage.process")} {detail.process.name}{" "}
                <span className="font-mono tabular">v{detail.process.version}</span>
              </span>
            )}
          </p>
        </div>
      )}
      {/* Parti ferme a un cancello di fase: chi coordina lo legge qui, col passo che le sblocca. */}
      {held && (
        <PartiFerme
          data={held}
          refKey={key}
          onPlan={
            active === "piano"
              ? undefined
              : () => {
                  announceRemedy({ kind: "project_gate", target: key + "/" + held.phase });
                  onTab("piano");
                }
          }
        />
      )}
      <Transitions
        detail={detail}
        onDone={refresh}
        quietForward={el.type === "project"}
        gateFirst={gateFirst}
        quietInMenu={inAltro}
        exits={exits}
        menuPick={pick}
      />
      {detail.process && <ProposteProcesso refKey={key} phase={el.state} />}
      <ChiediRitiro detail={detail} />
      {workAction && (
        <WorkActionPanel key={workAction} detail={detail} action={workAction} onClose={() => setWorkAction(null)} />
      )}
      <ChiediChiarimento detail={detail} open={asking} setOpen={setAsking} />
      <ProponiComitato detail={detail} open={proposing} setOpen={setProposing} />
      {porta.eligible && (
        <PortaAComitato refKey={key} open={booking} setOpen={setBooking} onSeen={() => onTab("approvazioni")} />
      )}
      {correcting && c && (
        <section
          aria-labelledby="correggi-fase-scheda"
          className="flex min-w-0 flex-col gap-2 border-l-2 border-flag pl-3 text-[13px]"
          data-testid="correggi-fase"
          data-rimedio="correct_phase"
        >
          <h3 id="correggi-fase-scheda" className="m-0 text-[13px] font-semibold">
            {t("percorso.correggi.title")}
          </h3>
          <CorreggiFasePanel
            key={correctTo ?? ""}
            refKey={key}
            c={c}
            initialTo={correctTo}
            nm={nm}
            isRequest={el.type === "business_request"}
            onClose={() => setCorrecting(false)}
            onDone={(to) => {
              setCorrecting(false);
              setCorrected(to);
            }}
          />
        </section>
      )}
      {corrected && !correcting && <CorreggiFaseFatto refKey={key} to={nm(corrected)} />}
    </header>
  );
}

function Title({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const canEdit = useCanEditData(detail);
  const save = useSaveField(detail);
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(detail.element.title);
  const cls = "m-0 text-[22px] leading-[1.15] font-bold tracking-[-0.015em] md:text-[26px]";
  if (!editing) {
    return (
      <h1 className={cls}>
        {canEdit ? (
          <button
            type="button"
            className={`max-md:min-h-11 -mx-1 px-1 text-left hover:bg-sel/60 ${CLICK_TO_EDIT}`}
            title={t("lavoro.elementpage.editTitle")}
            onClick={() => {
              setDraft(detail.element.title);
              save.reset();
              setEditing(true);
            }}
          >
            <ElementTitle type={detail.element.type} title={detail.element.title} />
          </button>
        ) : (
          <ElementTitle type={detail.element.type} title={detail.element.title} />
        )}
      </h1>
    );
  }
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate({ title: draft }, { onSuccess: () => setEditing(false) });
      }}
      onKeyDown={(e) => e.key === "Escape" && setEditing(false)}
    >
      <label className="sr-only" htmlFor="titolo">
        {t("lavoro.elementpage.title")}
      </label>
      <input
        id="titolo"
        className={`field ${cls}`}
        autoFocus
        required
        maxLength={500}
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
      />
      <span className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {t("lavoro.elementpage.save")}
        </button>
        <button type="button" className="btn" onClick={() => setEditing(false)}>
          {t("lavoro.elementpage.cancel")}
        </button>
      </span>
      <ErrorNote error={save.error} />
    </form>
  );
}

/** Menu «Altro»: link, vista nella lista, piano, questionario, richiesta di origine. */
function MoreMenu({
  detail,
  onBrief,
  onCorrect,
  onPropose,
  onAsk,
  onBook,
  moves = [],
  onMove,
  workActions = [],
  onWorkAction,
}: {
  detail: ElementDetail;
  onBrief?: () => void;
  onCorrect?: () => void;
  onPropose?: () => void;
  onAsk?: () => void;
  onBook?: () => void;
  moves?: { to: string; label: string; line: string | null; blocked: string | null }[];
  onMove?: (to: string) => void;
  workActions?: WorkAction[];
  onWorkAction?: (a: WorkAction) => void;
}) {
  const t = useT();
  const el = detail.element;
  const [copied, setCopied] = useState(false);
  return (
    <Altro label={t("lavoro.elementpage.moreLabel")} ruolo="menu">
      <button
        type="button"
        role="menuitem"
        onClick={(e) => {
          // Resta aperto quel tanto che basta a leggere «copiato».
          e.stopPropagation();
          const menu = e.currentTarget.closest("details");
          void navigator.clipboard
            ?.writeText(window.location.origin + `/e/${el.key || el.id}`)
            .then(() => setCopied(true));
          setTimeout(() => {
            setCopied(false);
            menu?.removeAttribute("open");
          }, 900);
        }}
      >
        {copied ? t("lavoro.elementpage.linkCopied") : t("lavoro.elementpage.copyLink")}
      </button>
      {onBrief && (
        <button type="button" role="menuitem" data-testid="vista-breve-in-altro" onClick={onBrief}>
          {t("vistaBreve.brief")}
        </button>
      )}
      {onCorrect && (
        <button type="button" role="menuitem" onClick={onCorrect}>
          {t("percorso.correggi.open")}
        </button>
      )}
      {onAsk && (
        <button
          type="button"
          role="menuitem"
          data-testid="chiedi-chiarimento-apri"
          onClick={() => {
            onAsk();
          }}
        >
          {t("portale.chiedi.open")}
        </button>
      )}
      {onPropose && (
        <button
          type="button"
          role="menuitem"
          className="flex-col items-start"
          data-testid="proponi-comitato-apri"
          onClick={() => {
            onPropose();
          }}
        >
          <span>{t("comitato.propose.open")}</span>
          <span className="text-[12px] text-muted">{t("comitato.propose.menuHint")}</span>
        </button>
      )}
      {onBook && (
        <button
          type="button"
          role="menuitem"
          className="flex-col items-start"
          data-testid="porta-comitato-apri"
          onClick={() => {
            onBook();
          }}
        >
          <span>{t("agenda.porta.altro")}</span>
          <span className="text-[12px] text-muted">{t("agenda.porta.menuHint")}</span>
        </button>
      )}
      {moves.map((mv) => (
        <button
          key={mv.to}
          type="button"
          role="menuitem"
          className="flex-col items-start disabled:text-muted"
          disabled={!!mv.blocked}
          title={mv.blocked ?? undefined}
          data-testid="passaggio-in-altro"
          onClick={() => {
            onMove?.(mv.to);
          }}
        >
          <span>{mv.label}</span>
          {(mv.blocked || mv.line) && <span className="text-[12px] text-muted">{mv.blocked ?? mv.line}</span>}
        </button>
      ))}
      {workActions.map((a) => (
        <button
          key={a}
          type="button"
          role="menuitem"
          data-testid={`lavoro-azione-${a}`}
          onClick={() => {
            onWorkAction?.(a);
          }}
        >
          {t(`lavoro.gestibile.menu.${a}`)}
        </button>
      ))}
      {el.type === "business_request" && (
        <>
          <Link role="menuitem" to="/richieste" search={{ sel: el.key }}>
            {t("lavoro.elementpage.showInList")}
          </Link>
          <Link role="menuitem" to="/richieste/$key/piano" params={{ key: el.key }}>
            {t("ondata2.c.plan.tab")}
          </Link>
        </>
      )}
      {el.type === "review" && (
        <Link role="menuitem" to="/valutazioni/$key" params={{ key: el.key }}>
          {t("lavoro.elementpage.openQuestionnaire")}
        </Link>
      )}
      {detail.impact && (
        <Link role="menuitem" to="/e/$key" params={{ key: detail.impact.request_key }}>
          {t("lavoro.elementpage.requestKey", { key: detail.impact.request_key })}
        </Link>
      )}
    </Altro>
  );
}

// ---------------------------------------------------------------------
// Descrizione

function Description({ detail, clamp = false }: { detail: ElementDetail; clamp?: boolean }) {
  const t = useT();
  const [expanded, setExpanded] = useState(false);
  const canEdit = useCanEditData(detail);
  const save = useSaveField(detail);
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");
  const body = detail.element.body_text;
  // Lunga: più di un paio di capoversi o di qualche riga di testo; sotto resta intera.
  const lunga = !!body && (body.length > 360 || body.split("\n").filter((r) => r.trim()).length > 5);
  return (
    <section
      id="descrizione-scheda"
      className="flex scroll-mt-24 flex-col gap-2"
      aria-label={t("lavoro.elementpage.description")}
    >
      <SectionTitle
        aside={
          <EditLink
            on={canEdit && !editing}
            onClick={() => {
              setDraft(body);
              save.reset();
              setEditing(true);
            }}
          />
        }
      >
        {t("lavoro.elementpage.description")}
      </SectionTitle>
      {editing ? (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate({ body_text: draft }, { onSuccess: () => setEditing(false) });
          }}
        >
          <label className="sr-only" htmlFor="descrizione">
            {t("lavoro.elementpage.description")}
          </label>
          <textarea
            id="descrizione"
            className="field min-h-40 leading-relaxed"
            autoFocus
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => e.key === "Escape" && setEditing(false)}
          />
          <span className="flex flex-wrap items-center gap-2">
            <button className="btn btn-primary" disabled={save.isPending}>
              {t("lavoro.elementpage.save")}
            </button>
            <button type="button" className="btn" onClick={() => setEditing(false)}>
              {t("lavoro.elementpage.cancel")}
            </button>
            <span className="text-[12px] text-muted">{t("ondata2.c.description.help")}</span>
          </span>
          <ErrorNote error={save.error} />
        </form>
      ) : body ? (
        <div className="flex max-w-3xl flex-col items-start gap-1.5">
          <div
            className={`leading-relaxed ${clamp && !expanded && lunga ? "max-h-[9.5rem] overflow-hidden" : ""}`}
            data-testid="descrizione-testo"
          >
            <Markdown text={body} />
          </div>
          {clamp && lunga && (
            <button
              type="button"
              className="min-h-6 text-[12.5px] text-accent underline"
              aria-expanded={expanded}
              onClick={() => setExpanded((v) => !v)}
              data-testid="descrizione-mostra-tutta"
            >
              {expanded ? t("lavoro.elementpage.descriptionLess") : t("lavoro.elementpage.descriptionAll")}
            </button>
          )}
        </div>
      ) : (
        <p className="m-0 text-muted">{t("lavoro.elementpage.noDescription")}</p>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------
// Schede

/**
 * Le schede dell'elemento. Il progetto le raggruppa per domanda (P7): «Avanzamento · Piano · Storia». Tutto sta in una
 * riga sola: il gruppo aperto mostra le sue schede subito dopo il suo nome, gli altri sono un nome da cliccare.
 * Gli altri tipi hanno la riga unica di sempre. Come lì, sul telefono la riga scorre e da tablet in su ciò che non ci
 * sta va a capo (le schede del gruppo aperto una per una, non in blocco): nessuna scheda resta tagliata.
 */
function useTabPosition(active: TabKey) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const row = ref.current;
    if (!row) return;
    const align = () => centerTab(row);
    align();
    const observer = new ResizeObserver(align);
    observer.observe(row);
    for (const tab of row.querySelectorAll('[role="tab"]')) observer.observe(tab);
    return () => observer.disconnect();
  }, [active]);
  return ref;
}

function SchedeElemento({
  type,
  tabs,
  active,
  onTab,
}: {
  type: string;
  tabs: Tab[];
  active: TabKey;
  onTab: (t: TabKey) => void;
}) {
  const t = useT();
  return (
    <div className="ux-tabs">
      <BarraSchede type={type} tabs={tabs} active={active} onTab={onTab} />
      {tabs.length > 3 && (
        <Select
          className="ux-picker btn"
          aria-label={t("ux.switch")}
          title={t("ux.switch")}
          value={active}
          onChange={(e) => onTab(e.target.value as TabKey)}
        >
          {tabs.map((tab) => (
            <option key={tab.key} value={tab.key}>
              {tab.label}
              {tab.count ? " (" + tab.count + ")" : ""}
            </option>
          ))}
        </Select>
      )}
    </div>
  );
}

function BarraSchede({
  type,
  tabs,
  active,
  onTab,
}: {
  type: string;
  tabs: Tab[];
  active: TabKey;
  onTab: (t: TabKey) => void;
}) {
  const t = useT();
  const bar = useTabPosition(active);
  const groups = raggruppa(type, tabs);
  if (!groups) return <Tabs tabs={tabs} active={active} onTab={onTab} />;
  const open = gruppoDi(groups, active) ?? groups[0];
  const label = (k: string) => t(`progetti.gruppi.${k}` as "progetti.gruppi.piano");
  return (
    <nav
      ref={bar}
      aria-label={t("progetti.gruppi.aria")}
      data-testid="schede-gruppi"
      className="relative -mx-4 flex items-end gap-x-5 overflow-x-auto border-b border-hair px-4 md:mx-0 md:flex-wrap md:gap-y-1 md:overflow-visible md:px-0"
    >
      {groups.map((g) => {
        const on = g.key === open.key;
        // Un conto sul gruppo chiuso: le approvazioni (la decisione in attesa si vede anche da qui).
        const count = g.tabs.reduce((n, x) => n + (x.count ?? 0), 0);
        return (
          <Fragment key={g.key}>
            <button
              type="button"
              aria-current={on ? "true" : undefined}
              data-gruppo={g.key}
              className={`shrink-0 pb-2.5 whitespace-nowrap ${on ? "text-[12.5px] font-semibold text-muted" : "text-muted hover:text-fg"} ${g !== groups[0] ? "border-l border-hair pl-5" : ""}`}
              onClick={() => !on && onTab(g.tabs[0].key)}
            >
              {label(g.key)}
              {on ? (
                <span aria-hidden="true">:</span>
              ) : (
                !!count && <span className="ml-1.5 font-mono text-[11px] tabular">{count}</span>
              )}
            </button>
            {on && (
              <div role="tablist" aria-label={t("lavoro.elementpage.tabs")} className="flex shrink-0 gap-5 md:contents">
                {g.tabs.map((tb) => {
                  const sel = tb.key === active;
                  return (
                    <button
                      key={tb.key}
                      id={`tab-${tb.key}`}
                      role="tab"
                      aria-selected={sel}
                      aria-controls={`scheda-${tb.key}`}
                      className={`shrink-0 pb-2.5 whitespace-nowrap ${sel ? "border-b-2 border-fg font-semibold" : "text-muted hover:text-fg"}`}
                      onClick={() => onTab(tb.key)}
                    >
                      {tb.label}
                      {!!tb.count && <span className="ml-1.5 font-mono text-[11px] tabular">{tb.count}</span>}
                    </button>
                  );
                })}
              </div>
            )}
          </Fragment>
        );
      })}
    </nav>
  );
}

function Tabs({
  tabs,
  active,
  onTab,
  wrap = false,
}: {
  tabs: Tab[];
  active: TabKey;
  onTab: (t: TabKey) => void;
  wrap?: boolean;
}) {
  const t = useT();
  const bar = useTabPosition(active);
  return (
    <div
      ref={bar}
      role="tablist"
      aria-label={t("lavoro.elementpage.tabs")}
      className={
        wrap
          ? "relative flex flex-wrap gap-x-5 gap-y-1 border-b border-hair"
          : "relative -mx-4 flex gap-x-5 overflow-x-auto border-b border-hair px-4 md:mx-0 md:flex-wrap md:gap-y-1 md:overflow-visible md:px-0"
      }
    >
      {tabs.map((tb) => {
        const on = tb.key === active;
        return (
          <button
            key={tb.key}
            id={`tab-${tb.key}`}
            role="tab"
            aria-selected={on}
            aria-controls={`scheda-${tb.key}`}
            className={`shrink-0 pb-2.5 whitespace-nowrap ${on ? "border-b-2 border-fg font-semibold" : "text-muted hover:text-fg"}`}
            onClick={() => onTab(tb.key)}
          >
            {tb.label}
            {!!tb.count && <span className="ml-1.5 font-mono text-[11px] tabular">{tb.count}</span>}
          </button>
        );
      })}
    </div>
  );
}

/** «Nessuna approvazione», salvo che ci siano prenotazioni agli organi: allora le dicono loro. */
function NessunaApprovazione({ refKey }: { refKey: string }) {
  const t = useT();
  const n = useNumeroPrenotazioni(refKey);
  return n > 0 ? null : <p className="m-0 text-muted">{t("lavoro.elementpage.noApprovals")}</p>;
}

function TabBody({ detail, tab, onTab }: { detail: ElementDetail; tab: TabKey; onTab: (t: TabKey) => void }) {
  const t = useT();
  const el = detail.element;
  const key = el.key || el.id;
  const refresh = useRefreshElement(key);
  const me = useMe();
  switch (tab) {
    case "sintesi":
      if (el.type !== "application") return <RequestSummaryTab detail={detail} onTab={onTab} />;
      // Software di terze parti: la sua scheda apre la sintesi, prima dei numeri grezzi.
      return (
        <>
          {detail.application?.joined_into && (
            <Suspense fallback={null}>
              <RiunitaIn app={detail.application} />
            </Suspense>
          )}
          {detail.application?.origin === "third_party" &&
            !detail.application.joined_into &&
            moduleOn(me.data, "devsecops") &&
            canReadDevsecops(me.data?.active_tenant?.permissions ?? []) && (
              <Suspense fallback={<Loading className="text-muted" />}>
                <SchedaTerzeParti refKey={key} title={el.title} />
              </Suspense>
            )}
          <Application360 detail={detail} onTab={onTab} />
        </>
      );
    case "progetti":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <ApplicationProjects appKey={key} />
        </Suspense>
      );
    case "conti":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <PlanItemPanel refKey={key} view="conti" />
        </Suspense>
      );
    case "panoramica":
      if (el.type === "work_package")
        return (
          <Suspense fallback={<Loading className="text-muted" />}>
            <PlanItemPanel refKey={key} view="parte" />
          </Suspense>
        );
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          {el.type === "program" ? <ProgramOverview refKey={key} /> : <ProjectOverview refKey={key} onTab={onTab} />}
        </Suspense>
      );
    case "wp":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <WorkPackagesTab refKey={key} />
        </Suspense>
      );
    case "milestone":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <MilestonesTab refKey={key} />
        </Suspense>
      );
    case "attivita":
      return <ActivityFeed detail={detail} />;
    case "test":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <CoverageBlock refKey={key} />
        </Suspense>
      );
    case "dettagli":
      return (
        <>
          {PLAN_ITEM_TYPES.includes(el.type) && (
            <Suspense fallback={<Loading className="text-muted" />}>
              <PlanItemPanel refKey={key} view={el.type === "work_package" ? "dati" : undefined} />
            </Suspense>
          )}
          {detail.demand && <DemandFacts detail={detail} onDone={refresh} />}
          {el.type === "business_request" && <Evaluation detail={detail} onDone={refresh} />}
          {el.type === "business_request" && <RequestFinance detail={detail} />}
          {detail.impact && <ImpactFacts impact={detail.impact} onDone={refresh} />}
          {detail.application && (
            <Suspense fallback={null}>
              <ContestoApplicazione app={detail.application} />
            </Suspense>
          )}
          {(el.type === "application" || el.type === "logical_asset" || el.type === "capability") && (
            <Suspense fallback={<Loading className="text-muted" />}>
              <EaSection refKey={key} />
            </Suspense>
          )}
          {detail.application && <ApplicationFacts app={detail.application} />}
          {el.type === "change" && (
            <Suspense fallback={<Loading className="text-muted" />}>
              <ChangeSection refKey={key} />
            </Suspense>
          )}
          {el.type === "security_test" && (
            <Suspense fallback={<Loading className="text-muted" />}>
              <TestSicurezzaBody refKey={key} embedded />
            </Suspense>
          )}
          {el.type === "test_case" && (
            <Suspense fallback={<Loading className="text-muted" />}>
              <CaseSection refKey={key} />
            </Suspense>
          )}
          {(el.type === "bia" || el.type === "resilience_test") && (
            <Suspense fallback={<Loading className="text-muted" />}>
              {el.type === "bia" ? <BiaSection refKey={key} /> : <TestSection refKey={key} />}
            </Suspense>
          )}
          {el.type === "review" && (
            <Link to="/valutazioni/$key" params={{ key: el.key }} className="btn btn-primary self-start no-underline">
              {t("lavoro.elementpage.openQuestionnaire")}
            </Link>
          )}
          {(el.type === "requirement" || el.type === "exception") && (
            <Suspense fallback={<Loading className="text-muted" />}>
              {el.type === "requirement" ? <RequirementDetail refKey={key} /> : <ExceptionDetail refKey={key} />}
            </Suspense>
          )}
          {GRC_TYPES.includes(el.type) && (
            <Suspense fallback={<Loading className="text-muted" />}>
              <GrcDetail refKey={key} type={el.type} />
            </Suspense>
          )}
          {/* Conformità (piano, passo 20): controllo, evidenza, normative dell'applicazione, riferimenti del requisito. */}
          <Suspense fallback={<Loading className="text-muted" />}>
            {el.type === "control" && <ControlSection refKey={key} />}
            {el.type === "evidence" && <EvidenceSection refKey={key} />}
            {(el.type === "control" || el.type === "evidence" || el.type === "risk") && (
              <GrcElementAssist type={el.type} refKey={key} />
            )}
            {detail.application && <ApplicationCompliance appKey={key} />}
            {el.type === "requirement" && <RequirementLinks refKey={key} />}
          </Suspense>
        </>
      );
    case "requisiti":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          {el.type === "project" ? (
            <ProjectRequirements refKey={key} />
          ) : (
            <RequirementsSection refKey={key} isImpact={el.type === "impact"} />
          )}
        </Suspense>
      );
    case "analisi":
      return <TechnicalAnalysis detail={detail} onDone={refresh} />;
    case "valutazioni":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <ReviewsSection
            refKey={key}
            on={el.type === "impact" || el.type === "project" || el.type === "work_package" ? el.type : "request"}
          />
        </Suspense>
      );
    case "piano":
      if (el.type === "work_package")
        return (
          <Suspense fallback={<Loading className="text-muted" />}>
            <PlanItemPanel refKey={key} view="piano" />
          </Suspense>
        );
      return el.type === "project" ? (
        <Suspense fallback={<Loading className="text-muted" />}>
          <ProjectPlanTab refKey={key} />
        </Suspense>
      ) : (
        <>
          <Suspense fallback={null}>
            <RequestProjectBanner refKey={key} />
          </Suspense>
          <PlanPreview refKey={key} />
        </>
      );
    case "tracciabilita":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <TraceabilityTab refKey={key} />
        </Suspense>
      );
    case "documenti":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <ProjectDocuments refKey={key} />
        </Suspense>
      );
    case "stato":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <StatusReportsTab refKey={key} kind={el.type === "project" ? "project" : "request"} />
        </Suspense>
      );
    case "agenda": // vecchio indirizzo: le prenotazioni stanno nelle approvazioni
    case "approvazioni":
      return (
        <>
          {detail.approvals.length > 0 ? (
            <Approvals detail={detail} onDone={refresh} />
          ) : (
            <NessunaApprovazione refKey={key} />
          )}
          {AGENDA_TYPES.includes(el.type) && <PrenotazioniElemento refKey={key} />}
        </>
      );
    case "allegati":
      return <Attachments refKey={key} />;
    case "produzione":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <DoraCard scope={el.type === "application" ? "application" : "asset"} subject={el.id} />
          <ProductionPanel refKey={key} />
          {el.type === "application" && <SonarAppSection applicationId={el.id} />}
          {el.type === "application" && <ServiceNowAppSection applicationId={el.id} />}
        </Suspense>
      );
    case "gate":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <GatePanel refKey={key} />
        </Suspense>
      );
  }
}

type Filter = "tutto" | "commenti" | "storia";

/** Attività: commenti e storia insieme, in ordine cronologico, con il filtro. */
function ActivityFeed({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const el = detail.element;
  const key = el.key || el.id;
  // Si apre sui commenti: gli eventi di sistema stanno ripiegati sotto («N eventi · Mostra»).
  const [filter, setFilter] = useState<Filter>("commenti");
  const comments = useQuery({ queryKey: ["comments", key], queryFn: () => collab.comments(key) });
  const hist = useQuery({ queryKey: ["activity", el.id], queryFn: () => api.activity(el.id) });
  const members = useQuery({ queryKey: ["members"], queryFn: api.members, staleTime: 300_000 });
  const names = useMemo(() => fieldNamesOf(detail), [detail]);
  const ref = useScrollToHash<HTMLElement>("commenti", !!comments.data && !!hist.data);
  type Entry = { at: string; id: string; node: ReactNode };
  const entries: Entry[] = [];
  if (filter !== "storia") {
    for (const c of comments.data?.items ?? []) {
      entries.push({
        at: c.created_at,
        id: "c" + c.id,
        node: <CommentItem c={c} members={members.data?.items ?? []} refKey={key} />,
      });
    }
  }
  if (filter !== "commenti") {
    for (const a of hist.data?.items ?? []) {
      if (a.kind === "comment") continue; // il commento stesso è già nell'elenco
      entries.push({
        at: a.created_at,
        id: "a" + a.id,
        node: (
          <li className="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-3 border-b border-hair py-2 text-[12.5px]">
            <span className="min-w-0">
              <span className="font-semibold">{a.actor_name}</span>{" "}
              <span className="text-muted">{describe(t, a.kind, a.field_key, a.added, a.removed, names, a)}</span>
            </span>
            <time
              dateTime={a.created_at}
              title={fmtDateTime(a.created_at)}
              className="text-muted tabular whitespace-nowrap"
            >
              {ago(a.created_at)}
            </time>
          </li>
        ),
      });
    }
  }
  entries.sort((a, b) => a.at.localeCompare(b.at));
  const nComments = comments.data?.items.length ?? 0;
  const nEvents = (hist.data?.items ?? []).filter((a) => a.kind !== "comment").length;
  return (
    <section ref={ref} id="commenti" className="flex flex-col gap-2" aria-label={t("lavoro.elementpage.tabActivity")}>
      <div
        role="radiogroup"
        aria-label={t("lavoro.elementpage.activityFilter")}
        className="flex self-start border border-hair text-[12px]"
      >
        {(
          [
            ["tutto", t("lavoro.elementpage.filterAll")],
            [
              "commenti",
              nComments
                ? t("lavoro.elementpage.filterCommentsN", { count: nComments })
                : t("lavoro.elementpage.filterComments"),
            ],
            ["storia", t("lavoro.elementpage.filterHistory")],
          ] as [Filter, string][]
        ).map(([k, label]) => (
          <button
            key={k}
            role="radio"
            aria-checked={filter === k}
            className={`px-3 py-1 ${filter === k ? "bg-fg text-bg" : "text-muted hover:text-fg"}`}
            onClick={() => setFilter(k)}
          >
            {label}
          </button>
        ))}
      </div>
      <ErrorNote error={comments.error ?? hist.error} />
      {(comments.isPending || hist.isPending) && <Loading className="m-0 text-muted" />}
      <ol className="m-0 flex list-none flex-col p-0">
        {entries.map((e) => (
          <ActivityRow key={e.id}>{e.node}</ActivityRow>
        ))}
      </ol>
      {comments.data && hist.data && entries.length === 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {filter === "commenti" ? t("lavoro.elementpage.noComments") : t("lavoro.elementpage.nothingToShow")}
        </p>
      )}
      {filter === "commenti" && nEvents > 0 && (
        <button
          type="button"
          className="touch-44 self-start py-1 text-left text-[12.5px] text-muted underline hover:text-fg"
          onClick={() => setFilter("tutto")}
        >
          {t("lavoro.elementpage.systemEvents", { count: nEvents })}
        </button>
      )}
      {filter !== "storia" && <CommentComposer refKey={key} />}
    </section>
  );
}

// I commenti e le voci della storia sono già <li>: il contenitore serve solo alla chiave.
function ActivityRow({ children }: { children: ReactNode }) {
  return <>{children}</>;
}

/** Anteprima del piano: le attività (impatti) sulla finestra della richiesta, con il link al Gantt. */
function PlanPreview({ refKey }: { refKey: string }) {
  const t = useT();
  const plan = useQuery({ queryKey: ["plan", refKey], queryFn: () => api.plan(refKey) });
  if (plan.error) return <ErrorNote error={plan.error} />;
  if (!plan.data) return <Loading className="m-0 text-muted" />;
  const { request: rq, tasks } = plan.data;
  const days = (s: string) => new Date(s + "T00:00:00Z").getTime() / 86_400_000;
  const dated = tasks.filter((k) => k.start && k.end);
  const from = Math.min(...dated.map((k) => days(k.start!)), rq.start ? days(rq.start) : Infinity);
  const to = Math.max(...dated.map((k) => days(k.end!)), rq.end ? days(rq.end) : -Infinity);
  const span = Math.max(to - from + 1, 1);
  return (
    <section className="flex flex-col gap-3" aria-label={t("ondata2.c.plan.tab")}>
      <SectionTitle
        aside={
          <Link to="/richieste/$key/piano" params={{ key: rq.key }} className="text-[12px] text-accent underline">
            {t("lavoro.elementpage.openGantt")}
          </Link>
        }
      >
        {t("ondata2.c.plan.tab")}
      </SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">
        {t("lavoro.elementpage.window")}{" "}
        <span className="text-fg tabular">
          {rq.start ? date(rq.start) : "—"} → {rq.end ? date(rq.end) : "—"}
        </span>{" "}
        · {t("lavoro.elementpage.scheduled", { scheduled: rq.scheduled, count: rq.impacts })}
      </p>
      {tasks.length === 0 ? (
        <p className="m-0 text-muted">{t("lavoro.elementpage.noImpacts")}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col p-0">
          {tasks.map((k) => {
            const ok = k.start && k.end && Number.isFinite(from);
            const left = ok ? ((days(k.start!) - from) / span) * 100 : 0;
            const width = ok ? Math.max(((days(k.end!) - days(k.start!) + 1) / span) * 100, 1.5) : 0;
            return (
              <li
                key={k.id}
                className="grid grid-cols-1 gap-1 border-b border-hair py-2 sm:grid-cols-[minmax(0,220px)_minmax(0,1fr)] sm:items-center sm:gap-3"
              >
                <span className="min-w-0 text-[12.5px] break-words">
                  <Link
                    to="/e/$key"
                    params={{ key: k.key }}
                    className="font-mono text-accent no-underline hover:underline"
                  >
                    {k.key}
                  </Link>{" "}
                  {k.application}
                  {k.team && <span className="text-muted"> · {k.team}</span>}
                </span>
                <span
                  role="img"
                  className="relative block h-3 bg-hair"
                  aria-label={
                    ok
                      ? t("lavoro.elementpage.fromTo", { from: date(k.start), to: date(k.end) })
                      : t("lavoro.elementpage.unscheduled")
                  }
                >
                  {ok && (
                    <span
                      className={`absolute top-0 h-3 ${k.state_category === "done" ? "bg-fg" : "bg-accent"}`}
                      style={{ left: `${left}%`, width: `${width}%` }}
                    />
                  )}
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------
// Colonna laterale

function SideSection({
  title,
  children,
  open = true,
  aside,
}: {
  title: string;
  children: ReactNode;
  open?: boolean;
  aside?: ReactNode;
}) {
  return (
    <details open={open} className="group flex flex-col">
      <summary className="flex max-md:min-h-11 max-md:items-center cursor-pointer list-none items-baseline justify-between border-b border-hair pb-1.5 [&::-webkit-details-marker]:hidden">
        <span className="m-0 text-[14px] font-bold">
          <span aria-hidden="true" className="mr-1.5 inline-block w-2 text-muted group-open:rotate-90">
            ›
          </span>
          {title}
        </span>
        {aside}
      </summary>
      <div className="flex flex-col gap-2 pt-2">{children}</div>
    </details>
  );
}

/**
 * «Compila il campo» (Rimedio.tsx): ogni campo del pannello Campi è marcato data-rimedio="field:<chiave>".
 * Il rimedio non cambia scheda: porta in vista il campo, nella colonna di destra, e ne apre l'editor.
 */
function useFieldRemedy() {
  useEffect(() => {
    const act = (r: Remedy, again = true) => {
      // Dopo il disegno: il pannello può essere appena comparso (arrivando da un'altra pagina).
      window.setTimeout(() => {
        const dt = remedyTarget(r);
        if (dt?.tagName !== "DT" && again) {
          // Il campo può stare dietro «Mostra tutti i campi»: lo si apre e si riprova.
          const more = document.querySelector<HTMLButtonElement>(
            '[data-testid="campi-mostra-tutti"][aria-expanded="false"]',
          );
          if (more) {
            more.click();
            act(r, false);
          }
          return;
        }
        if (!dt || dt.tagName !== "DT") return;
        dt.closest("details")?.setAttribute("open", "");
        dt.scrollIntoView({ block: "center", behavior: "auto" });
        const edit = dt.nextElementSibling?.querySelector<HTMLButtonElement>("button");
        if (edit) edit.click();
        else (dt as HTMLElement).focus?.();
      }, 80);
    };
    const early = takeRemedy("field");
    if (early) act(early);
    const on = (e: Event) => {
      if ((e as RemedyEvent).detail?.kind === "field" && takeRemedy("field")) act((e as RemedyEvent).detail);
    };
    window.addEventListener(REMEDY_EVENT, on);
    return () => window.removeEventListener(REMEDY_EVENT, on);
  }, []);
}

function Sidebar({
  detail,
  narrow,
  onTab,
  testingOn,
}: {
  detail: ElementDetail;
  narrow: boolean;
  onTab: (t: TabKey) => void;
  testingOn: boolean;
}) {
  const access = useMe().data;
  const t = useT();
  const el = detail.element;
  const key = el.key || el.id;
  const shown = (detail.custom_fields ?? []).filter((f) => f.visible).length;
  const workTypes = useWorkTypes();
  useFieldRemedy();
  // Stessa chiave di PeopleRoles: la richiesta è una sola; serve solo il conteggio nel titolo.
  const rolesQ = useQuery({ queryKey: roleKeys.of(key), queryFn: () => ruoliApi.roles(key) });
  const holders = new Set(
    (rolesQ.data?.roles ?? []).flatMap((s) => s.holders.map((h) => h.member_id ?? h.group_id ?? h.name)),
  ).size;
  // Senza ruoli da mostrare né da assegnare la sezione non compare (storie, task ed epic hanno l'assegnatario in «Lavoro»).
  const r = rolesQ.data;
  const hasPeople =
    !r ||
    ["business_request", "application"].includes(el.type) ||
    r.others.length > 0 ||
    r.roles.some((x) => x.can_edit || x.required || x.holders.length > 0);
  const count = (n: number) => <span className="font-mono text-[11.5px] text-muted tabular">{n || ""}</span>;
  // Story, task e bug: chi ci lavora e in quale sprint è la prima cosa che si guarda e si cambia, quindi sta in cima.
  const workFirst = workTypes.isWork(el.type);
  return (
    <>
      {workFirst && <PlanField key={el.key} item={el.key} />}
      {moduleOn(access, "work") && workFirst && <WorkSidebar detail={detail} narrow={narrow} part="lavoro" />}
      {/* Una sezione compare solo se dice qualcosa o se ci si può fare qualcosa: mai un titolo con dentro «nessuno». */}
      {el.type === "test_case" ? (
        <SideSection title={t("testing.case.facts")}>
          <Suspense fallback={null}>
            <CaseFactsSide refKey={key} />
          </Suspense>
        </SideSection>
      ) : (
        (shown > 0 || hasDataElsewhere(el.type)) && (
          <SideSection
            title={t("lavoro.elementpage.fields")}
            open={!narrow || el.type !== "project"}
            aside={<span className="font-mono text-[11.5px] text-muted tabular">{shown || ""}</span>}
          >
            <CustomFields detail={detail} compact={8} />
          </SideSection>
        )
      )}
      {/* Persone e ruoli con l'editor (PeopleRoles.tsx): aperta anche sul telefono se manca un ruolo obbligatorio. */}
      {hasPeople && (
        <SideSection
          title={t("lavoro.elementpage.peopleRoles")}
          open={el.type === "project" && holders > 0}
          aside={count(holders)}
        >
          <PeopleRoles detail={detail} />
        </SideSection>
      )}
      <SideSection title={t("lavoro.elementpage.dates")} open={false}>
        <dl className="m-0 grid grid-cols-[minmax(84px,38%)_minmax(0,1fr)] text-[13px]">
          {(
            [
              [t("lavoro.elementpage.created"), ago(el.created_at), el.created_at],
              [t("lavoro.elementpage.updated"), ago(el.updated_at), el.updated_at],
              // Le date pianificate le scrive il piano: qui si leggono, e solo se ci sono.
              ...(el.start_at
                ? [[t("lavoro.elementpage.plannedStart"), date(el.start_at), null] as [string, string, null]]
                : []),
              ...(el.due_at
                ? [[t("lavoro.elementpage.plannedEnd"), date(el.due_at), null] as [string, string, null]]
                : []),
              ...(el.resolved_at
                ? [[t("lavoro.elementpage.closed"), date(el.resolved_at), el.resolved_at] as [string, string, string]]
                : []),
            ] as [string, string, string | null][]
          ).map(([k, v, iso]) => (
            <div key={k} className="contents">
              <dt className="border-b border-hair py-1.5 text-muted">{k}</dt>
              <dd className="m-0 border-b border-hair py-1.5 tabular" title={iso ? fmtDateTime(iso) : undefined}>
                {v}
              </dd>
            </div>
          ))}
        </dl>
      </SideSection>
      {/* Riservatezza: «Chi la vede» (compare per le richieste e per ciò che è già riservato). */}
      {(el.type === "business_request" || detail.confidential?.on) && detail.confidential && (
        <SideSection title={t("riservatezza.title")} open={false}>
          <ConfidentialSide detail={detail} />
        </SideSection>
      )}
      {/* Nel progetto i documenti stanno nella scheda «Documenti»: qui non si ripetono. */}
      <Links
        refKey={key}
        open={false}
        hideDocs={el.type === "project"}
        onTab={onTab}
        tabs={
          el.type === "project"
            ? { deliverable: "documenti", ...(testingOn ? { requirement: "tracciabilita" as TabKey } : {}) }
            : undefined
        }
      />
      {/* Codice: i commit che citano la chiave dell'elemento (compare solo se ce ne sono). */}
      <Suspense fallback={null}>
        <CodiceSection refKey={key} open={false} />
      </Suspense>
      {/* Work management: epic dei team e avanzamento, assegnatario, sprint, ore (WorkSections.tsx). */}
      {moduleOn(access, "work") && <WorkSidebar detail={detail} narrow={narrow} part={workFirst ? "ore" : undefined} />}
      {/* Le etichette di una richiesta (quelle del lavoro stanno nella sezione «Lavoro»). */}
      {el.type === "business_request" && <LabelsSide detail={detail} Section={SideSection} />}
      {el.type !== "project" && moduleOn(access, "knowledge") && <LinkedDocuments refKey={key} open={false} />}
      <Watchers refKey={key} />
      {/* Wiki personale (AI, ondata 4): «aggiungi alla wiki», anche senza AI. */}
      <SideSection title={t("ai.wiki.sideTitle")} open={false}>
        <Suspense fallback={null}>
          <WikiAdd element={key} />
        </Suspense>
      </SideSection>
      {/* Elementi di catalogo senza storia: si eliminano (verifica di usabilità, F20). */}
      {DELETABLE_TYPES.includes(el.type) && (
        <Suspense fallback={null}>
          <EliminaElemento refKey={key} />
        </Suspense>
      )}
    </>
  );
}

/** Oltre questa soglia un gruppo di collegamenti diventa un riepilogo («185 requisiti, tutti verificati»), con l'elenco a richiesta. */
const LINKS_FOLD = 6;
/** Oltre LINKS_TOP_FOLD collegamenti in tutto la sezione ne mostra solo LINKS_TOP_SHOWN, con «Mostra tutti (N)». */
const LINKS_TOP_FOLD = 8;
const LINKS_TOP_SHOWN = 5;

/** Il riepilogo di un gruppo lungo: «tutti Verificato» o «180 chiusi, 5 aperti». */
function summaryOf(t: T, list: LinkedElement[]): string {
  const states = new Set(list.map((x) => x.state || x.type_name));
  if (states.size === 1) return t("lavoro.elementpage.linksAll", { state: [...states][0] });
  const closed = list.filter((x) => x.state_category === "done" || x.state_category === "cancelled").length;
  return t("lavoro.elementpage.linksSplit", { closed, open: list.length - closed });
}

/** Un gruppo di collegamenti: l'elenco, o (se lungo) il riepilogo con «Mostra l'elenco» e, se c'è, il rimando alla scheda. */
function LinkGroup({
  label,
  list,
  tab,
  note,
  onTab,
  refKey,
}: {
  label: string;
  list: LinkedElement[];
  tab?: TabKey;
  note?: string;
  onTab?: (t: TabKey) => void;
  refKey?: string;
}) {
  const t = useT();
  const [all, setAll] = useState(false);
  const long = list.length > LINKS_FOLD;
  return (
    <div className="flex flex-col gap-1" data-testid="collegamenti-gruppo">
      <span className="label text-muted">
        {label} <span className="font-mono tabular">{list.length}</span>
      </span>
      {long && (
        <p className="m-0 flex flex-wrap items-baseline gap-x-2 text-[12.5px]">
          <span>{note ?? summaryOf(t, list)}</span>
          <button type="button" className="text-accent underline" aria-expanded={all} onClick={() => setAll(!all)}>
            {all ? t("lavoro.elementpage.linksHide") : t("lavoro.elementpage.linksShow")}
          </button>
          {tab && onTab && (
            <button type="button" className="text-accent underline" onClick={() => onTab(tab)}>
              {t("lavoro.elementpage.linksTab")}
            </button>
          )}
        </p>
      )}
      {(!long || all) && list.map((c) => <LinkRow key={c.id + (c.relation ?? "")} l={c} refKey={refKey} />)}
    </div>
  );
}

function Links({
  refKey,
  open,
  hideDocs = false,
  tabs,
  onTab,
}: {
  refKey: string;
  open: boolean;
  hideDocs?: boolean;
  tabs?: Record<string, TabKey>;
  onTab?: (t: TabKey) => void;
}) {
  const t = useT();
  const links = useQuery({ queryKey: ["links", refKey], queryFn: () => fieldsApi.links(refKey) });
  // I documenti hanno la loro sezione («Documenti collegati»): qui non si ripetono.
  const l = links.data
    ? {
        ...links.data,
        relations: links.data.relations.filter((r) => (hideDocs ? r.type !== "page" : r.relation_key !== "documents")),
      }
    : links.data;
  const n = l ? (l.parent ? 1 : 0) + l.children.length + l.relations.length : 0;
  const byType = new Map<string, LinkedElement[]>();
  for (const c of l?.children ?? []) byType.set(c.type_name, [...(byType.get(c.type_name) ?? []), c]);
  // Oltre LINKS_TOP_FOLD voci in tutto: le prime LINKS_TOP_SHOWN (prima quelle aperte, poi le altre, nell'ordine di oggi) e «Mostra tutti (N)».
  const [everything, setEverything] = useState(false);
  const folded = n > LINKS_TOP_FOLD && !everything;
  const top = (() => {
    if (!l || !folded) return [] as LinkedElement[];
    const all = [...(l.parent ? [l.parent] : []), ...l.children, ...l.relations];
    const isClosed = (x: LinkedElement) => x.state_category === "done" || x.state_category === "cancelled";
    return [...all.filter((x) => !isClosed(x)), ...all.filter(isClosed)].slice(0, LINKS_TOP_SHOWN);
  })();
  const [adding, setAdding] = useState(false);
  const [touched, setTouched] = useState(false); // dopo «Aggiungi» la sezione resta aperta, anche col primo collegamento
  // I documenti si collegano dalla loro sezione («Documenti collegati»).
  const addTypes = (l?.add_types ?? []).filter((x) => x.key !== "documents");
  const canAdd = !!l?.can_add && addTypes.length > 0;
  // Chi non può scrivere e non ha collegamenti non vede la sezione; chi può la trova sempre, per aggiungere il primo.
  if (l && n === 0 && !canAdd) return null;
  return (
    <SideSection
      title={t("lavoro.elementpage.links")}
      open={open || (!!l && n === 0) || touched}
      aside={<span className="font-mono text-[11.5px] text-muted tabular">{n || ""}</span>}
    >
      <ErrorNote error={links.error} />
      {adding && <AddLink refKey={refKey} types={addTypes} onDone={() => setAdding(false)} />}
      {folded && (
        <div className="flex flex-col gap-0.5" data-testid="collegamenti-primi">
          {top.map((c) => (
            <LinkRow key={c.id + (c.relation ?? "")} l={c} refKey={refKey} />
          ))}
        </div>
      )}
      {n > LINKS_TOP_FOLD && (
        <button
          type="button"
          className="touch-44 self-start text-[12.5px] text-accent underline"
          aria-expanded={everything}
          onClick={() => setEverything(!everything)}
          data-testid="collegamenti-mostra-tutti"
        >
          {everything ? t("lavoro.elementpage.linksTopHide") : t("lavoro.elementpage.linksTopShow", { count: n })}
        </button>
      )}
      {!folded && l?.parent && (
        <div className="flex flex-col gap-1">
          <span className="label text-muted">{t("lavoro.elementpage.parent")}</span>
          <LinkRow l={l.parent} />
        </div>
      )}
      {!folded &&
        [...byType.entries()].map(([type, list]) => (
          <LinkGroup
            key={type}
            label={type}
            list={list}
            tab={tabs?.[list[0].type]}
            note={list[0].type === "deliverable" && tabs ? t("lavoro.elementpage.linksDocsNote") : undefined}
            onTab={onTab}
          />
        ))}
      {!folded && l && l.relations.length > 0 && (
        <LinkGroup
          label={t("lavoro.elementpage.relations")}
          list={l.relations}
          tab={tabs?.[l.relations[0].type]}
          onTab={onTab}
          refKey={refKey}
        />
      )}
      {/* Dentro la sezione e non nel suo titolo: un pulsante dentro <summary> non si raggiunge con le tecnologie assistive. */}
      {canAdd && !adding && (
        <button
          type="button"
          className="touch-44 self-start text-[12.5px] text-accent underline"
          onClick={() => {
            setAdding(true);
            setTouched(true);
          }}
        >
          {t("collegamenti.add")}
        </button>
      )}
    </SideSection>
  );
}

// Aggiorna ciò che un collegamento cambia: l'elenco, la storia e la scheda dei due elementi.
function useRefreshLinks(refKey: string) {
  const qc = useQueryClient();
  return (data?: unknown) => {
    if (data) qc.setQueryData(["links", refKey], data);
    qc.invalidateQueries({ queryKey: ["links"] });
    qc.invalidateQueries({ queryKey: ["activity"] });
    qc.invalidateQueries({ queryKey: ["element"] });
    qc.invalidateQueries({ queryKey: ["kb", "documents"] });
  };
}

/** Riquadro «Aggiungi»: tipo di collegamento, elemento da collegare, «Collega» e «Annulla». */
function AddLink({ refKey, types, onDone }: { refKey: string; types: AddLinkType[]; onDone: () => void }) {
  const t = useT();
  const refresh = useRefreshLinks(refKey);
  const idOf = (x: AddLinkType) => `${x.key}|${x.direction}`;
  const [kind, setKind] = useState(idOf(types[0]));
  const [target, setTarget] = useState("");
  const chosen = types.find((x) => idOf(x) === kind) ?? types[0];
  const add = useInvioUnico({
    mutationFn: () => fieldsApi.addLink(refKey, { type: chosen.key, direction: chosen.direction, target }),
    onSuccess: (data) => {
      refresh(data);
      onDone();
    },
  });
  return (
    <form
      className="flex flex-col gap-2 rounded border border-hair p-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (target) add.mutate();
      }}
    >
      <label className="flex flex-col gap-1 text-[12.5px] text-muted">
        {t("collegamenti.type")}
        <Select
          aria-label={t("collegamenti.type")}
          value={kind}
          onChange={(e) => {
            setKind(e.target.value);
            setTarget("");
          }}
        >
          {types.map((x) => (
            <option key={idOf(x)} value={idOf(x)}>
              {x.label}
            </option>
          ))}
        </Select>
      </label>
      <div className="flex flex-col gap-1 text-[12.5px] text-muted">
        <span>{t("collegamenti.target")}</span>
        <EntitySelect
          kind="element"
          aria-label={t("collegamenti.target")}
          placeholder={t("collegamenti.targetPlaceholder")}
          types={chosen.target_type ? [chosen.target_type] : undefined}
          filter={(o) => !o.label.startsWith(`${refKey} `) && o.value !== refKey}
          value={target}
          onChange={setTarget}
        />
      </div>
      <ErrorNote error={add.error} />
      <div className="flex gap-2">
        <button type="submit" className="btn btn-primary min-h-[44px] sm:min-h-0" disabled={!target || add.isPending}>
          {t("collegamenti.submit")}
        </button>
        <button type="button" className="btn min-h-[44px] sm:min-h-0" onClick={onDone}>
          {t("collegamenti.cancel")}
        </button>
      </div>
    </form>
  );
}

function LinkRow({ l, refKey }: { l: LinkedElement; refKey?: string }) {
  const t = useT();
  const closed = l.state_category === "done" || l.state_category === "cancelled";
  const refresh = useRefreshLinks(refKey ?? "");
  const remove = useInvioUnico({
    mutationFn: () => fieldsApi.removeLink(refKey ?? "", l.relation_id ?? ""),
    onSuccess: (data) => refresh(data),
  });
  const removable = !!refKey && !!l.relation_id && !!l.can_remove;
  const manage = !!l.relation_id && !l.can_remove && l.manage ? l.manage : "";
  const body = (
    <>
      <span className="flex min-w-0 items-baseline gap-1.5">
        <span
          className={`shrink-0 font-mono text-[12px] ${closed ? "text-muted line-through" : l.no_access ? "text-muted" : "text-accent"}`}
        >
          {l.key}
        </span>
        <span className="min-w-0 break-words">{l.title}</span>
      </span>
      <span className="text-[11.5px] text-muted">
        {l.relation ? `${l.relation} · ` : ""}
        {l.state || l.type_name}
        {manage ? ` · ${t(`collegamenti.manage.${manage}` as Key)}` : ""}
        {l.no_access ? ` · ${t("letture.link.noAccess")}` : ""}
      </span>
    </>
  );
  // Un collegato che si vede solo in breve (lettura per modulo) non è un collegamento: non si aprirebbe.
  const row = l.no_access ? (
    <div
      className="flex min-w-0 flex-col py-0.5 text-[13px] text-fg"
      aria-label={t("letture.link.noAccessAria", { key: l.key })}
    >
      {body}
    </div>
  ) : (
    <Link
      to="/e/$key"
      params={{ key: l.key || l.id }}
      className="flex min-w-0 flex-col py-0.5 text-[13px] text-fg no-underline hover:text-accent"
    >
      {body}
    </Link>
  );
  if (!removable) return row;
  return (
    <div className="flex items-start gap-2">
      <div className="min-w-0 flex-1">{row}</div>
      <button
        type="button"
        className="flex min-h-[44px] shrink-0 items-center text-[12px] text-accent underline sm:min-h-0 sm:py-0.5"
        aria-label={t("collegamenti.removeAria", { key: l.key })}
        disabled={remove.isPending}
        onClick={() => remove.mutate()}
      >
        {t("collegamenti.remove")}
      </button>
      <ErrorNote error={remove.error} />
    </div>
  );
}

function Watchers({ refKey }: { refKey: string }) {
  const t = useT();
  const st = useQuery({ queryKey: ["watch", refKey], queryFn: () => collab.watch(refKey) });
  const qc = useQueryClient();
  const set = useMutation({
    mutationFn: (follow: boolean) => collab.setWatch(refKey, follow),
    onSuccess: (data) => qc.setQueryData(["watch", refKey], data),
  });
  if (!st.data) return null;
  const { followers, following, auto } = st.data;
  return (
    <SideSection
      title={t("lavoro.elementpage.watchers")}
      open={false}
      aside={<span className="font-mono text-[11.5px] text-muted tabular">{followers || ""}</span>}
    >
      <p className="m-0 text-[12.5px] text-muted">
        {t("lavoro.elementpage.followers", { count: followers })}{" "}
        {following
          ? auto
            ? t("lavoro.elementpage.followingAuto")
            : t("lavoro.elementpage.following")
          : t("lavoro.elementpage.notFollowing")}
      </p>
      <button
        type="button"
        className="btn self-start px-2 py-0.5 text-[12.5px]"
        aria-pressed={following}
        disabled={set.isPending}
        onClick={() => set.mutate(!following)}
      >
        {following ? t("configurazione.collab.nonSeguire") : t("configurazione.collab.segui")}
      </button>
      <ErrorNote error={set.error} />
      <FollowersList refKey={refKey} />
    </SideSection>
  );
}
