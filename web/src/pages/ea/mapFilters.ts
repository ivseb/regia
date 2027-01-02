// I filtri delle due mappe: chi si vede, quali team ha senso offrire e che cosa togliere per mostrare ciò che si
// cerca. Solo funzioni pure, provate in test/mapFilters.test.ts.
import type { Graph, GraphNode } from "../../api/eaApi";

export const CRIT_RANK: Record<string, number> = { low: 1, medium: 2, high: 3, critical: 4 };

export type NetworkFilters = { types: ReadonlySet<string>; team: string; minCrit: number; doraOnly: boolean };

const inTeam = (n: GraphNode, team: string) => !team || n.team_id === team;
const critical = (n: GraphNode, min: number) => (CRIT_RANK[n.criticality ?? ""] ?? 0) >= min;

/** Team, criticità e funzione critica parlano solo delle applicazioni: gli altri nodi dipendono dal loro tipo. */
export const isShown = (n: GraphNode, f: NetworkFilters) =>
  f.types.has(n.type) &&
  (n.type !== "application" || (inTeam(n, f.team) && critical(n, f.minCrit) && (!f.doraOnly || !!n.dora)));

/** I filtri con cui il nodo cercato si vede: si tolgono solo quelli che lo nascondono. */
export function showing(n: GraphNode, f: NetworkFilters): NetworkFilters {
  const types = f.types.has(n.type) ? f.types : new Set([...f.types, n.type]);
  if (n.type !== "application") return { ...f, types };
  return {
    types,
    team: inTeam(n, f.team) ? f.team : "",
    minCrit: critical(n, f.minCrit) ? f.minCrit : 0,
    doraOnly: f.doraOnly && !!n.dora,
  };
}

/** I team che hanno almeno un'applicazione sulla mappa: gli altri darebbero un foglio bianco. */
export function teamsOnMap(graph: Pick<Graph, "nodes" | "teams">, counts: (n: GraphNode) => boolean = () => true) {
  const used = new Set(graph.nodes.filter((n) => n.type === "application" && counts(n)).map((n) => n.team_id));
  return graph.teams.filter((t) => used.has(t.key));
}

/** Il nodo con quel nome, quella chiave o quel codice; altrimenti il primo che contiene il testo nel nome. */
export function findNode(nodes: readonly GraphNode[], text: string): GraphNode | undefined {
  const q = text.trim().toLowerCase();
  if (!q) return undefined;
  return (
    nodes.find((x) => [x.name, x.key, x.code ?? ""].some((v) => v.toLowerCase() === q)) ??
    nodes.find((x) => x.name.toLowerCase().includes(q))
  );
}
