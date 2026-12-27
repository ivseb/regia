// Moduli accendibili per tenant e profilo di menu del revisore. Le chiavi coincidono con internal/api/modules.go. Un modulo spento sparisce da
// barra laterale, ⌘K e pagine; i suoi dati restano e le sue API rispondono 404.
import { call, type Me } from "./api";

export type ModuleKey =
  | "discovery"
  | "demand"
  | "projects"
  | "work"
  | "timesheet"
  | "knowledge"
  | "devsecops"
  | "grc"
  | "architecture"
  | "continuity"
  | "testing";

export type ModuleInfo = {
  key: ModuleKey;
  name: string;
  description: string;
  effect: string;
  enabled: boolean;
  updated_at: string | null;
  updated_by: string | null;
};

export const modulesApi = {
  list: () => call<{ items: ModuleInfo[] }>("GET", "/tenant/modules"),
  save: (modules: Partial<Record<ModuleKey, boolean>>) =>
    call<{ items: ModuleInfo[] }>("PUT", "/tenant/modules", { modules }),
};

/** Percorsi (e sottopercorsi) che appartengono a ciascun modulo. */
const MODULE_PATHS: Record<ModuleKey, string[]> = {
  demand: [
    "/requests",
    "/dashboard",
    "/roadmap",
    "/ranking",
    "/control-room",
    "/campaigns",
    "/governance",
    "/assessments",
    "/requirements",
    "/finance",
    "/budget",
    "/portal",
    "/settings/progress",
    "/settings/assessments",
    "/settings/requirements",
    "/settings/portal",
    "/settings/involve",
    "/settings/waivers",
    "/lists/impacts",
    "/settings/actions/question",
  ],
  projects: [
    "/projects",
    "/settings/projects",
    "/settings/project",
    "/settings/document-plan",
    "/settings/plan-templates",
  ],
  // Team, assenze e capacità servono a board e piani: restano anche a timesheet spento.
  work: ["/delivery", "/time/team"],
  timesheet: ["/time"],
  knowledge: ["/documents", "/lists/documents"],
  devsecops: [
    "/devsecops",
    "/my-applications",
    "/releases",
    "/change",
    "/settings/devsecops",
    "/settings/links",
    "/settings/gate",
    "/settings/vulnerabilities",
    "/settings/integrations",
    "/settings/actions/sla",
    "/settings/suppliers",
    "/settings/change",
    "/security/test",
    "/settings/security-tests",
  ],
  grc: [
    "/compliance",
    "/audit-space",
    "/privacy",
    "/risks",
    "/crisis",
    "/lists/risks",
    "/lists/incidents",
    "/lists/controls",
    "/settings/actions/regulation",
  ],
  architecture: ["/architecture", "/external-services", "/lists/applications", "/lists/assets"],
  // Continuità operativa: sta dentro Architettura, quindi vince il percorso più specifico.
  continuity: ["/architecture/continuity", "/settings/continuity"],
  // Gestione dei test: piano, cicli, esecuzione e configurazione.
  discovery: ["/discovery", "/settings/discovery"],
  testing: ["/test", "/settings/test"],
};

/**
 * Pagine che servono a più moduli: restano finché almeno uno è acceso (come sharedPrefixes in
 * internal/api/shared/modules.go). Le approvazioni invece sono di tutti e non hanno un modulo.
 */
const SHARED_PATHS: [string, ModuleKey[]][] = [
  ["/assessments", ["demand", "projects"]],
  ["/settings/assessments", ["demand", "projects"]],
  ["/requirements", ["demand", "projects"]],
  ["/settings/requirements", ["demand", "projects"]],
  ["/finance", ["demand", "projects"]],
  ["/budget", ["demand", "projects"]],
  ["/settings/progress", ["demand", "projects"]],
  ["/governance", ["demand", "projects", "devsecops", "grc"]],
  ["/settings/suppliers", ["devsecops", "projects"]],
  // Le classi di deroga valgono per i requisiti (richieste, progetti) e per vulnerabilità e piani di rimedio.
  ["/settings/waivers", ["demand", "projects", "devsecops"]],
  ["/external-services", ["architecture", "devsecops"]],
  // Lo strumento dei test serve ai rilasci e alla gestione dei test, che si accendono da soli.
  ["/settings/integrations/alm", ["devsecops", "testing"]],
];

const under = (path: string, base: string) => path === base || path.startsWith(base + "/");

/** Modulo a cui appartiene la pagina (undefined = pagina della piattaforma); vince il percorso più lungo. */
export function moduleOfPath(path: string): ModuleKey | undefined {
  let best: ModuleKey | undefined;
  let len = -1;
  for (const [key, bases] of Object.entries(MODULE_PATHS) as [ModuleKey, string[]][]) {
    for (const b of bases) {
      if (under(path, b) && b.length > len) {
        best = key;
        len = b.length;
      }
    }
  }
  return best;
}

/** Tipi di elemento che appartengono a un modulo (la ricerca ⌘K non cerca nei moduli spenti). */
export const MODULE_TYPES: Record<ModuleKey, string[]> = {
  demand: ["business_request", "impact"],
  projects: [
    "program",
    "project",
    "work_package",
    "plan_activity",
    "milestone",
    "deliverable",
    "change_request",
    "progress_claim",
  ],
  work: ["epic", "story", "task", "bug", "sprint"],
  timesheet: [],
  knowledge: ["page"],
  devsecops: ["change", "change_model", "security_test"],
  grc: ["risk", "incident", "ict_provider", "control", "evidence"],
  architecture: ["application", "logical_asset", "capability"],
  continuity: ["bia", "resilience_test"],
  discovery: [],
  testing: ["test_case"],
};

/** Tipi che servono a più moduli: restano finché almeno uno è acceso. */
const SHARED_TYPES: Record<string, ModuleKey[]> = {
  review: ["demand", "projects"],
  requirement: ["demand", "projects"],
  exception: ["demand", "projects"],
};

/** Il modulo di un tipo di elemento; per quelli che servono a più moduli è il primo, quello del menu. */
export function moduleOfType(typeKey: string): ModuleKey | undefined {
  return (
    SHARED_TYPES[typeKey]?.[0] ??
    (Object.keys(MODULE_TYPES) as ModuleKey[]).find((k) => MODULE_TYPES[k].includes(typeKey))
  );
}

/** Il tipo di elemento si può usare: il suo modulo, se ne ha uno, è acceso. */
export function typeOn(me: Me | undefined | null, typeKey: string): boolean {
  const shared = SHARED_TYPES[typeKey];
  if (shared) return shared.some((k) => moduleOn(me, k));
  const own = moduleOfType(typeKey);
  return !own || moduleOn(me, own);
}

/** Iter di approvazione senza un tipo di elemento: i moduli che li usano (gli altri seguono il loro tipo, typeOn). */
const APPROVAL_MODULES: Record<string, ModuleKey[]> = {
  budget: ["demand", "projects"],
  budget_transfer: ["demand", "projects"],
  exception: ["demand", "projects"],
  risk_acceptance: ["grc"],
  vuln_exception: ["devsecops"],
  gate_override: ["devsecops"],
  test_acceptance: ["testing"],
};

/** L'iter decide qualcosa: è acceso il modulo del suo tipo, o almeno uno di quelli che usano la sua area. */
export function approvalOn(me: Me | undefined | null, p: { type?: string; area?: string }): boolean {
  if (p.type && !typeOn(me, p.type)) return false;
  const keys = p.area ? APPROVAL_MODULES[p.area] : undefined;
  return !keys || anyModuleOn(me, keys);
}

/** Il profilo dedicato richiede sia la lettura CVE sia il modulo operativo. */
export function cveOnly(me: Me | undefined | null): boolean {
  return me?.active_tenant?.cve_only === true && me.active_tenant.modules?.devsecops !== false;
}

export function moduleOn(me: Me | undefined | null, key: ModuleKey): boolean {
  if (cveOnly(me) && key !== "devsecops") return false;
  return me?.active_tenant?.modules?.[key] !== false;
}

/** Almeno uno dei moduli è acceso. */
export function anyModuleOn(me: Me | undefined | null, keys: ModuleKey[]): boolean {
  return keys.some((k) => moduleOn(me, k));
}

/**
 * L'organizzazione lavora «da azienda»: demand o GRC accesi. Senza nessuno dei due (una persona
 * sola, un home lab) il pannello DevSecOps nasconde approvazioni, change e asset logici
 * (pilota home lab, difetto 6).
 */
export function enterpriseOn(me: Me | undefined | null): boolean {
  return moduleOn(me, "demand") || moduleOn(me, "grc");
}

export const cveChoices = ["inventory", "releases", "changes", "cab", "security_tests", "operations"] as const;
export type CVEFeature = (typeof cveChoices)[number];
export function featureOn(me: Me | undefined | null, feature: CVEFeature): boolean {
  if (!moduleOn(me, "devsecops")) return false;
  if (!cveOnly(me)) return true;
  return (me?.active_tenant?.cve_features ?? ["inventory"]).includes(feature);
}

/** La pagina è raggiungibile: il suo modulo, se c'è, è acceso. */
export function pathOn(me: Me | undefined | null, path: string): boolean {
  if (cveOnly(me)) {
    const base = path.split(/[?#]/)[0];
    const choices: [CVEFeature, string[]][] = [
      ["cab", ["/change/cab"]],
      ["changes", ["/change", "/settings/change"]],
      ["inventory", ["/devsecops/environments", "/devsecops/applications", "/devsecops/map"]],
      ["releases", ["/releases", "/devsecops/gate", "/settings/gate"]],
      ["security_tests", ["/security/test", "/settings/security-tests"]],
    ];
    for (const [feature, roots] of choices) {
      if (roots.some((root) => under(base, root))) return featureOn(me, feature);
    }
    return [
      "/devsecops/vulnerabilities",
      // Chi chiede una correzione deve poter vedere se è stata fatta, chi la riceve deve poter rispondere.
      "/devsecops/actions",
      "/my-applications",
      "/settings/links",
      "/settings/vulnerabilities",
      "/profile",
      "/notifications",
      "/e",
    ].some((prefix) => under(base, prefix));
  }
  const m = moduleOfPath(path);
  if (!m || moduleOn(me, m)) return true;
  return SHARED_PATHS.some(([base, keys]) => under(path, base) && keys.some((k) => moduleOn(me, k)));
}

/**
 * Pagina in cui restare dopo il cambio di organizzazione: la stessa se il suo modulo è acceso
 * anche nella nuova e non riguarda un elemento preciso (le chiavi, come WEB-12, sono dell'altra
 * organizzazione); altrimenti la pagina iniziale, che porta alla prima pagina valida.
 */
export function pathAfterSwitch(me: Me | undefined | null, path: string): string {
  if (!pathOn(me, path)) return "/";
  if (path.startsWith("/e/") || /\/[A-Za-z][A-Za-z0-9]*-\d+(\/|$)/.test(path)) return "/";
  return path;
}

/** Pagine del profilo di menu del revisore: i moduli di controllo, in sola lettura. */
const AUDITOR_PATHS = [
  // Richieste, Portafoglio, Progetti e Finanza: il revisore legge tutto, in sola lettura (Voltaria).
  "/requests",
  "/control-room",
  "/projects",
  "/finance",
  "/budget",
  "/governance",
  "/compliance",
  "/audit-space",
  "/risks",
  "/crisis",
  "/devsecops",
  "/releases",
  "/architecture",
  "/external-services",
  "/documents",
  "/lists",
  "/settings/audit",
  "/notifications",
  "/profile",
];

export function isAuditorProfile(me: Me | undefined | null): boolean {
  return me?.active_tenant?.menu_profile === "auditor";
}

/** Il profilo di menu dell'utente mostra la pagina? (Il menu normale mostra tutto.) */
export function pathInProfile(me: Me | undefined | null, path: string): boolean {
  const tenant = me?.active_tenant;
  const admin = tenant?.permissions?.some((p) => p === "*" || p === "tenant.admin");
  if (admin) return true;
  if (!isAuditorProfile(me)) return true;
  return AUDITOR_PATHS.some((b) => under(path, b));
}

/** Pagina visibile nel menu e nella palette: modulo acceso e profilo di menu. */
export function pathVisible(me: Me | undefined | null, path: string): boolean {
  return pathOn(me, path) && pathInProfile(me, path);
}
