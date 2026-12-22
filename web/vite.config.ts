import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// Confini di caricamento per area. Le pagine senza un gruppo restano automatiche.
const areas: [string, RegExp][] = [
  ["budget", /pages\/(budget\/(?!SummaryBudget\.)|finance\/Finance\.)|components\/finance-ui\./],
  ["portfolio", /pages\/(cab\/|committees\/Governance\.|governance\/Dashboard\.)/],
  ["plan", /pages\/(projects\/Plan\.|programs\/Roadmap\.|devsecops\/PlannedRelease\.)|components\/timeline\./],
  ["delivery", /pages\/work\/(Board|Backlog|MyWork|Timesheet|TimeReport|tempo-ui)/],
  ["changes", /pages\/change\/(?!Certification\.|CrToDecide\.|certificateCompare\.)/],
  ["portal", /pages\/portal\/Portal/],
  ["ea", /pages\/ea\/(?!catalogId\.|Application|Architecture\.|SourceReaders\.)/],
  ["processes", /pages\/(processEditor\/|processes\/Processes\.)/],
  ["forms", /pages\/(questionnaireEditor\/|configEditors\/|elements\/(FieldsConfig|TypesConfig)\.)/],
  ["review", /pages\/(reviews\/|grc\/Requirements)/],
  ["access", /pages\/access\//],
  [
    "devops",
    /pages\/(devsecops\/(?!(Alm|CodeSection|Gate\w+|GitHub\w*|GitLab|Gitea|PlannedRelease|Release|ReleaseChanges|ReleaseGate|ReleaseSettings|Releases|RepositoryRoleField|ServiceNow|ServicePipelines|Sonar|TagSchemes|WaiverClasses|gateConfigModel|pipelineExample|releaseGateChecks|releaseNotes)\.)|posture\/|risk\/Dora\.)/,
  ],
  ["pipelines", /pages\/(adherence\/Pipeline|devsecops\/GateConfig\.|vulnerabilities\/VulnerabilityConfig\.)/],
  ["vulnerability", /pages\/vulnerabilities\/Vulnerabilities\./],
  ["security", /pages\/risk\/IncidentCrisis\./],
  [
    "risks",
    /pages\/(risk\/Risk|riskConfig\/RiskConfig\.|grc\/(Compliance|Control)|governance\/ControlRoom|privacy\/Privacy)/,
  ],
  ["testing", /pages\/test\//],
  ["knowledge", /pages\/knowledge\/(Knowledge|Wiki)/],
  [
    "administration",
    /pages\/(admin\/(Admin|Organizations\.)|audit\/AuditLog\.|configuration\/ModulesConfig\.|work\/TeamsPage\.)/,
  ],
  ["settings", /pages\/configuration\/(Config|CriticalityConfig|ProgressConfig)/],
  ["ai", /pages\/ai\/(Ai|GrcAssistant|CardAssistant)/],
];

// Il gruppo «shared» raccoglie ciò che tre o più pezzi importano fra ossatura, client del server, funzioni
// generiche e componenti comuni. I componenti nati dentro un'area ne restano fuori, per non portare l'area
// nel pezzo comune; i modelli senza interfaccia di un'area vi entrano, per non trascinare le sue pagine.
const areaParts =
  "HistoryPages|MonthCalendar|Pages|Blocks|BulkBar|Collapsible|NotFound|OwnersUi|ProblemActions|Remedy|Scope|WaitingProposals|WhoCanDoIt|adminUi|finance-ui|portfolio-ui|riskUi|timeline|work-ui";
const areaModels =
  "impersonate|assistantScope|auditLabels|brief|ownersModel|continuityModel|pipelineExample|releaseGateChecks|releaseNotes|catalogId|readyActionsModel|visita|kb[A-Z]\\w+|driverFacts|portalProject|versions|launch|setupSteps|useEnterTenant|suppliersModel|homeTools|landing|vuln[A-Z]\\w+|boardKey|durations";
const shared = new RegExp(
  `src/([^/]+|api/[^/]+|lib/(?!(block|dates|useDebounced)\\.)[^/]+|components/(?!(${areaParts})\\.)[^/]+|pages/[^/]+/(${areaModels}))\\.tsx?$`,
);

// La build finisce dentro il pacchetto Go che la include nel binario (go:embed).
// In sviluppo le chiamate /api vanno al backend locale.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    outDir: "../internal/webui/dist/app",
    emptyOutDir: true,
    sourcemap: false,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            {
              name: "runtime",
              test: /node_modules\/(?:react|react-dom|scheduler|@tanstack\/(?:react-query|query-core))\//,
              priority: 30,
            },
            { name: "bootstrap", tags: ["$initial"], priority: 20 },
            { name: "controls", test: /src\/components\/(select|brand|CopyBox)\.tsx$/, priority: 12 },
            { name: "login", test: /src\/pages\/auth\/Login\.tsx$/, priority: 10 },
            { name: "mfa", test: /src\/pages\/auth\/MfaLogin\.tsx$/, priority: 10 },
            // Le priorità separano le dipendenze della shell e delle pagine più
            // visitate prima di raggruppare il resto per area.
            { name: "app", test: /src\/app\.tsx$/, priority: 9 },
            { name: "shared", test: shared, minShareCount: 3, priority: 8 },
            { name: "home", test: /pages\/todo\/(DaFare|Notifications|Inbox|TodoBanner)/, priority: 8 },
            {
              name: "lists",
              test: /\/(views\/|pages\/(demand\/Requests\.|elements\/Lists)|components\/BulkBar\.)/,
              priority: 8,
            },
            // Senza questi due gruppi basta importare un controllo per trascinare
            // la scheda completa, il budget e il portafoglio nel portale o nelle mappe.
            {
              name: "process-ui",
              test: /\/(ConditionBuilder|UltimeModifiche|adminUi|ResponsabiliUi|DecisionPath|portafoglio-ui|timeline|ConfirmStep|ProblemActions|StatusReports|ProjectBaseline|Fascia|Benefici|BudgetChiDecide|BudgetSource)\.tsx$/,
              priority: 7,
            },
            {
              name: "details",
              test: /\/(fields|ElementSections|Passaggi|Collaboration|LavoroInVista|Evaluation|Proposal)\.tsx$/,
              priority: 7,
            },
            { name: "element", test: /src\/pages\/elements\/ElementPage\.tsx$/, priority: 6 },
            ...areas.map(([name, test]) => ({ name, test })),
          ],
        },
      },
    },
    // I caratteri restano file: dentro il CSS (data:) la politica di sicurezza della pagina li blocca.
    assetsInlineLimit: (file) => (file.endsWith(".woff2") ? false : undefined),
  },
  server: {
    proxy: { "/api": "http://127.0.0.1:8080" },
  },
});
