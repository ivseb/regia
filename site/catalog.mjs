import fs from "node:fs";

const read = (lang, name) =>
  JSON.parse(fs.readFileSync(new URL(`../web/src/i18n/${lang}/site/${name}.json`, import.meta.url)));
export const catalogs = Object.fromEntries(
  ["it", "en"].map((lang) => [
    lang,
    {
      t: {
        ...read(lang, "portal"),
        extra: read(lang, "extras"),
        connections: read(lang, "connections"),
        decisions: read(lang, "decisions"),
        adminBook: read(lang, "administration"),
      },
      areas: read(lang, "areas"),
      journeys: read(lang, "journeys"),
    },
  ]),
);

// Ogni percorso collega un caso al capitolo pratico, alle regole, al codice e al contratto HTTP.
export const topics = {
  discovery: [13, "@13", "discovery", "guided-drafts development/discovery", "demand knowledge ai"],
  demand: [
    2,
    "path",
    "demand",
    "approvals assessments confidentiality demand-campaign development/demand development/request-path",
    "discovery portfolio projects",
  ],
  portfolio: [
    3,
    "ranking",
    "portfolio",
    "body-agenda indicators development/portfolio-control-room development/governance",
    "demand finance projects",
  ],
  projects: [
    4,
    "@4",
    "projects",
    "project-funds development/demand-to-project development/projects development/programs development/project-requirements-dossier",
    "portfolio work finance",
  ],
  work: [
    5,
    "board",
    "work",
    "import company-calendar development/board-team development/timesheet-approvals",
    "projects testing devsecops",
  ],
  finance: [
    3,
    "@3",
    "finance",
    "project-funds budget-api development/finance development/fiscal-year",
    "portfolio projects work",
  ],
  testing: [
    7,
    "test-cycle",
    "testmgmt",
    "test-management test-artifacts api-test development/test-management",
    "work devsecops change",
  ],
  devsecops: [
    6,
    "dashboard-dark",
    "devsecops",
    "releases vulnerabilities devsecops pipeline-integration devsecops-api waivers",
    "testing change risk",
  ],
  risk: [
    8,
    "risks",
    "risk",
    "continuity security-posture development/grc development/privacy",
    "architecture grc continuity",
  ],
  grc: [
    8,
    "compliance",
    "grc",
    "regulated-sdlc access-review development/living-controls development/auditor-space development/dpo-view",
    "risk knowledge devsecops",
  ],
  architecture: [
    9,
    "map",
    "architecture",
    "application-sources continuity development/enterprise-architecture",
    "discovery continuity change",
  ],
  knowledge: [
    10,
    "document",
    "knowledge",
    "development/knowledge development/knowledge-blocks development/collaboration",
    "projects grc ai",
  ],
  change: [6, "certification-dark", "change", "change change-calendar change-models releases", "testing devsecops grc"],
  continuity: [9, "#continuity", "continuity", "continuity development/continuity", "architecture risk grc"],
  ai: [1, "assistant", "ai", "ai ai-mcp development/ai", "discovery demand platform"],
  platform: [
    11,
    "@11",
    "admin",
    "first-setup who-does-what admin-ex-officio config-owners four-eyes automations",
    "demand grc ai",
  ],
};
export const roles = {
  cio: "portfolio finance projects",
  pmo: "demand portfolio projects",
  demand: "discovery demand portfolio",
  pm: "projects work finance",
  engineering: "work testing devsecops",
  ciso: "architecture devsecops risk",
  compliance: "risk grc continuity",
  audit: "change devsecops grc",
  architect: "architecture continuity projects",
  cfo: "finance portfolio projects",
  admin: "platform demand knowledge",
};
export const scenarios = {
  sdlc: "demand projects work testing devsecops",
  investment: "portfolio finance projects",
  regulated: "platform testing change",
  evidence: "grc devsecops knowledge",
  supply: "architecture devsecops risk",
  modernisation: "architecture continuity projects",
  tools: "work testing devsecops",
  intelligence: "platform ai knowledge",
};
export const adminGroups = [
  "first-setup configuration operations upgrades",
  "corporate-identity organization-chart access-review admin-ex-officio impersonate-user confidentiality",
  "config-owners approvals four-eyes automations ready-actions restore-version",
  "observability notification-log changelog company-calendar benchmark",
];
export const devGroups = [
  "onboarding architecture development schema development/interface development/texts-and-languages",
  "api api-access api-test api-webhook ai-mcp pipeline-integration devsecops-api devsecops-github devsecops-gitlab devsecops-gitea devsecops-sonar devsecops-alm devsecops-servicenow kanidm-integration renovate-integration",
  "development/test security-testing benchmark observability upgrades dependency-licenses",
];
