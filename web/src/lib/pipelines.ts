// Le regole di lettura di «Pipeline»: filtri e gruppi. Per chi si ferma ogni applicazione lo dice il server
// (internal/modules/devsecops/flow), che le manda già in ordine di attesa.
import type { Flow, Line, LineState } from "../api/pipelinesApi";
import type { Ramo } from "../api/panelsApi";
import { matches } from "./posture.ts";
import { searchFlag, searchText } from "../routeSearch.ts";

export const WAITS = ["broken", "review", "fix"] as const;
export type Wait = (typeof WAITS)[number];
export const STATES: readonly LineState[] = [...WAITS, "calm", "silent"];
export type PipelinesSearch = { q?: string; area?: string; wait?: Wait; mine?: true };

export const validatePipelines = (s: Record<string, unknown>): PipelinesSearch => ({
  q: searchText(s.q),
  area: searchText(s.area),
  wait: WAITS.find((w) => w === s.wait),
  mine: searchFlag(s.mine) || undefined,
});
export const pipelinesFiltered = (s: PipelinesSearch): boolean => !!(s.q || s.area || s.wait || s.mine);

const words = (l: Line): string =>
  [
    l.title,
    l.application?.key,
    l.application?.area,
    l.application?.team,
    l.application?.lead,
    ...(l.application?.assets ?? []).map((a) => a.title),
    ...l.broken.map((b) => b.service),
    ...l.waiting.flatMap((w) => [w.service, w.ref, w.title]),
  ].join(" ");

/** Le applicazioni di area e ricerca; che cosa aspettano si sceglie dopo, con i suoi conteggi. */
export const linesWithin = (items: Line[], s: PipelinesSearch): Line[] =>
  items.filter((l) => (!s.area || l.application?.area_id === s.area) && (!s.q || matches(words(l), s.q)));

/** Quante cose aspettano: applicazioni ferme, modifiche da guardare, modifiche da sistemare. */
export const waits = (l: Line, w: Wait): number => (w === "broken" ? Number(l.broken.length > 0) : l[w]);
export const linesWaiting = (items: Line[], w?: Wait): Line[] => (w ? items.filter((l) => waits(l, w) > 0) : items);

export const byState = (items: Line[]): { state: LineState; items: Line[] }[] =>
  STATES.map((state) => ({ state, items: items.filter((l) => l.state === state) })).filter((g) => g.items.length > 0);

export function lineAreas(f: Flow): { id: string; name: string }[] {
  const seen = new Map(
    f.items.flatMap((l) => (l.application?.area_id ? [[l.application.area_id, l.application.area]] : [])),
  );
  return [...seen].map(([id, name]) => ({ id, name })).sort((a, b) => a.name.localeCompare(b.name));
}

export const BRANCH_TURNS = ["broken", "review", "fix", "", "going"] as const;
export type BranchTurn = (typeof BRANCH_TURNS)[number];

/** I rami di un'applicazione divisi per chi deve muoversi, anche se stanno in parti diverse. */
export const byBranchTurn = <T extends Ramo>(branches: T[]): { turn: BranchTurn; items: T[] }[] =>
  BRANCH_TURNS.map((turn) => ({ turn, items: branches.filter((b) => b.turn === turn) })).filter(
    (g) => g.items.length > 0,
  );
