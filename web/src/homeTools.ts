// Solo percorsi di navigazione. Etichette, disponibilità e moduli vengono dal menu dell'utente.
const choices: Record<string, string[]> = {
  admin: ["/settings", "/settings/people", "/processes"],
  demand_manager: ["/requests", "/control-room", "/dashboard"],
  project_manager: ["/projects", "/control-room", "/roadmap"],
  team: ["/delivery/my-work", "/delivery/board", "/time"],
  decider: ["/requests", "/control-room", "/budget"],
  committee: ["/governance", "/control-room", "/budget"],
  requester: ["/portal", "/requests", "/requests/new"],
  assurance: ["/requests", "/projects", "/documents"],
  finance: ["/finance", "/budget", "/control-room"],
  security: ["/devsecops/vulnerabilities", "/devsecops", "/releases"],
  release: ["/releases", "/change/calendar", "/devsecops"],
  risk: ["/risks", "/deadlines", "/compliance"],
  compliance: ["/compliance", "/deadlines", "/risks"],
  dpo: ["/privacy", "/compliance", "/risks"],
  auditor: ["/audit-space", "/compliance", "/risks"],
  architect: ["/architecture", "/architecture/continuity", "/projects"],
  tester: ["/test", "/delivery/board", "/releases"],
  continuity: ["/architecture/continuity", "/architecture", "/deadlines"],
  incident: ["/risks", "/deadlines", "/architecture/continuity"],
  knowledge: ["/documents", "/projects", "/requests"],
};

export const toolPaths = new Set([
  ...Object.values(choices).flat(),
  "/delivery/backlog",
  "/time/report",
  "/settings/fields",
  "/monitoring",
]);
export const toolLimit = 3;

export function availableTools(paths: unknown, allowed: ReadonlySet<string>): string[] {
  if (!Array.isArray(paths)) return [];
  return [
    ...new Set(paths.filter((p): p is string => typeof p === "string" && allowed.has(p) && toolPaths.has(p))),
  ].slice(0, toolLimit);
}

// Con più incarichi, prima la destinazione principale di ciascuno, poi le alternative.
export function suggestedTools(profiles: string[], allowed: ReadonlySet<string>): string[] {
  const roles = profiles.filter((p) => Object.hasOwn(choices, p));
  return availableTools(
    [0, 1, 2].flatMap((i) => roles.map((p) => choices[p][i])),
    allowed,
  );
}
