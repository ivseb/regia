import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// Confini di caricamento per area. Le pagine senza un gruppo restano automatiche.
const areas: [string, RegExp][] = [
  ["budget", /pages\/(budget\/|Budget|Finance|finance-ui)/],
  ["portfolio", /pages\/(cab\/|Cabina|Governance|Dashboard|portafoglio|campagne\/)/],
  ["plan", /pages\/(Plan|Roadmap|timeline)/],
  ["projects", /pages\/progetti\//],
  ["delivery", /pages\/(Board|Backlog|MyWork|Timesheet|TimeReport|tempo-ui)/],
  ["changes", /pages\/(Change|Rilasci|Rilascio|Certificazione|change\/|rilasci\/)/],
  ["portal", /pages\/Portal/],
  ["suppliers", /pages\/fornitori\//],
  ["ea", /pages\/ea\//],
  ["continuity", /pages\/continuita\//],
  ["processes", /pages\/(Processes|processEditor\/|chiApprova\/|AvvisiOrg|MappaProcessi)/],
  ["forms", /pages\/(questionnaireEditor\/|configEditors\/|FieldsConfig|TypesConfig)/],
  ["review", /pages\/(Review|Requirements|DecisioniGate)/],
  ["access", /pages\/access\//],
  ["devops", /pages\/(devsecops\/|Devsecops|SonarQuality|Dora|ServiceNowRecords)/],
  ["pipelines", /pages\/(Pipeline|GateConfig|VulnerabilityConfig)/],
  ["vulnerability", /pages\/(vulnerabilita\/|Vulnerabilities)/],
  ["security", /pages\/(sicurezza\/|IncidentCrisis)/],
  ["risks", /pages\/(Risk|Compliance|Control|Privacy)/],
  ["testing", /pages\/test\//],
  ["knowledge", /pages\/(Knowledge|Wiki)/],
  ["administration", /pages\/(Admin|AuditLog|Organizations|TeamsPage|ModulesConfig|QuattroOcchi)/],
  ["settings", /pages\/(Config|Avvio|Calendari|Automazioni|Prova|CriticalityConfig|ProgressConfig)/],
  ["ai", /pages\/(Ai|Assistente|GrcAssistant|CardAssistant)/],
];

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
            { name: "controls", test: /src\/(select|brand|CopyBox)\.tsx$/, priority: 12 },
            { name: "login", test: /src\/pages\/Login\.tsx$/, priority: 10 },
            { name: "mfa", test: /src\/pages\/MfaLogin\.tsx$/, priority: 10 },
            // Le priorità separano le dipendenze della shell e delle pagine più
            // visitate prima di raggruppare il resto per area.
            { name: "app", test: /src\/app\.tsx$/, priority: 9 },
            { name: "shared", test: /src\/[^/]+\.tsx?$/, minShareCount: 3, priority: 8 },
            { name: "home", test: /pages\/(DaFare|Notifications|ApprovazioniFerme|Inbox|TodoBanner)/, priority: 8 },
            { name: "lists", test: /\/(views\/|pages\/(Requests|Lists|BulkBar))/, priority: 8 },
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
            { name: "element", test: /src\/pages\/ElementPage\.tsx$/, priority: 6 },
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
