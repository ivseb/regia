// Le regole di lettura dell'elenco delle applicazioni: filtri, gruppi e ordine. Zona, urgenza e stato degli ambienti li
// calcola il server (internal/modules/devsecops/posture/fleet.go); qui si sceglie che cosa mostrare e sotto quale titolo.
import type { Fix } from "../api/reachApi";
import type { Fleet, FleetApp, Place } from "../api/fleetApi";
import { matches } from "./posture.ts";
import { searchText } from "../routeSearch.ts";

export const ZONES = ["internet", "reached", "restricted", "unknown", "internal", "development"] as const;
export type Zone = (typeof ZONES)[number];
export const WHENS = ["late", "week", "month", "later", "before", "never", "fine"] as const;
export type When = (typeof WHENS)[number];

export const MAP_GROUPS = ["zone", "area", "asset"] as const;
export type MapGroup = (typeof MAP_GROUPS)[number];
export const LIST_GROUPS = ["when", "fix", "asset"] as const;
export type ListGroup = (typeof LIST_GROUPS)[number];
export const LENSES = ["urgency", "importance"] as const;
export type Lens = (typeof LENSES)[number];
/** Come si legge un'applicazione a colpo d'occhio. */
export const LEVELS = ["now", "soon", "never", "fine"] as const;
export type Level = (typeof LEVELS)[number];

export type FleetSearch = {
  q?: string;
  area?: string;
  env?: string;
  zone?: Zone;
  level?: Level;
  group?: MapGroup | ListGroup;
  lens?: Lens;
};
/** Il valore del filtro «Ambiente» per ciò che non risulta pubblicato. */
export const UNRELEASED = "-";

export function validateFleet(s: Record<string, unknown>): FleetSearch {
  return {
    q: searchText(s.q),
    area: searchText(s.area),
    env: searchText(s.env),
    zone: ZONES.find((z) => z === s.zone),
    level: LEVELS.find((l) => l === s.level),
    group: [...MAP_GROUPS, ...LIST_GROUPS].find((g) => g === s.group),
    lens: LENSES.find((l) => l === s.lens && l !== "urgency"),
  };
}
export const fleetFiltered = (s: FleetSearch): boolean => !!(s.q || s.area || s.env || s.zone || s.level);

export const levelOf = (a: FleetApp): Level =>
  a.when === "never" ? "never" : a.priority === "now" ? "now" : a.priority ? "soon" : "fine";

/** Quanti giorni di calendario mancano, contati dove sta chi guarda: come la data scritta accanto. */
export function daysTo(iso: string, now: string): number {
  const day = (s: string) => {
    const d = new Date(s);
    return Date.UTC(d.getFullYear(), d.getMonth(), d.getDate());
  };
  return Math.round((day(iso) - day(now)) / 86_400_000);
}

/** Di che cosa parla il titolo della mappa: ciò che va corretto subito; se non c'è, ciò che ha comunque una data. */
export function pressing(items: FleetApp[]): { level: "now" | "soon" | ""; apps: FleetApp[] } {
  for (const level of ["now", "soon"] as const) {
    const apps = items.filter((a) => levelOf(a) === level);
    if (apps.length > 0) return { level, apps };
  }
  return { level: "", apps: [] };
}

/** L'applicazione come sta in un solo ambiente: ciò che gira altrove non conta. */
function inside(a: FleetApp, env: string): FleetApp | null {
  if (env === UNRELEASED) return a.development ? a : null;
  const place = a.places.find((p) => p.name === env);
  if (!place) return null;
  const places = [place];
  if (place.grave > 0)
    return { ...a, places, fixes: a.fixes.filter((f) => f.where.length === 0 || f.where.includes(env)) };
  const when: When = place.unchecked === place.services ? "never" : "fine";
  return { ...a, places, fixes: [], priority: "", when, grave: 0, due_at: null };
}

/** Il testo in cui si cerca: nome, area, asset, chi ne risponde e che cosa aggiornare. */
const words = (a: FleetApp): string =>
  [
    a.application.title,
    a.application.key,
    a.application.area,
    a.application.team,
    a.application.lead,
    a.application.supplier,
    ...a.assets.map((x) => x.title),
    ...a.fixes.map((f) => f.package),
  ].join(" ");

/** Le applicazioni dei filtri generali; zona e livello si scelgono dopo, con i loro conteggi. */
export function within(items: FleetApp[], s: FleetSearch): FleetApp[] {
  return items.flatMap((a) => {
    if (s.area && a.application.area_id !== s.area) return [];
    if (s.q && !matches(words(a), s.q)) return [];
    const x = s.env ? inside(a, s.env) : a;
    return x ? [x] : [];
  });
}
export const picked = (items: FleetApp[], s: FleetSearch): FleetApp[] =>
  items.filter((a) => (!s.zone || a.zone === s.zone) && (!s.level || levelOf(a) === s.level));
/** Quante se ne trovano scegliendo un livello, con la zona già scelta. */
export const levelCount = (items: FleetApp[], s: FleetSearch, level: Level): number =>
  picked(items, { zone: s.zone, level }).length;

export function areas(f: Fleet): { id: string; name: string }[] {
  const seen = new Map(
    f.items.filter((a) => a.application.area_id).map((a) => [a.application.area_id, a.application.area]),
  );
  return [...seen].map(([id, name]) => ({ id, name })).sort((a, b) => a.name.localeCompare(b.name));
}

/** Un gruppo di applicazioni. calm: non chiede niente, si mostra solo se lo si apre. */
export type Group = { id: string; name: string; items: FleetApp[]; calm?: boolean; hot?: boolean };

const byDue = (a: FleetApp, b: FleetApp): number => (a.due_at ?? "9").localeCompare(b.due_at ?? "9");

export const byWhen = (items: FleetApp[]): Group[] =>
  WHENS.map((w) => ({
    id: w,
    name: "",
    items: items.filter((a) => a.when === w).sort(byDue),
    calm: w === "fine",
    hot: w === "late" || w === "week",
  })).filter((g) => g.items.length > 0);

/** La stessa correzione su più applicazioni: si chiede una volta a tutte. */
export function byFix(items: FleetApp[]): Group[] {
  const groups = new Map<string, FleetApp[]>();
  for (const a of items)
    for (const p of new Set(a.fixes.filter((f) => f.package).map((f) => f.package)))
      groups.set(p, [...(groups.get(p) ?? []), a]);
  const fixes = [...groups].map(([p, list]) => ({
    id: `fix:${p}`,
    name: p,
    items: [...list].sort(byDue),
    hot: list.some((a) => levelOf(a) === "now"),
  }));
  const urgent = (g: Group) => g.items.filter((a) => levelOf(a) === "now").length;
  fixes.sort((a, b) => urgent(b) - urgent(a) || b.items.length - a.items.length || a.name.localeCompare(b.name));
  const code = items.filter((a) => a.grave > 0 && !a.fixes.some((f) => f.package));
  return [
    ...fixes,
    ...(code.length ? [{ id: "fix:", name: "", items: code }] : []),
    ...byWhen(items.filter((a) => a.grave === 0)),
  ];
}

export const byArea = (items: FleetApp[]): Group[] =>
  named(items, (a) => [[a.application.area_id, a.application.area]]);
export const byAsset = (items: FleetApp[]): Group[] => named(items, (a) => a.assets.map((x) => [x.id, x.title]));

/** Un'applicazione in più asset si vede in ognuno; quelle senza stanno in fondo, sotto un nome vuoto. */
function named(items: FleetApp[], of: (a: FleetApp) => [string, string][]): Group[] {
  const groups = new Map<string, Group>();
  for (const a of items) {
    const at = of(a).filter(([id]) => id);
    for (const [id, name] of at.length ? at : [["", ""] as [string, string]]) {
      const g = groups.get(id) ?? { id, name, items: [] };
      g.items.push(a);
      groups.set(id, g);
    }
  }
  const worst = (g: Group) => Math.min(...g.items.map((a) => LEVELS.indexOf(levelOf(a))));
  return [...groups.values()].sort(
    (a, b) => Number(!a.name) - Number(!b.name) || worst(a) - worst(b) || a.name.localeCompare(b.name),
  );
}
export const byZone = (items: FleetApp[]): Group[] =>
  ZONES.map((z) => ({ id: z, name: "", items: items.filter((a) => a.zone === z), hot: z === "internet" })).filter(
    (g) => g.items.length > 0,
  );

const CRITICALITY = ["critical", "high", "medium", "low", ""] as const;
/** Chi si vede subito secondo la lettura scelta, dal più grave; gli altri sono un numero che si apre. */
export function split(items: FleetApp[], lens: Lens): { loud: FleetApp[]; calm: FleetApp[] } {
  const quiet = (a: FleetApp) =>
    lens === "importance" ? a.criticality !== "critical" && a.criticality !== "high" : levelOf(a) === "fine";
  const rank = (a: FleetApp) =>
    lens === "importance" ? CRITICALITY.indexOf(a.criticality) : LEVELS.indexOf(levelOf(a));
  const sort = (l: FleetApp[]) => [...l].sort((a, b) => rank(a) - rank(b) || byDue(a, b));
  return { loud: sort(items.filter((a) => !quiet(a))), calm: sort(items.filter(quiet)) };
}

/** Il problema gira solo fuori dalla produzione: in quali ambienti; vuoto altrimenti. */
export function onlyOutside(a: { places: Place[]; fixes: Fix[] }): string[] {
  const at = [...new Set(a.fixes.flatMap((f) => f.where))];
  const production = new Set(a.places.filter((p) => p.production).map((p) => p.name));
  return at.length && !at.some((e) => production.has(e)) ? at : [];
}

/** L'aggiornamento da fare per primo: usato in attacchi, poi quello che chiude di più. */
export const firstFix = (a: { fixes: Fix[] }): Fix | undefined =>
  [...a.fixes].sort((x, y) => Number(y.kev) - Number(x.kev) || y.closes - x.closes)[0];
