import { RelatedDiagrams } from "../ea/Proposal";
import { PlanField } from "../../components/Scope";
// Pagina di dettaglio completa di un elemento (/e/CHIAVE, alias /requests/CHIAVE), valida
// per tutti i tipi. Desktop: intestazione con titolo modificabile, fase e passaggi; colonna
// principale con descrizione e schede; colonna laterale stretta con fase, campi, persone,
// date, collegamenti e osservatori. Telefono: una colonna, i campi in alto e le schede in una
// barra scorrevole. Riusa le sezioni del dettaglio (ElementSections, Collaboration, ecc.).
import type { TabKey } from "../../routeSearch";
export type { TabKey } from "../../routeSearch";

import { centerTab } from "../../components/TabRail";
import { Fragment, Suspense, lazy, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { reviewsApi } from "../../api/reviewsApi";
import { changeApi } from "../../api/changeApi";
import { api, collab, type ElementDetail } from "../../api";
import { aiApi } from "../../api/aiApi";
import { fieldsApi, type AddLinkType, type LinkedElement } from "../../api/fieldsApi";
import {
  CLICK_TO_EDIT,
  CustomFields,
  EditLink,
  ReadOnlyProvider,
  readOnlyReason,
  useCanEditData,
  useReadOnlyReason,
  useSaveField,
} from "../../components/fields";
import { WhatIsAsked, withoutAsk } from "../demand/WhatIsAsked";
import { RequestQuestions } from "../demand/RequestQuestions";
import { RequestSide } from "../demand/RequestSide";
import { RequestOrigin } from "../demand/RequestOrigin";
import { Markdown } from "../../components/markdown";
import { EntitySelect, Select } from "../../components/select";
import type { Key } from "../../i18n/core";
import { ConfidentialLabel } from "../../components/confidentiality";
import { ConfidentialSide } from "./Confidentiality";
import {
  ElementTitle,
  ErrorNote,
  SectionTitle,
  StageGate,
  date,
  euro,
  Loading,
  mainPath,
  useSingleSubmission,
} from "../../components/ui";
import { CatalogId } from "../ea/catalogId";
import { ImpactFacts, TechnicalAnalysis } from "../demand/Analysis";
import {
  Attachments,
  CommentComposer,
  CommentItem,
  FollowButton,
  useCollabPerms,
  useScrollToHash,
} from "../collab/Collaboration";
import { Approvals, DemandFacts, awaitsMyDecision, describe, fieldNamesOf, useRefreshElement } from "./ElementSections";
import { groupOf, group_by } from "./tabGroups";
import { Transitions, backLine, goesToOther } from "./Transitions";
import type { Transition } from "../../api/goBackApi";
import { FixStageDone, FixStagePanel } from "../demand/FixRequestStage";
import { useFixFromBlock } from "../../components/Blocks";
import {
  REMEDY_EVENT,
  announceRemedy,
  remedyTarget,
  takeRemedy,
  type Remedy,
  type RemedyEvent,
} from "../../components/Remedy";
import { ProcessProposals } from "../processes/ProcessProposals";
import { AskWithdrawal } from "../demand/AskWithdrawal";
import { ProposeCommittee, useCommitteeProposals } from "../committees/ProposeCommittee";
import { AskClarification, useClarifications } from "../demand/AskClarification";
import { backApi } from "../../api/goBackApi";
import { useStateName } from "../../lib/stateLabels";
import { useMe } from "../../shell";
import { moduleOn, type ModuleKey } from "../../modules";
import { Evaluation } from "../demand/Evaluation";
import { IncidentBand } from "../risk/IncidentBand";
import { adminApproval, yourApproval } from "../approvals/DecideStep";
import { RequestFinance } from "../finance/RequestFinance";
import { useNarrow } from "../../components/timeline";
import { WorkSidebar } from "../work/WorkSections";
import { ElementSharing } from "./ElementSharing";
import { useEmptyProjectTabs } from "./emptyProjectTabs";
import { FollowersList, LabelsSide, WorkActionPanel, useWorkActions, type WorkAction } from "../work/ManageableWork";
import { roleKeys, rolesApi } from "../../api/rolesApi";
import { Benefits } from "../demand/Benefits";
import { CRITERIA_FIELD, CriteriaInView, RecordHours } from "../work/DeveloperWork";
// Persone e ruoli con l'editor dei ruoli e il Responsabile.
import { PeopleRoles } from "./PeopleRoles";
// Sintesi di scheda: richiesta «decisione prima» e applicazione 360.
import { RequestSummaryTab } from "../demand/Summary";
import { PathPanel } from "../demand/RequestPath";
// Knowledge (piano, passo 19): documenti collegati; le pagine si aprono nella vista dei documenti.
import { LinkedDocuments } from "../knowledge/KnowledgeSections";
import { Navigate } from "@tanstack/react-router";
import { ago } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { useTypeNames, useWorkTypes } from "../../api/typesApi";
import { StageChip } from "../../components/stageChip";
import { ProjectStage } from "../projects/ProjectStage";
import { AreasWork } from "../projects/AreasWork";
import { StalledParts, useStalledParts } from "../projects/StalledParts";
import { TypeMark } from "../../components/work-ui";
import { TermHint, type TermKey } from "../../components/help";
// Vista breve della richiesta e del progetto per chi non pianifica.
import { BRIEF_TYPES, BriefSwitch, useBriefPref } from "../brief/BriefViewChoice";
import { Altro } from "../../components/tidy";
const RequestBrief = lazy(() => import("../brief/BriefView").then((m) => ({ default: m.RequestBrief })));
const ProjectBrief = lazy(() => import("../brief/BriefView").then((m) => ({ default: m.ProjectBrief })));

type T = ReturnType<typeof useT>;

const ReviewsSection = lazy(() => import("../reviews/ReviewsSection"));
// Assistente nella scheda: si carica solo con l'AI accesa e le funzioni pronte.
const WikiAdd = lazy(() => import("../knowledge/WikiAdd").then((m) => ({ default: m.WikiAdd })));
const CardAssistant = lazy(() => import("../ai/CardAssistant").then((m) => ({ default: m.CardAssistant })));
const CodeSection = lazy(() => import("../devsecops/CodeSection"));
// Status report della richiesta (piano, passo 13): scheda «Stato», caricata alla prima apertura.
const StatusReportsTab = lazy(() => import("../demand/StatusReports").then((m) => ({ default: m.StatusReportsTab })));

// Requisiti, verifica e deroghe: si caricano alla prima apertura.
const RequirementsSection = lazy(() => import("../grc/Requirements"));
const ProjectRequirements = lazy(() => import("../projects/ProjectRequirements"));
const TestSecurityBody = lazy(() => import("../security/SecurityTest").then((m) => ({ default: m.TestSecurityBody })));
const RequirementDetail = lazy(() => import("../grc/Requirements").then((m) => ({ default: m.RequirementDetail })));
const ExceptionDetail = lazy(() => import("../grc/Requirements").then((m) => ({ default: m.ExceptionDetail })));
// Architettura enterprise (piano, passo 20): capability, dipendenze, TIME e tecnologie.
// La pagina dell'applicazione (ea/application): la scheda e, a parte, lavori, codice e rilasci, sicurezza e continuità.
const ApplicationCard = lazy(() =>
  import("../ea/application/ApplicationCard").then((m) => ({ default: m.ApplicationCard })),
);
const WorkTab = lazy(() => import("../ea/application/WorkTab").then((m) => ({ default: m.WorkTab })));
const CodeTab = lazy(() => import("../ea/application/CodeTab").then((m) => ({ default: m.CodeTab })));
const SecurityTab = lazy(() => import("../ea/application/SecurityTab").then((m) => ({ default: m.SecurityTab })));
const ApplicationNow = lazy(() => import("../ea/application/Now").then((m) => ({ default: m.Now })));
const AssetComposition = lazy(() => import("../ea/AssetComposition").then((m) => ({ default: m.AssetComposition })));
const EaSection = lazy(() => import("../ea/EaSection").then((m) => ({ default: m.EaSection })));
// Continuità operativa: «Impatto nel tempo» della BIA ed «Esito» del test di resilienza.
const BiaSection = lazy(() => import("../continuity/BiaSection").then((m) => ({ default: m.BiaSection })));
const TestSection = lazy(() => import("../continuity/TestSection").then((m) => ({ default: m.TestSection })));
// Rischi, incidenti e fornitori ICT (piano, passo 20).
const GrcDetail = lazy(() => import("../risk/RiskDetail"));
const GRC_TYPES = ["risk", "incident", "ict_provider"];
// GRC assistito: solo con l'AI accesa e la funzione «grc» pronta.
const GrcElementAssist = lazy(() => import("../ai/GrcAssistant"));

// Scheda «Produzione» dell'asset logico; quella dell'applicazione è in ea/application/CodeTab.tsx.
const ProductionPanel = lazy(() => import("../devsecops/Devsecops").then((m) => ({ default: m.ProductionPanel })));
// Gate di rilascio (fase 4): scheda dell'applicazione e della richiesta.
const GatePanel = lazy(() => import("../devsecops/GatePanel").then((m) => ({ default: m.GatePanel })));
// Metriche di consegna DORA: riquadro sopra il pannello dell'asset.
const DoraCard = lazy(() => import("../risk/Dora").then((m) => ({ default: m.DoraCard })));

// Eliminare un elemento di catalogo senza storia.
const DeleteItem = lazy(() => import("./DeleteItem"));
const DELETABLE_TYPES = ["application", "logical_asset", "risk", "ict_provider", "control"];

// Conformità (piano, passo 20): sezioni del controllo, dell'evidenza, dell'applicazione e del requisito.
const ControlSection = lazy(() => import("../grc/ComplianceSections").then((m) => ({ default: m.ControlSection })));
const EvidenceSection = lazy(() => import("../grc/ComplianceSections").then((m) => ({ default: m.EvidenceSection })));
const RequirementLinks = lazy(() => import("../grc/ComplianceSections").then((m) => ({ default: m.RequirementLinks })));

import {
  AGENDA_TYPES,
  BringToCommittee,
  ElementBookings,
  useBookingCount,
  useBringToCommittee,
} from "../agenda/ItemAgenda";

// Gestione dei test (docs/development/test-management.md): passi del caso e copertura di story, epic, bug e requisiti.
const ChangeGuide = lazy(() => import("../change/DeliveryGuide").then((m) => ({ default: m.ChangeGuide })));
const ChangeSection = lazy(() => import("../change/ChangeSection").then((m) => ({ default: m.ChangeSection })));
const CaseFactsSide = lazy(() => import("../test/CaseSection").then((m) => ({ default: m.CaseFactsSide })));
const CaseSection = lazy(() => import("../test/CaseSection").then((m) => ({ default: m.CaseSection })));
const CoverageBlock = lazy(() => import("../test/CoverageBlock").then((m) => ({ default: m.CoverageBlock })));
const TraceabilityTab = lazy(() => import("../test/Acceptance").then((m) => ({ default: m.TraceabilityTab })));
const COVERED_TYPES = ["story", "epic", "bug", "requirement"];
// Story proposte dall'AI nella scheda di un epic, sotto la descrizione (funzione «stories», docs/development/ai.md).
const AiStoryProposals = lazy(() => import("../ai/AiStoryProposals").then((m) => ({ default: m.AiStoryProposals })));

// Progetti: Panoramica del PM, Piano, Work package e Milestone del
// progetto; «Dettagli» delle voci di piano; il progetto della richiesta nella scheda «Piano».
const ProjectOverview = lazy(() => import("../projects/ProjectOverview").then((m) => ({ default: m.ProjectOverview })));
const ProgramOverview = lazy(() => import("../projects/ProgramOverview").then((m) => ({ default: m.ProgramOverview })));
const ProjectPlanTab = lazy(() => import("../projects/ProjectPlan").then((m) => ({ default: m.ProjectPlanTab })));
const WorkPackagesTab = lazy(() => import("../projects/ProjectTables").then((m) => ({ default: m.WorkPackagesTab })));
const MilestonesTab = lazy(() => import("../projects/ProjectTables").then((m) => ({ default: m.MilestonesTab })));
const PlanItemPanel = lazy(() => import("../projects/PlanItemPanel").then((m) => ({ default: m.PlanItemPanel })));
const RequestProjectBanner = lazy(() =>
  import("../projects/RequestProject").then((m) => ({ default: m.RequestProjectBanner })),
);
const WorkDoneNow = lazy(() => import("../work/WorkDone").then((m) => ({ default: m.WorkDoneNow })));
const ProjectDocuments = lazy(() =>
  import("../projects/ProjectDocuments").then((m) => ({ default: m.ProjectDocuments })),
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
 * Schede presenti per tipo di elemento. Nella richiesta Requisiti compare dalla Valutazione, Piano e
 * Gate di rilascio dalla Pianificazione; la scheda chiesta dal link (only) resta sempre.
 */
function tabsFor(
  t: T,
  d: ElementDetail,
  tn: ReturnType<typeof useTypeNames>,
  testingOn = false,
  only?: TabKey,
  bookings = 0,
  // Schede che senza contenuto e senza azioni non compaiono, salvo che le chieda il link.
  empty: Partial<Record<TabKey, boolean>> = {},
): Tab[] {
  const ty = d.element.type;
  const tabs: Tab[] = [];
  const req = ty === "business_request";
  // Quando è il progetto a portare avanti la richiesta (project_led), requisiti, impatti nel tempo e gate di rilascio
  // stanno sul progetto: sulla richiesta la scheda c'è solo se un indirizzo la chiede.
  const led = req && !!d.project_led;
  const show = (k: TabKey, meaning: string, onProject = false) =>
    !req || k === only || (reached(d, meaning) && !(onProject && led));
  // La sintesi apre la richiesta («decisione prima»).
  if (ty === "business_request") tabs.push({ key: "summary", label: t("summary.tab") });
  // L'applicazione si apre sulla sua scheda, dove tutto si legge e si cambia; poi ciò che le succede intorno.
  if (ty === "application")
    tabs.push(
      { key: "summary", label: t("ea.application.tab.card") },
      { key: "projects", label: t("ea.application.tab.work") },
      { key: "production", label: t("ea.application.tab.code") },
      { key: "security", label: t("ea.application.tab.security") },
      { key: "gate", label: t("work.elementpage.tabGate") },
    );
  // Il progetto si apre sulla Panoramica del PM; Piano, Work package e Milestone vengono dopo l'attività.
  // Il programma, come il progetto, si apre sulla Panoramica (numeri aggregati e roadmap dei suoi progetti).
  if (ty === "project" || ty === "program") tabs.push({ key: "overview", label: t("projects.tab.overview") });
  // Il work package è la parte del progetto di chi la segue: si apre sul suo cruscotto, poi piano, conti e dati.
  if (ty === "work_package")
    tabs.push(
      { key: "overview", label: t("projects.cruscotto.tab.part") },
      { key: "plan", label: t("projects.cruscotto.tab.plan") },
      { key: "finance", label: t("projects.cruscotto.tab.money") },
    );
  if (PLAN_ITEM_TYPES.includes(ty))
    tabs.push({
      key: "details",
      label: ty === "work_package" ? t("projects.cruscotto.tab.data") : t("work.elementpage.tabDetails"),
    });
  tabs.push({
    key: "activity",
    label: ty === "application" ? t("ea.application.tab.history") : t("work.elementpage.tabActivity"),
  });
  if (ty === "business_request" || d.impact || ty === "review" || ty === "requirement" || ty === "exception")
    tabs.push({
      key: "details",
      label:
        ty === "requirement"
          ? t("work.elementpage.tabVerification")
          : req
            ? t("work.elementpage.tabRequestData")
            : t("work.elementpage.tabDetails"),
    });
  if (GRC_TYPES.includes(ty) && !tabs.some((x) => x.key === "details"))
    tabs.push({ key: "details", label: t("work.elementpage.tabDetails") });
  // Asset logico e capability: la scheda con l'architettura (EaSection) era disegnata ma senza scheda che la aprisse.
  if ((ty === "logical_asset" || ty === "capability") && !tabs.some((x) => x.key === "details"))
    tabs.push({ key: "details", label: t("work.elementpage.tabDetails") });
  // Conformità (piano, passo 20): controlli ed evidenze hanno la loro scheda di dettaglio.
  if (ty === "control" || ty === "evidence")
    tabs.push({
      key: "details",
      label: ty === "control" ? t("work.elementpage.tabCompliance") : t("work.elementpage.tabEvidence"),
    });
  if (ty === "bia") tabs.push({ key: "details", label: t("continuity.biaSection.title") });
  if (ty === "resilience_test") tabs.push({ key: "details", label: t("continuity.test.title") });
  if (ty === "test_case") tabs.push({ key: "details", label: t("testing.steps.title") });
  if (ty === "change") tabs.push({ key: "details", label: t("change.tab") });
  if (ty === "security_test") tabs.push({ key: "details", label: t("security.summary") });
  if (testingOn && COVERED_TYPES.includes(ty)) tabs.push({ key: "test", label: t("testing.coverage.title") });
  if (ty === "business_request")
    tabs.push({ key: "analysis", label: led ? t("work.elementpage.tabAreas") : t("work.elementpage.tabAnalysis") });
  // Senza valutazioni sulla richiesta (le fa il progetto) la scheda sarebbe vuota: non c'è, salvo che sia chiesta dal link.
  const reviewsHere = !empty.assessments || only === "assessments";
  if ((ty === "business_request" && reviewsHere) || ty === "impact")
    tabs.push({ key: "assessments", label: t("work.elementpage.tabReviews") });
  // Valutazioni sul progetto e sul work package (docs/development/project-assessments.md).
  if ((ty === "project" || ty === "work_package") && reviewsHere)
    tabs.push({ key: "assessments", label: t("work.elementpage.tabReviews") });
  if ((ty === "business_request" && reviewsHere && show("requirements", "assessment", true)) || ty === "impact")
    tabs.push({ key: "requirements", label: t("work.elementpage.tabRequirements") });
  // Il progetto può avere requisiti propri anche senza una richiesta di origine.
  if (ty === "project") tabs.push({ key: "requirements", label: t("work.elementpage.tabRequirements") });
  if ((ty === "business_request" && show("plan", "approved", true)) || ty === "project")
    tabs.push({ key: "plan", label: req ? t("analysis.plan.tab") : t("work.elementpage.tabPlan") });
  if (ty === "project")
    tabs.push(
      { key: "wp", label: tn.plural("work_package", t("projects.tab.workPackages")) },
      { key: "milestone", label: t("projects.tab.milestones") },
    );
  // Lo status report passa sul progetto (projects.md, passo 5): la scheda «Stato» c'è anche lì.
  if (ty === "business_request" || (ty === "project" && (!empty.status || only === "status")))
    tabs.push({ key: "status", label: t("work.elementpage.tabStatus") });
  if (ty === "logical_asset") tabs.push({ key: "production", label: t("work.elementpage.tabProduction") });
  // Il gate sta dove si lavora: sull'applicazione, sulla richiesta e sul change (il release manager porta avanti il change).
  // Sul change compare con la prima versione collegata: prima non c'è niente da valutare.
  if (
    (ty === "change" && (!empty.gate || only === "gate")) ||
    (ty === "business_request" && show("gate", "approved", true))
  )
    tabs.push({ key: "gate", label: t("work.elementpage.tabGate") });
  // Le prenotazioni agli organi si vedono dove sta il passo: nelle approvazioni, anche se non c'è un'approvazione.
  if (ty === "business_request" || d.approvals.length > 0 || (AGENDA_TYPES.includes(ty) && bookings > 0))
    tabs.push({ key: "approvals", label: t("work.elementpage.tabApprovals"), count: d.approvals.length });
  if (ty === "project") tabs.push({ key: "documents", label: t("projects.documenti.tab") });
  if (ty === "project" && testingOn && (!empty.traceability || only === "traceability"))
    tabs.push({ key: "traceability", label: t("traceability.tab") });
  if (!empty.attachments || only === "attachments")
    tabs.push({ key: "attachments", label: t("work.elementpage.tabAttachments") });
  return tabs;
}

/** I tipi con i dati in una scheda propria: è quella che si apre per prima. */
const DETAILS_FIRST = [
  "risk",
  "incident",
  "ict_provider",
  "control",
  "evidence",
  "bia",
  "resilience_test",
  "test_case",
  "logical_asset",
  "capability",
  "change",
  "security_test",
];

/**
 * Tab con cui si apre il dettaglio quando il link non ne indica una: la decisione in attesa per chi
 * deve decidere; poi «Dettagli» per gli incidenti e «Conformità» per i controlli; poi la scheda utile per il ruolo
 * che ha sull'elemento; altrimenti la sintesi (richiesta e applicazione) o l'attività (con i commenti).
 * Un link a #commenti (notifiche, menzioni) apre l'attività, dove stanno i commenti.
 */
function defaultTab(d: ElementDetail, tabs: Tab[], memberId?: string): TabKey {
  const has = (k: TabKey) => tabs.some((t) => t.key === k);
  if (window.location.hash === "#commenti") return "activity";
  if (awaitsMyDecision(d) && has("approvals")) return "approvals";
  // Rischio, incidente, controllo, BIA, prova…: la sostanza sta in «Dettagli», non nei commenti.
  if (DETAILS_FIRST.includes(d.element.type) && has("details")) return "details";
  // Chi ha chiesto segue l'andamento con gli status report; finché la richiesta non è partita non ce ne sono, e serve rileggerla.
  const mine = new Set(d.stakeholders.filter((s) => memberId && s.member_id === memberId).map((s) => s.role));
  if (
    d.element.type === "business_request" &&
    d.element.state_category !== "todo" &&
    mine.size > 0 &&
    [...mine].every((r) => r === "requester" || r === "business_owner") &&
    has("status")
  )
    return "status";
  if (mine.has("compliance") && has("gate")) return "gate";
  if (
    ["reviewer", "review_lead", "review_owner", "review_compiler", "compliance"].some((r) => mine.has(r)) &&
    has("requirements")
  )
    return "requirements";
  if (has("overview")) return "overview";
  if (PLAN_ITEM_TYPES.includes(d.element.type) && has("details")) return "details";
  return has("summary") ? "summary" : "activity";
}

/** I moduli che riempiono «Sicurezza e continuità» di un'applicazione: senza nessuno dei tre la scheda sarebbe vuota. */
const SECURITY_MODULES: ModuleKey[] = ["devsecops", "grc", "continuity"];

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
  path?: "/e/$key" | "/requests/$key";
}) {
  const t = useT();
  const tn = useTypeNames();
  const detail = useQuery({ queryKey: ["element", refKey], queryFn: () => api.element(refKey) });
  const d = detail.data;
  const narrow = useNarrow();
  // Una colonna sola: ciò che sta di lato scenderebbe in fondo alla pagina.
  const small = useNarrow("(max-width: 1023px)");
  const me = useMe();
  // Il vecchio indirizzo ?tab=agenda porta alle prenotazioni, che ora stanno nelle approvazioni (Avanzamento).
  // Così ?tab=details di un'applicazione, che ora si cambia nella sua scheda: i collegamenti salvati restano buoni.
  const tab: TabKey | undefined =
    tabParam === "agenda" ? "approvals" : tabParam === "details" && d?.application ? "summary" : tabParam;
  const nBookings = useBookingCount(refKey);
  // Le valutazioni ci sono solo se l'organizzazione ha tipi con quell'ambito: altrimenti la scheda è vuota.
  const isRequest = d?.element.type === "business_request";
  const reviewsOn = useQuery({
    queryKey: ["reviews", "element", refKey],
    queryFn: () => reviewsApi.forElement(refKey),
    enabled: isRequest || d?.element.type === "project" || d?.element.type === "work_package",
    retry: false,
  });
  // Lo stesso se è il progetto a portare avanti la richiesta e sulla richiesta non ne è stata aperta nessuna.
  const noReviews =
    !!reviewsOn.data &&
    reviewsOn.data.items.length === 0 &&
    (reviewsOn.data.types.length === 0 || (isRequest && !!d?.project_led));
  const change = useQuery({
    queryKey: ["change", refKey],
    queryFn: () => changeApi.view(refKey),
    enabled: d?.element.type === "change",
    retry: false,
  });
  // Chi può caricare trova sempre la scheda «Allegati»; agli altri serve solo se c'è qualcosa da aprire.
  const { canUpload } = useCollabPerms();
  const attached = useQuery({
    queryKey: ["attachments", refKey],
    queryFn: () => collab.attachments(refKey),
    enabled: !!me.data && !canUpload,
  });
  const isProject = d?.element.type === "project";
  const empty = {
    ...useEmptyProjectTabs(refKey, isProject, moduleOn(me.data, "testing")),
    assessments: noReviews,
    // Il gate valuta anche una versione solo pianificata: sta nel perimetro del change prima di arrivare.
    gate: !change.data?.releases.length && !change.data?.scope?.targets.some((x) => !!x.version),
    attachments: attached.data?.items.length === 0,
  };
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
    return <Navigate to="/documents/$key" params={{ key: d.element.key }} replace />;
  // Una chiave di prima (alias: l'elemento è stato rinumerato con il prefisso del tipo, es. PRJ-7 → WP-3):
  // l'indirizzo passa alla chiave di oggi, senza una voce in più nella cronologia.
  if (d.element.key && ELEMENT_KEY.test(refKey) && refKey.toUpperCase() !== d.element.key) {
    return <Navigate to={path} params={{ key: d.element.key }} search={{ tab: tab }} replace />;
  }
  const tabs = tabsFor(t, d, tn, moduleOn(me.data, "testing"), tab, nBookings, empty).filter(({ key }) => {
    if (key === "documents") return moduleOn(me.data, "knowledge");
    if (key === "status" || key === "assessments") return moduleOn(me.data, "demand") || moduleOn(me.data, "projects");
    if (key === "production" || key === "gate") return moduleOn(me.data, "devsecops");
    if (key === "security") return SECURITY_MODULES.some((m) => moduleOn(me.data, m));
    return true;
  });
  const active = tabs.find((x) => x.key === tab)?.key ?? defaultTab(d, tabs, me.data?.active_tenant?.member_id);
  // Vista breve: per richiesta e progetto, se la persona la preferisce e il link non chiede una scheda.
  // Chi deve decidere un'approvazione arriva invece sui pulsanti della decisione, come prima.
  const hasBrief = BRIEF_TYPES.includes(d.element.type);
  // Nella richiesta la descrizione va in cima, tranne quando c'è una decisione in attesa: quella resta la prima cosa.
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
  const app = d.element.type === "application";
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
          <IncidentBand refKey={d.element.key || d.element.id} detail={d} onOpen={() => onTab("details")} />
        )}
        <div className="grid min-w-0 flex-1 grid-cols-1 border-t border-hair lg:grid-cols-[minmax(0,1fr)_340px]">
          <aside
            aria-label={t("work.elementpage.sidebarLabel")}
            className="order-2 flex min-w-0 flex-col gap-5 border-t border-hair px-4 py-5 md:px-7 lg:order-none lg:col-start-2 lg:row-start-1 lg:border-t-0 lg:border-l lg:px-5"
          >
            {req && active === "summary" && !small && <RequestSide detail={d} onTab={onTab} />}
            <Sidebar
              detail={req ? withoutAsk(d) : d}
              narrow={narrow}
              onTab={onTab}
              testingOn={moduleOn(me.data, "testing")}
            />
          </aside>
          <div className="order-1 flex min-w-0 flex-col gap-5 px-4 py-5 md:px-7 lg:order-none lg:col-start-1 lg:row-start-1">
            {/* Nella richiesta le schede stanno subito sotto la testata; ciò che segue è la Sintesi. Nelle altre schede il
              Percorso è in una riga, così si vede subito il contenuto scelto. */}
            {(req || project || app) && <ElementTabs type={d.element.type} tabs={tabs} active={active} onTab={onTab} />}
            {/* la descrizione è la prima cosa della Sintesi (le prime righe, il resto dietro «Mostra tutta la descrizione»),
              tranne quando c'è una decisione in attesa. */}
            {!app && d.element.key && moduleOn(me.data, "architecture") && <RelatedDiagrams refKey={d.element.key} />}
            {req && active === "summary" && small && !decideHere && <RequestSide detail={d} onTab={onTab} />}
            {req && active === "summary" && !decideHere && <WhatIsAsked detail={d} />}
            {req && active === "summary" && !decideHere && <RequestQuestions detail={d} />}
            {(req || d.element.type === "impact") && (
              <PathPanel
                refKey={d.element.key || d.element.id}
                onTab={onTab}
                compact={active === "approvals" || (req && active !== "summary")}
              />
            )}
            {moduleOn(me.data, "work") && (d.element.type === "epic" || d.element.type === "work_package") && (
              <Suspense fallback={null}>
                <WorkDoneNow detail={d} />
              </Suspense>
            )}
            {/* La descrizione viene prima dell'assistente: si legge di cosa si tratta, poi si chiede aiuto. Nella richiesta
              sta subito sotto stato e prossimo passo: è ciò che il demand manager vuole leggere per primo. Nelle
              altre schede con la sintesi (applicazione) resta sotto. */}
            {/* Con una decisione in attesa la si trova per prima; la descrizione segue nella sintesi. */}
            {moduleOn(me.data, "timesheet") && <RecordHours detail={d} />}
            {!req && !project && !app && <Description detail={d} />}
            {req && active === "summary" && <Benefits key={d.element.id} detail={d} />}
            <CriteriaInView detail={d} />
            {/* Nella richiesta, fuori dalla Sintesi o in attesa di decisione sul telefono, prima viene il lavoro. Resta lo
              stesso componente, così una risposta già chiesta non si perde passando da una scheda all'altra. */}
            <CardAssistantGate
              detail={d}
              onTab={onTab}
              className={
                app || (req && active !== "summary") ? "order-last" : req && decideHere ? "max-md:order-last" : ""
              }
            />
            {/* Epic: story proposte dall'AI sotto la descrizione (compare solo con la funzione pronta). */}
            {d.element.type === "epic" && d.element.key && (
              <Suspense fallback={null}>
                <AiStoryProposals epic={d.element.key} />
              </Suspense>
            )}
            {!req && !project && !app && (
              <ElementTabs type={d.element.type} tabs={tabs} active={active} onTab={onTab} />
            )}
            <div
              role="tabpanel"
              id={`scheda-${active}`}
              aria-labelledby={`tab-${active}`}
              className="flex min-w-0 flex-col gap-6"
            >
              {project && active === "overview" && (
                <AreasWork key={d.element.id} refKey={d.element.key || d.element.id} />
              )}
              {project && active === "overview" && <Description detail={d} clamp />}
              <TabBody detail={d} tab={active} onTab={onTab} />
            </div>
            {req && active === "summary" && decideHere && (
              <>
                {small && <RequestSide detail={d} onTab={onTab} />}
                <WhatIsAsked detail={d} />
                <RequestQuestions detail={d} />
              </>
            )}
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
  if (!f.summaries && !f.gaps && !f.drafts) return null;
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
  // «Correggi la fase»: per ogni tipo con processo, a chi amministra il processo o ne è responsabile.
  const correction = useQuery({
    queryKey: ["element", key, "correzione"],
    queryFn: () => backApi.correction(key),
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
  // «Porta a un comitato…»: la prenotazione fuori dal processo; dentro il processo la offre il blocco che aspetta l'organo.
  const [booking, setBooking] = useState(false);
  // Elimina, sposta in un altro team, cambia tipo (lavoro dei team): la conferma si apre sotto la testata.
  const [workAction, setWorkAction] = useState<WorkAction | null>(null);
  const workActions = useWorkActions(detail);
  const porta = useBringToCommittee(detail);
  // I passaggi in uscita (sospendere, annullare, respingere) stanno in «Altro»: in vista resta il passo avanti. Negli altri
  // tipi solo se qualcosa resta in vista: un incidente chiuso con il solo «Riapri» lo tiene come pulsante.
  const moves = detail.transitions as Transition[];
  const held = useStalledParts(key, el.type === "project");
  // Se il lavoro aspetta una fase, la normale transizione del progetto si trova in Altro.
  // Restano visibili i blocchi e i passaggi eccezionali che richiedono una spiegazione.
  const gateFirst = !!held && held.status !== "pending" && !brief;
  // Anche nelle richieste e nei progetti, da una fase fuori percorso ancora aperta («Progetto annullato»: chiudi o
  // rimetti in portafoglio): se nessun passaggio resta in vista, quelli che ci sono sono il modo di uscirne.
  const parked = !!detail.phases?.find(
    (p) => p.name === el.state && p.off_path && p.category !== "done" && p.category !== "cancelled",
  );
  const anyInView = moves.some((x) => !goesToOther(x));
  const inOther = ((el.type === "project" || el.type === "business_request") && !parked) || anyInView;
  const exits = parked && !anyInView;
  const quietMoves = (inOther ? moves.filter((x) => goesToOther(x, gateFirst)) : []).map((x) => ({
    to: x.to,
    label: x.label,
    line: backLine(x, detail, nm, t),
    blocked: x.blocked.length > 0 && !x.can_override ? x.blocked.join("; ") : null,
  }));
  const chiarimenti = useClarifications(detail);
  const proposte = useCommitteeProposals(detail);
  const [corrected, setCorrected] = useState<string | null>(null);
  // La fase proposta quando la correzione si apre da un campo bloccato (Blocks.tsx).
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
    ? t("summary.closedElement")
    : c && c.targets.length > 0
      ? t("summary.closedFinalCorrect")
      : t("summary.closedFinal");
  useFixFromBlock(!!c && c.targets.length > 0, (to) => openCorrection(to));
  useEffect(() => {
    // Arrivati da un campo bloccato di un'altra pagina: il rimedio annunciato prima che la scheda ci fosse.
    if (c && c.targets.length > 0) {
      const r = takeRemedy("correct_phase");
      if (r?.target) openCorrection(r.target);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [!!c]);
  const hasStages = (detail.phases ?? []).length > 0;
  const stageNamed =
    !["project", "business_request", "impact"].includes(el.type) &&
    mainPath(detail.phases).some((p) => p.name === el.state);
  const obbligo = detail.demand?.is_mandatory ? (
    <span className="pillola pillola-flag self-start font-semibold">
      {detail.demand.regulatory_deadline
        ? t("work.elementpage.mandatoryDeadline", { date: date(detail.demand.regulatory_deadline) })
        : t("work.elementpage.mandatory")}
    </span>
  ) : null;
  return (
    <header className="ux-element flex flex-col gap-2 px-4 pt-3.5 pb-3 md:px-7">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <span className="ux-key inline-flex flex-wrap items-center gap-1.5 text-[12px] font-semibold text-muted">
          <TypeMark type={el.type} />
          {el.type === "business_request" ? (
            <Link to="/requests" className="text-muted no-underline hover:text-fg">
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
              el.key || t("work.elementpage.draft")
            )}
          </span>
          {el.type === "business_request" && <span> · {tn.name(el.type, el.type_name)}</span>}
          {el.type === "business_request" && <RequestOrigin detail={detail} />}
          {detail.previous_keys && detail.previous_keys.length > 0 && (
            <span data-testid="chiavi-precedenti" title={t("keys.previous.spiega")}>
              {" · "}
              {t("keys.previous.etichetta", { keys: detail.previous_keys.join(", ") })}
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
          {t("summary.inApproval")}
        </p>
      )}
      {readOnly === "frozen" && (
        <p className="m-0 text-[12.5px] text-muted" data-testid="in-portafoglio-ferma">
          {t("requests.ferma.line")}
        </p>
      )}
      {detail.element.confidential && <ConfidentialLabel />}
      {!hasStages && obbligo}
      {/* Nella vista breve la decisione è in «Cosa tocca a te». */}
      {waiting && el.type !== "change" && !brief && (
        <div
          role="status"
          className="flex max-w-3xl flex-wrap items-center gap-x-4 gap-y-2 border-l-[3px] border-accent bg-sel/40 px-3 py-2"
        >
          <span className="flex min-w-0 flex-col">
            <span className="font-semibold">{t("work.elementpage.awaitingDecision")}</span>
            <span className="text-[12.5px] text-muted">
              {t("work.elementpage.stage", { stage: waiting.stage })}
              {waiting.amount_cents ? ` · ${euro(waiting.amount_cents)}` : null}
            </span>
          </span>
          {active !== "approvals" && (
            <button type="button" className="btn btn-primary touch-44 ml-auto" onClick={() => onTab("approvals")}>
              {t("work.elementpage.goToDecision")}
            </button>
          )}
        </div>
      )}
      {/* Tocca ad altri, ma chi amministra la può decidere d'ufficio: lo dice qui, con chi si aspetta. */}
      {!waiting && byAdmin && el.type !== "change" && active !== "approvals" && (
        <div
          role="status"
          className="flex max-w-3xl flex-wrap items-center gap-x-4 gap-y-2 border-l-[3px] border-hair px-3 py-2"
          data-testid="approvazione-di-altri"
        >
          <span className="flex min-w-0 flex-1 basis-60 flex-col">
            <span className="font-semibold">
              {t("separation.waits", { stage: byAdmin.request.stage, who: byAdmin.step.approver })}
            </span>
            <span className="text-[12.5px] text-muted">{t("separation.you_can")}</span>
          </span>
          <button type="button" className="btn touch-44" onClick={() => onTab("approvals")}>
            {t("separation.decide")}
          </button>
        </div>
      )}
      {hasStages && (
        <div className="flex max-w-4xl flex-col gap-1.5">
          {/* Richiesta e impatto hanno le fasi nel Percorso, sotto: qui solo la fase attuale. La barra resta
              dove il Percorso è chiuso in una riga (scheda Approvazioni, telefono) e nella vista breve. */}
          {/* nel progetto la fase che conta è quella del piano; il ciclo di vita è un'etichetta. */}
          {el.type === "project" ? (
            <ProjectStage highlighted={gateFirst ? held?.phase : undefined} refKey={key} onPlan={() => onTab("plan")} />
          ) : (
            (brief || narrow || active === "approvals" || (el.type !== "business_request" && el.type !== "impact")) && (
              <StageGate states={detail.phases} current={el.state} size="lg" names />
            )
          )}
          <p className="m-0 flex flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px] text-muted">
            {obbligo}
            {/* Da tablet in su la barra scrive già il nome della fase; sul telefono scrive solo a che punto si è. */}
            <span className={stageNamed ? "md:hidden" : undefined}>
              {el.type === "project" ? t("projects.head.state") : t("work.elementpage.currentStage")}{" "}
              <StageChip states={detail.phases} current={el.state} bare />
            </span>
            {detail.process && (
              <span>
                {t("work.elementpage.process")} {detail.process.name}{" "}
                <span className="font-mono tabular">v{detail.process.version}</span>
              </span>
            )}
          </p>
        </div>
      )}
      {/* Parti ferme a un cancello di fase: chi coordina lo legge qui, col passo che le sblocca. */}
      {held && (
        <StalledParts
          data={held}
          refKey={key}
          onPlan={
            active === "plan"
              ? undefined
              : () => {
                  announceRemedy({ kind: "project_gate", target: key + "/" + held.phase });
                  onTab("plan");
                }
          }
        />
      )}
      <Transitions
        detail={detail}
        onDone={refresh}
        quietForward={el.type === "project"}
        gateFirst={gateFirst}
        quietInMenu={inOther}
        exits={exits}
        menuPick={pick}
      />
      {detail.process && <ProcessProposals refKey={key} phase={el.state} />}
      <AskWithdrawal detail={detail} />
      {workAction && (
        <WorkActionPanel key={workAction} detail={detail} action={workAction} onClose={() => setWorkAction(null)} />
      )}
      <AskClarification detail={detail} open={asking} setOpen={setAsking} />
      <ProposeCommittee detail={detail} open={proposing} setOpen={setProposing} />
      {porta.eligible && (
        <BringToCommittee refKey={key} open={booking} setOpen={setBooking} onSeen={() => onTab("approvals")} />
      )}
      {correcting && c && (
        <section
          aria-labelledby="correggi-fase-scheda"
          className="flex min-w-0 flex-col gap-2 border-l-2 border-flag pl-3 text-[13px]"
          data-testid="correggi-fase"
          data-rimedio="correct_phase"
        >
          <h3 id="correggi-fase-scheda" className="m-0 text-[13px] font-semibold">
            {t("path.fix.title")}
          </h3>
          <FixStagePanel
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
      {corrected && !correcting && <FixStageDone refKey={key} to={nm(corrected)} />}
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
            title={t("work.elementpage.editTitle")}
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
        {t("work.elementpage.title")}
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
          {t("work.elementpage.save")}
        </button>
        <button type="button" className="btn" onClick={() => setEditing(false)}>
          {t("work.elementpage.cancel")}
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
    <Altro label={t("work.elementpage.moreLabel")} ruolo="menu">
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
        {copied ? t("work.elementpage.linkCopied") : t("work.elementpage.copyLink")}
      </button>
      {onBrief && (
        <button type="button" role="menuitem" data-testid="vista-breve-in-altro" onClick={onBrief}>
          {t("shortView.brief")}
        </button>
      )}
      {onCorrect && (
        <button type="button" role="menuitem" onClick={onCorrect}>
          {t("path.fix.open")}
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
          {t("portal.chiedi.open")}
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
          <span>{t("committee.propose.open")}</span>
          <span className="text-[12px] text-muted">{t("committee.propose.menuHint")}</span>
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
          {t(`work.gestibile.menu.${a}`)}
        </button>
      ))}
      {el.type === "business_request" && (
        <>
          <Link role="menuitem" to="/requests" search={{ sel: el.key }}>
            {t("work.elementpage.showInList")}
          </Link>
          <Link role="menuitem" to="/requests/$key/plan" params={{ key: el.key }}>
            {t("analysis.plan.tab")}
          </Link>
        </>
      )}
      {el.type === "review" && (
        <Link role="menuitem" to="/assessments/$key" params={{ key: el.key }}>
          {t("work.elementpage.openQuestionnaire")}
        </Link>
      )}
      {detail.impact && (
        <Link role="menuitem" to="/e/$key" params={{ key: detail.impact.request_key }}>
          {t("work.elementpage.requestKey", { key: detail.impact.request_key })}
        </Link>
      )}
    </Altro>
  );
}

// ---------------------------------------------------------------------
// Descrizione

function Description({ detail, clamp = false, title }: { detail: ElementDetail; clamp?: boolean; title?: string }) {
  const t = useT();
  const heading = title ?? t("work.elementpage.description");
  const [expanded, setExpanded] = useState(false);
  const canEdit = useCanEditData(detail);
  const save = useSaveField(detail);
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");
  const body = detail.element.body_text;
  // Lunga: più di un paio di capoversi o di qualche riga di testo; sotto resta intera.
  const lunga = !!body && (body.length > 360 || body.split("\n").filter((r) => r.trim()).length > 5);
  const write = () => {
    setDraft(body);
    save.reset();
    setEditing(true);
  };
  if (!body && !canEdit) return null;
  return (
    <section id="descrizione-scheda" className="flex scroll-mt-24 flex-col gap-2" aria-label={heading}>
      <SectionTitle aside={<EditLink on={canEdit && !editing && !!body} onClick={write} />}>{heading}</SectionTitle>
      {editing ? (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate({ body_text: draft }, { onSuccess: () => setEditing(false) });
          }}
        >
          <label className="sr-only" htmlFor="descrizione">
            {heading}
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
              {t("work.elementpage.save")}
            </button>
            <button type="button" className="btn" onClick={() => setEditing(false)}>
              {t("work.elementpage.cancel")}
            </button>
            <span className="text-[12px] text-muted">{t("summary.descriptionHelp.help")}</span>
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
              {expanded ? t("work.elementpage.descriptionLess") : t("work.elementpage.descriptionAll")}
            </button>
          )}
        </div>
      ) : (
        <button type="button" className="btn touch-44 self-start" onClick={write}>
          {t("work.elementpage.writeDescription")}
        </button>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------
// Schede

/**
 * Le schede dell'elemento. Il progetto le raggruppa per domanda: «Avanzamento · Piano · Storia». Tutto sta in una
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

function ElementTabs({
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
      <TabBar type={type} tabs={tabs} active={active} onTab={onTab} />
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

function TabBar({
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
  const groups = group_by(type, tabs);
  if (!groups) return <Tabs tabs={tabs} active={active} onTab={onTab} />;
  const open = groupOf(groups, active) ?? groups[0];
  const label = (k: string) => t(`projects.gruppi.${k}` as "projects.gruppi.piano");
  return (
    <nav
      ref={bar}
      aria-label={t("projects.gruppi.aria")}
      data-testid="schede-gruppi"
      className="relative -mx-4 flex items-end gap-x-5 overflow-x-auto border-b border-hair px-4 md:mx-0 md:flex-wrap md:gap-y-1 md:overflow-visible md:px-0"
    >
      {groups.map((g) => {
        const on = g.key === open.key;
        // Un conto sul gruppo chiuso: le approvazioni (la decisione in attesa si vede anche da qui).
        const count = g.tabs.reduce((n, x) => n + (x.count ?? 0), 0);
        // Un gruppo con una scheda sola non ha un secondo livello: il suo nome è la scheda.
        const lone = g.tabs.length === 1;
        return (
          <Fragment key={g.key}>
            <button
              type="button"
              {...(lone && on
                ? {
                    id: `tab-${g.tabs[0].key}`,
                    "aria-controls": `scheda-${g.tabs[0].key}`,
                    "aria-current": "page" as const,
                  }
                : { "aria-current": on ? ("true" as const) : undefined })}
              data-gruppo={g.key}
              className={`shrink-0 pb-2.5 whitespace-nowrap ${on ? (lone ? "border-b-2 border-fg font-semibold" : "text-[12.5px] font-semibold text-muted") : "text-muted hover:text-fg"} ${g !== groups[0] ? "border-l border-hair pl-5" : ""}`}
              onClick={() => !on && onTab(g.tabs[0].key)}
            >
              {label(g.key)}
              {on
                ? !lone && <span aria-hidden="true">:</span>
                : !!count && <span className="ml-1.5 font-mono text-[11px] tabular">{count}</span>}
            </button>
            {on && !lone && (
              <div role="tablist" aria-label={t("work.elementpage.tabs")} className="flex shrink-0 gap-5 md:contents">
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
      aria-label={t("work.elementpage.tabs")}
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
function NoApproval({ refKey }: { refKey: string }) {
  const t = useT();
  const n = useBookingCount(refKey);
  return n > 0 ? null : <p className="m-0 text-muted">{t("work.elementpage.noApprovals")}</p>;
}

function TabBody({ detail, tab, onTab }: { detail: ElementDetail; tab: TabKey; onTab: (t: TabKey) => void }) {
  const t = useT();
  const el = detail.element;
  const key = el.key || el.id;
  const refresh = useRefreshElement(key);
  switch (tab) {
    case "summary":
      if (el.type !== "application") return <RequestSummaryTab detail={detail} onTab={onTab} />;
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <ApplicationCard
            detail={detail}
            onTab={onTab}
            about={<Description detail={detail} title={t("ea.application.about")} />}
          />
        </Suspense>
      );
    case "projects":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <WorkTab appKey={key} />
        </Suspense>
      );
    case "security":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <SecurityTab detail={detail} />
        </Suspense>
      );
    case "finance":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <PlanItemPanel refKey={key} view="conti" />
        </Suspense>
      );
    case "overview":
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
    case "activity":
      return <ActivityFeed detail={detail} />;
    case "test":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <CoverageBlock refKey={key} />
        </Suspense>
      );
    case "details":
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
          {el.type === "logical_asset" && (
            <Suspense fallback={null}>
              <AssetComposition id={el.id} />
            </Suspense>
          )}
          {(el.type === "logical_asset" || el.type === "capability") && (
            <Suspense fallback={<Loading className="text-muted" />}>
              <EaSection refKey={key} />
            </Suspense>
          )}
          {el.type === "change" && (
            <Suspense fallback={<Loading className="text-muted" />}>
              <ChangeSection refKey={key} />
            </Suspense>
          )}
          {el.type === "security_test" && (
            <Suspense fallback={<Loading className="text-muted" />}>
              <TestSecurityBody refKey={key} embedded />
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
            <Link to="/assessments/$key" params={{ key: el.key }} className="btn btn-primary self-start no-underline">
              {t("work.elementpage.openQuestionnaire")}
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
            {el.type === "requirement" && <RequirementLinks refKey={key} />}
          </Suspense>
        </>
      );
    case "requirements":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          {el.type === "project" ? (
            <ProjectRequirements refKey={key} />
          ) : (
            <RequirementsSection refKey={key} isImpact={el.type === "impact"} />
          )}
        </Suspense>
      );
    case "analysis":
      return <TechnicalAnalysis detail={detail} onDone={refresh} />;
    case "assessments":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <ReviewsSection
            refKey={key}
            on={el.type === "impact" || el.type === "project" || el.type === "work_package" ? el.type : "request"}
          />
        </Suspense>
      );
    case "plan":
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
    case "traceability":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <TraceabilityTab refKey={key} />
        </Suspense>
      );
    case "documents":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <ProjectDocuments refKey={key} />
        </Suspense>
      );
    case "status":
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <StatusReportsTab refKey={key} kind={el.type === "project" ? "project" : "request"} />
        </Suspense>
      );
    case "agenda": // vecchio indirizzo: le prenotazioni stanno nelle approvazioni
    case "approvals":
      return (
        <>
          {detail.approvals.length > 0 ? <Approvals detail={detail} onDone={refresh} /> : <NoApproval refKey={key} />}
          {AGENDA_TYPES.includes(el.type) && <ElementBookings refKey={key} />}
        </>
      );
    case "attachments":
      return <Attachments refKey={key} />;
    case "production":
      if (el.type === "application")
        return (
          <Suspense fallback={<Loading className="text-muted" />}>
            <CodeTab detail={detail} />
          </Suspense>
        );
      return (
        <Suspense fallback={<Loading className="text-muted" />}>
          <DoraCard scope="asset" subject={el.id} />
          <ProductionPanel refKey={key} />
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
    <section ref={ref} id="commenti" className="flex flex-col gap-2" aria-label={t("work.elementpage.tabActivity")}>
      <div
        role="radiogroup"
        aria-label={t("work.elementpage.activityFilter")}
        className="flex self-start border border-hair text-[12px]"
      >
        {(
          [
            ["tutto", t("work.elementpage.filterAll")],
            [
              "commenti",
              nComments
                ? t("work.elementpage.filterCommentsN", { count: nComments })
                : t("work.elementpage.filterComments"),
            ],
            ["storia", t("work.elementpage.filterHistory")],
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
          {filter === "commenti" ? t("work.elementpage.noComments") : t("work.elementpage.nothingToShow")}
        </p>
      )}
      {filter === "commenti" && nEvents > 0 && (
        <button
          type="button"
          className="touch-44 self-start py-1 text-left text-[12.5px] text-muted underline hover:text-fg"
          onClick={() => setFilter("tutto")}
        >
          {t("work.elementpage.systemEvents", { count: nEvents })}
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
    <section className="flex flex-col gap-3" aria-label={t("analysis.plan.tab")}>
      <SectionTitle
        aside={
          <Link to="/requests/$key/plan" params={{ key: rq.key }} className="text-[12px] text-accent underline">
            {t("work.elementpage.openGantt")}
          </Link>
        }
      >
        {t("analysis.plan.tab")}
      </SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">
        {t("work.elementpage.window")}{" "}
        <span className="text-fg tabular">
          {rq.start ? date(rq.start) : "—"} → {rq.end ? date(rq.end) : "—"}
        </span>{" "}
        · {t("work.elementpage.scheduled", { scheduled: rq.scheduled, count: rq.impacts })}
      </p>
      {tasks.length === 0 ? (
        <p className="m-0 text-muted">{t("work.elementpage.noImpacts")}</p>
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
                      ? t("work.elementpage.fromTo", { from: date(k.start), to: date(k.end) })
                      : t("work.elementpage.unscheduled")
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
 * «Compila il campo» (Remedy.tsx): ogni campo del pannello Campi è marcato data-rimedio="field:<chiave>".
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
  // I criteri di accettazione della story stanno al centro (CriteriaInView): qui non si ripetono.
  const elsewhere = el.type === "story" ? [CRITERIA_FIELD] : [];
  const shown = (detail.custom_fields ?? []).filter((f) => f.visible && !elsewhere.includes(f.key)).length;
  const workTypes = useWorkTypes();
  useFieldRemedy();
  // Stessa chiave di PeopleRoles: la richiesta è una sola; serve solo il conteggio nel titolo.
  const rolesQ = useQuery({ queryKey: roleKeys.of(key), queryFn: () => rolesApi.roles(key) });
  const holders = new Set(
    (rolesQ.data?.roles ?? []).flatMap((s) => s.holders.map((h) => h.member_id ?? h.group_id ?? h.name)),
  ).size;
  // Senza ruoli da mostrare né da assegnare la sezione non compare (storie, task ed epic hanno l'assegnatario in «Lavoro»).
  const r = rolesQ.data;
  const hasPeople =
    !r ||
    el.type === "business_request" ||
    r.others.length > 0 ||
    r.roles.some((x) => x.can_edit || x.required || x.holders.length > 0);
  const app = el.type === "application";
  const count = (n: number) => <span className="font-mono text-[11.5px] text-muted tabular">{n || ""}</span>;
  // Story, task e bug: chi ci lavora e in quale sprint è la prima cosa che si guarda e si cambia, quindi sta in cima.
  const workFirst = workTypes.isWork(el.type);
  return (
    <>
      {app && (
        <Suspense fallback={null}>
          <ApplicationNow detail={detail} onTab={onTab} />
        </Suspense>
      )}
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
        shown > 0 && (
          <SideSection
            title={t("work.elementpage.fields")}
            open={!narrow || el.type !== "project"}
            aside={<span className="font-mono text-[11.5px] text-muted tabular">{shown || ""}</span>}
          >
            <CustomFields detail={detail} compact={8} omit={elsewhere} />
          </SideSection>
        )
      )}
      {/* Persone e ruoli con l'editor (PeopleRoles.tsx): aperta anche sul telefono se manca un ruolo obbligatorio. */}
      {/* Nell'applicazione persone e documenti stanno nella scheda: qui non si ripetono. */}
      {hasPeople && !app && (
        <SideSection
          title={t("work.elementpage.peopleRoles")}
          open={el.type === "project" && holders > 0}
          aside={count(holders)}
        >
          <PeopleRoles detail={detail} />
        </SideSection>
      )}
      <SideSection title={t("work.elementpage.dates")} open={false}>
        <dl className="m-0 grid grid-cols-[minmax(84px,38%)_minmax(0,1fr)] text-[13px]">
          {(
            [
              [t("work.elementpage.created"), ago(el.created_at), el.created_at],
              [t("work.elementpage.updated"), ago(el.updated_at), el.updated_at],
              // Le date pianificate le scrive il piano: qui si leggono, e solo se ci sono.
              ...(el.start_at
                ? [[t("work.elementpage.plannedStart"), date(el.start_at), null] as [string, string, null]]
                : []),
              ...(el.due_at
                ? [[t("work.elementpage.plannedEnd"), date(el.due_at), null] as [string, string, null]]
                : []),
              ...(el.resolved_at
                ? [[t("work.elementpage.closed"), date(el.resolved_at), el.resolved_at] as [string, string, string]]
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
        <SideSection title={t("confidentiality.title")} open={false}>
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
            ? { deliverable: "documents", ...(testingOn ? { requirement: "tracciabilita" as TabKey } : {}) }
            : undefined
        }
      />
      {/* Codice: i commit che citano la chiave dell'elemento (compare solo se ce ne sono). */}
      <Suspense fallback={null}>
        <CodeSection refKey={key} open={false} done={el.state_category === "done"} />
      </Suspense>
      {/* Work management: epic dei team e avanzamento, assegnatario, sprint, ore (WorkSections.tsx). */}
      {moduleOn(access, "work") && <WorkSidebar detail={detail} narrow={narrow} part={workFirst ? "ore" : undefined} />}
      {/* Le etichette di una richiesta (quelle del lavoro stanno nella sezione «Lavoro»). */}
      {el.type === "business_request" && <LabelsSide detail={detail} Section={SideSection} />}
      {el.type !== "project" && !app && moduleOn(access, "knowledge") && <LinkedDocuments refKey={key} open={false} />}
      <ElementSharing refKey={key} Section={SideSection} />
      <Watchers refKey={key} />
      {/* Wiki personale: «aggiungi alla wiki», anche senza AI. */}
      <SideSection title={t("ai.wiki.sideTitle")} open={false}>
        <Suspense fallback={null}>
          <WikiAdd element={key} />
        </Suspense>
      </SideSection>
      {/* Elementi di catalogo senza storia: si eliminano. */}
      {DELETABLE_TYPES.includes(el.type) && (
        <Suspense fallback={null}>
          <DeleteItem refKey={key} />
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
  if (states.size === 1) return t("work.elementpage.linksAll", { state: [...states][0] });
  const closed = list.filter((x) => x.state_category === "done" || x.state_category === "cancelled").length;
  return t("work.elementpage.linksSplit", { closed, open: list.length - closed });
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
            {all ? t("work.elementpage.linksHide") : t("work.elementpage.linksShow")}
          </button>
          {tab && onTab && (
            <button type="button" className="text-accent underline" onClick={() => onTab(tab)}>
              {t("work.elementpage.linksTab")}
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
  const hidden = l?.hidden ?? 0;
  if (l && n === 0 && hidden === 0 && !canAdd) return null;
  return (
    <SideSection
      title={t("work.elementpage.links")}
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
          {everything ? t("work.elementpage.linksTopHide") : t("work.elementpage.linksTopShow", { count: n })}
        </button>
      )}
      {!folded && l?.parent && (
        <div className="flex flex-col gap-1">
          <span className="label text-muted">{t("work.elementpage.parent")}</span>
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
            note={list[0].type === "deliverable" && tabs ? t("work.elementpage.linksDocsNote") : undefined}
            onTab={onTab}
          />
        ))}
      {!folded && l && l.relations.length > 0 && (
        <LinkGroup
          label={t("work.elementpage.relations")}
          list={l.relations}
          tab={tabs?.[l.relations[0].type]}
          onTab={onTab}
          refKey={refKey}
        />
      )}
      {hidden > 0 && (
        <p className="m-0 text-[12.5px] text-muted">{t("work.elementpage.linksHidden", { count: hidden })}</p>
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
          {t("links.add")}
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
  const add = useSingleSubmission({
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
        {t("links.type")}
        <Select
          aria-label={t("links.type")}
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
        <span>{t("links.target")}</span>
        <EntitySelect
          kind="element"
          aria-label={t("links.target")}
          placeholder={t("links.targetPlaceholder")}
          types={chosen.target_type ? [chosen.target_type] : undefined}
          filter={(o) => !o.label.startsWith(`${refKey} `) && o.value !== refKey}
          value={target}
          onChange={setTarget}
        />
      </div>
      <ErrorNote error={add.error} />
      <div className="flex gap-2">
        <button type="submit" className="btn btn-primary min-h-[44px] sm:min-h-0" disabled={!target || add.isPending}>
          {t("links.submit")}
        </button>
        <button type="button" className="btn min-h-[44px] sm:min-h-0" onClick={onDone}>
          {t("links.cancel")}
        </button>
      </div>
    </form>
  );
}

function LinkRow({ l, refKey }: { l: LinkedElement; refKey?: string }) {
  const t = useT();
  const closed = l.state_category === "done" || l.state_category === "cancelled";
  const refresh = useRefreshLinks(refKey ?? "");
  const remove = useSingleSubmission({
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
        {manage ? ` · ${t(`links.manage.${manage}` as Key)}` : ""}
        {l.no_access ? ` · ${t("reads.link.noAccess")}` : ""}
      </span>
    </>
  );
  // Un collegato che si vede solo in breve (lettura per modulo) non è un collegamento: non si aprirebbe.
  const row = l.no_access ? (
    <div
      className="flex min-w-0 flex-col py-0.5 text-[13px] text-fg"
      aria-label={t("reads.link.noAccessAria", { key: l.key })}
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
        aria-label={t("links.removeAria", { key: l.key })}
        disabled={remove.isPending}
        onClick={() => remove.mutate()}
      >
        {t("links.remove")}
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
      title={t("work.elementpage.watchers")}
      open={false}
      aside={<span className="font-mono text-[11.5px] text-muted tabular">{followers || ""}</span>}
    >
      <p className="m-0 text-[12.5px] text-muted">
        {t("work.elementpage.followers", { count: followers })}{" "}
        {following
          ? auto
            ? t("work.elementpage.followingAuto")
            : t("work.elementpage.following")
          : t("work.elementpage.notFollowing")}
      </p>
      <button
        type="button"
        className="btn self-start px-2 py-0.5 text-[12.5px]"
        aria-pressed={following}
        disabled={set.isPending}
        onClick={() => set.mutate(!following)}
      >
        {following ? t("settings.collab.doNotFollow") : t("settings.collab.segui")}
      </button>
      <ErrorNote error={set.error} />
      <FollowersList refKey={refKey} />
    </SideSection>
  );
}
