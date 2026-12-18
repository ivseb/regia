// Moduli accendibili per tenant e profilo di menu del revisore (replica/usabilita.md, sezione 6
// punto 5). Le chiavi coincidono con internal/api/modules.go. Un modulo spento sparisce da
// barra laterale, ⌘K e pagine; i suoi dati restano e le sue API rispondono 404.
import { call, type Me } from "./api";

export type ModuleKey =
  | "discovery"
  | "demand"
  | "projects"
  | "work"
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
    "/richieste",
    "/cruscotto",
    "/roadmap",
    "/graduatoria",
    "/cabina",
    "/campagne",
    "/governance",
    "/approvazioni",
    "/valutazioni",
    "/requisiti",
    "/finanza",
    "/budget",
    "/portale",
    "/configurazione/avanzamento",
    "/configurazione/valutazioni",
    "/configurazione/requisiti",
    "/elenco/impatti",
    "/configurazione/azioni/domanda",
  ],
  projects: ["/progetti", "/configurazione/progetti", "/configurazione/progetto"],
  work: ["/delivery", "/tempo"],
  knowledge: ["/documenti", "/elenco/documenti"],
  devsecops: [
    "/devsecops",
    "/rilasci",
    "/change",
    "/configurazione/devsecops",
    "/configurazione/collegamenti",
    "/configurazione/gate",
    "/configurazione/vulnerabilita",
    "/configurazione/integrazioni",
    "/configurazione/azioni/sla",
    "/configurazione/fornitori",
    "/configurazione/change",
    "/sicurezza/test",
    "/configurazione/sicurezza-test",
  ],
  grc: [
    "/conformita",
    "/audit-spazio",
    "/privacy",
    "/rischi",
    "/crisi",
    "/elenco/rischi",
    "/elenco/incidenti",
    "/elenco/controlli",
    "/configurazione/azioni/norma",
  ],
  architecture: ["/architettura", "/elenco/applicazioni", "/elenco/asset"],
  // Continuità operativa: sta dentro Architettura, quindi vince il percorso più specifico.
  continuity: ["/architettura/continuita", "/configurazione/continuita"],
  // Gestione dei test: piano, cicli, esecuzione e configurazione.
  discovery: ["/discovery"],
  testing: ["/test", "/configurazione/test"],
};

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
  projects: ["program", "project", "work_package", "plan_activity", "milestone", "deliverable", "change_request"],
  work: ["epic", "story", "task", "bug"],
  knowledge: ["page"],
  devsecops: ["change", "security_test"],
  grc: ["risk", "incident", "ict_provider", "control", "evidence"],
  architecture: ["application", "logical_asset", "capability"],
  continuity: ["bia", "resilience_test"],
  discovery: [],
  testing: ["test_case"],
};

/** Il profilo dedicato richiede sia la lettura CVE sia il modulo operativo. */
export function cveOnly(me: Me | undefined | null): boolean {
  return me?.active_tenant?.cve_only === true && me.active_tenant.modules?.devsecops !== false;
}

export function moduleOn(me: Me | undefined | null, key: ModuleKey): boolean {
  if (cveOnly(me) && key !== "devsecops") return false;
  return me?.active_tenant?.modules?.[key] !== false;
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
      ["changes", ["/change", "/configurazione/change"]],
      ["inventory", ["/devsecops/ambienti", "/devsecops/applicazioni"]],
      ["releases", ["/rilasci", "/devsecops/gate", "/configurazione/gate"]],
      ["security_tests", ["/sicurezza/test", "/configurazione/sicurezza-test"]],
    ];
    for (const [feature, roots] of choices) {
      if (roots.some((root) => under(base, root))) return featureOn(me, feature);
    }
    return [
      "/devsecops/vulnerabilita",
      "/configurazione/collegamenti",
      "/configurazione/vulnerabilita",
      "/profilo",
      "/notifiche",
      "/aiuto",
      "/e",
    ].some((prefix) => under(base, prefix));
  }
  const m = moduleOfPath(path);
  return !m || moduleOn(me, m);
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
  // Richieste, Portafoglio, Progetti e Finanza: il revisore legge tutto, in sola lettura (Voltaria, G17).
  "/richieste",
  "/cabina",
  "/progetti",
  "/finanza",
  "/budget",
  "/governance",
  "/conformita",
  "/audit-spazio",
  "/rischi",
  "/crisi",
  "/devsecops",
  "/rilasci",
  "/architettura",
  "/documenti",
  "/elenco",
  "/configurazione/audit",
  "/notifiche",
  "/profilo",
];

export function isAuditorProfile(me: Me | undefined | null): boolean {
  return me?.active_tenant?.menu_profile === "auditor";
}

/** Il profilo di menu dell'utente mostra la pagina? (Il menu normale mostra tutto.) */
export function pathInProfile(me: Me | undefined | null, path: string): boolean {
  const tenant = me?.active_tenant;
  const admin = tenant?.permissions?.some((p) => p === "*" || p === "tenant.admin");
  if (admin) return true;
  const visible = tenant?.navigation_modules;
  const key = moduleOfPath(path.split(/[?#]/)[0]);
  if (key && visible?.length && !cveOnly(me) && !visible.includes(key)) return false;
  if (!isAuditorProfile(me)) return true;
  return AUDITOR_PATHS.some((b) => under(path, b));
}

/** Pagina visibile nel menu e nella palette: modulo acceso e profilo di menu. */
export function pathVisible(me: Me | undefined | null, path: string): boolean {
  return pathOn(me, path) && pathInProfile(me, path);
}
