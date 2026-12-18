// Solo percorsi di navigazione. Etichette, disponibilità e moduli vengono dal menu dell'utente.
const choices: Record<string, string[]> = {
  admin: ["/configurazione", "/configurazione/persone", "/processi"],
  demand_manager: ["/richieste", "/cabina", "/cruscotto"],
  project_manager: ["/progetti", "/cabina", "/roadmap"],
  team: ["/delivery/mio-lavoro", "/delivery/board", "/tempo"],
  decider: ["/richieste", "/cabina", "/budget"],
  committee: ["/governance", "/cabina", "/budget"],
  requester: ["/portale", "/richieste", "/richieste/nuova"],
  assurance: ["/richieste", "/progetti", "/documenti"],
  finance: ["/finanza", "/budget", "/cabina"],
  security: ["/devsecops/vulnerabilita", "/devsecops", "/rilasci"],
  release: ["/rilasci", "/change/calendario", "/devsecops"],
  risk: ["/rischi", "/scadenze", "/conformita"],
  compliance: ["/conformita", "/scadenze", "/rischi"],
  dpo: ["/privacy", "/conformita", "/rischi"],
  auditor: ["/audit-spazio", "/conformita", "/rischi"],
  architect: ["/architettura", "/architettura/continuita", "/progetti"],
  tester: ["/test", "/delivery/board", "/rilasci"],
  continuity: ["/architettura/continuita", "/architettura", "/scadenze"],
  incident: ["/rischi", "/scadenze", "/architettura/continuita"],
  knowledge: ["/documenti", "/progetti", "/richieste"],
};

export const toolPaths = new Set([
  ...Object.values(choices).flat(),
  "/delivery/backlog",
  "/tempo/report",
  "/configurazione/campi",
  "/monitoraggio",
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
