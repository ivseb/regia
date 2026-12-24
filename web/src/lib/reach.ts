// Le regole di lettura della mappa di ciò che si raggiunge da Internet. Priorità e percorsi li calcola il server; qui
// si sceglie che cosa dire e in che ordine.
import type { Priority, ReachApp, ReachBranch, ReachFilter, ReachMap, ReachNode, Why } from "../api/reachApi";
import { searchFlag, searchText } from "../routeSearch.ts";

export const VIEWS = ["missing", "platforms", "protections"] as const;
export type ReachView = (typeof VIEWS)[number];
export type ReachSearch = { view?: ReachView; area?: string; supplier?: string; all?: boolean; platform?: string };

export function validateReach(s: Record<string, unknown>): ReachSearch {
  return {
    view: VIEWS.find((v) => v === s.view),
    area: searchText(s.area),
    supplier: searchText(s.supplier),
    all: searchFlag(s.all),
    platform: searchText(s.platform),
  };
}
export const toReachFilter = (s: ReachSearch): ReachFilter => ({
  area: s.area,
  supplier: s.supplier,
  scope: s.all ? "all" : undefined,
  platform: s.platform,
});
export const reachFiltered = (s: ReachSearch): boolean => !!(s.area || s.supplier || s.all || s.platform);

const ORDER: Priority[] = ["now", "soon", "planned", ""];
export const priorityRank = (p: Priority): number => ORDER.indexOf(p);

/** Al più tre motivi: prima ciò che la rende urgente, poi da dove si raggiunge. */
const WEIGHT: Why[] = [
  "secret",
  "kev",
  "open",
  "reached",
  "shielded",
  "inside",
  "restricted",
  "data",
  "unknown",
  "unreleased",
  "isolated",
  "internal",
  "important",
];
export const reasons = (a: Pick<ReachApp, "why">, max = 3): Why[] =>
  [...a.why].sort((x, y) => WEIGHT.indexOf(x) - WEIGHT.indexOf(y)).slice(0, max);

export const isBranch = (a: ReachApp): a is ReachBranch => "frees" in a;
export const allNodes = (list: ReachNode[]): ReachNode[] => list.flatMap((n) => [n, ...allNodes(n.reached)]);

/** Le applicazioni che si raggiungono passando da questa, tutte. */
export const leadsTo = (a: ReachApp): string[] =>
  isBranch(a) ? allNodes(a.reached).map((n) => n.application.title) : [];

/** Ogni applicazione della mappa, una volta: quella che è anche un ingresso si legge come ingresso. */
export function everyApp(m: ReachMap): ReachApp[] {
  const seen = new Map<string, ReachApp>();
  for (const a of [
    ...m.branches,
    ...m.others,
    ...m.branches.flatMap((b) => allNodes(b.reached)),
    ...m.crossed,
    ...m.healthy,
  ])
    if (!seen.has(a.application.id)) seen.set(a.application.id, a);
  return [...seen.values()];
}

/** I problemi che una protezione può fermare. Uno già usato in attacchi no: chi attacca prova anche ad aggirarla. */
export const stoppable = (a: ReachApp) => a.problems.filter((p) => p.open && !p.shielded && !p.kev);

/** Che cosa dire quando nessun ingresso porta a un problema grave. Se di qualcuna non si sa, non si rassicura. */
export function emptyMessage(m: ReachMap) {
  if (m.branches.length > 0) return null;
  if (m.counts.unknown > 0) return "reach.m.noneUnknown" as const;
  return m.others.length + m.crossed.length + m.healthy.length === 0
    ? ("reach.m.nothing" as const)
    : ("reach.m.none" as const);
}
