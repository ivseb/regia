const site = "https://ivseb.github.io/regia/";

// Le pagine specifiche precedono i prefissi generici. Al sito pubblico non inviamo
// chiavi, query o altri dati della pagina aperta nell'organizzazione.
export const manualSections: Record<string, string[]> = {
  continuity: ["/architecture/continuity", "/continuity"],
  architecture: ["/architecture", "/settings/applications", "/my-applications"],
  discovery: ["/discovery", "/settings/discovery"],
  demand: ["/requests", "/portal", "/assessments", "/approvals", "/settings/who-approves"],
  portfolio: ["/control-room", "/governance", "/ranking", "/roadmap", "/campaigns"],
  projects: ["/projects", "/settings/projects", "/settings/project", "/settings/document-plan"],
  finance: ["/budget", "/finance"],
  work: ["/delivery", "/time"],
  testing: ["/test"],
  change: ["/change"],
  devsecops: ["/devsecops", "/releases", "/settings/gate", "/settings/devsecops", "/settings/integrations"],
  grc: ["/compliance", "/audit-space", "/privacy", "/access-reviews"],
  risk: ["/risks", "/crisis"],
  knowledge: ["/documents"],
  ai: ["/settings/ai"],
  platform: ["/settings", "/platform"],
};

export function manualUrl(pathname: string, language: string) {
  const section = Object.entries(manualSections).find(([, routes]) =>
    routes.some((prefix) => pathname === prefix || pathname.startsWith(prefix + "/")),
  )?.[0];
  return site + (language === "en" ? "en/" : "") + "manual/" + (section ? section + "/" : "");
}
