// La pagina iniziale: i riquadri pronti di ogni vista e che cosa cambia quando la persona la sistema.
// I riquadri sono di chi guarda: il server controlla solo la forma dell'elenco (internal/modules/report/dashboard/home.go).
import type { Home, HomeLayout, Tile, TileSize, ViewKey } from "../api/homeApi";
import { searchText } from "../routeSearch.ts";

/** Il riepilogo sta davanti alle viste di chi ne ha più di una. */
export const OVERVIEW = "overview";
export type TabKey = ViewKey | typeof OVERVIEW;
export const VIEWS: ViewKey[] = ["requests", "projects", "releases", "security"];

/** Ogni riquadro pronto: le viste che servono per leggerlo (ne basta una) e la larghezza di partenza. */
export const TILES = {
  overview_numbers: { of: VIEWS, size: "full" },
  deadlines: { of: ["projects", "releases"], size: "half" },
  requests_numbers: { of: ["requests"], size: "full" },
  requests_phase: { of: ["requests"], size: "half" },
  requests_months: { of: ["requests"], size: "half" },
  requests_oldest: { of: ["requests"], size: "half" },
  requests_team: { of: ["requests"], size: "half" },
  projects_numbers: { of: ["projects"], size: "full" },
  projects_trouble: { of: ["projects"], size: "half" },
  projects_all: { of: ["projects"], size: "half" },
  projects_spent: { of: ["projects"], size: "half" },
  projects_milestones: { of: ["projects"], size: "half" },
  projects_load: { of: ["projects"], size: "half" },
  releases_numbers: { of: ["releases"], size: "full" },
  releases_next: { of: ["releases"], size: "half" },
  releases_rate: { of: ["releases"], size: "half" },
  releases_stops: { of: ["releases"], size: "half" },
  releases_applications: { of: ["releases"], size: "half" },
  security_numbers: { of: ["security"], size: "full" },
  security_first: { of: ["security"], size: "half" },
  security_trend: { of: ["security"], size: "half" },
  security_applications: { of: ["security"], size: "half" },
  security_exceptions: { of: ["security"], size: "half" },
} as const satisfies Record<string, { of: readonly ViewKey[]; size: TileSize }>;
export type ReadyTile = keyof typeof TILES;

const READY: Record<TabKey, ReadyTile[]> = {
  overview: ["overview_numbers", "projects_trouble", "releases_next", "requests_phase", "security_first", "deadlines"],
  requests: ["requests_numbers", "requests_phase", "requests_months", "requests_oldest", "requests_team"],
  projects: ["projects_numbers", "projects_all", "projects_spent", "projects_milestones", "projects_load"],
  releases: ["releases_numbers", "releases_next", "releases_rate", "releases_stops", "releases_applications"],
  security: ["security_numbers", "security_first", "security_trend", "security_applications", "security_exceptions"],
};

const CHART = "chart:";
export const chartTile = (id: string) => CHART + id;
/** L'id del grafico salvato di un riquadro, se il riquadro è un grafico. */
export const chartOf = (tile: string) => (tile.startsWith(CHART) ? tile.slice(CHART.length) : undefined);
export const isReady = (id: string): id is ReadyTile => Object.hasOwn(TILES, id);

const readable = (id: ReadyTile, views: readonly ViewKey[]) => TILES[id].of.some((v) => views.includes(v));

/** Le viste i cui dati la persona può leggere, comprese quelle che ha tolto. */
export const reachable = (h: Home): ViewKey[] => VIEWS.filter((v) => h.available.includes(v) || has(h, v));
const has = (h: HomeLayout, v: ViewKey) => h.views.some((x) => x.key === v);

/** I riquadri di serie di una vista; il riepilogo prende solo quelli delle attività della persona. */
export function readyTiles(key: TabKey, h: HomeLayout): Tile[] {
  const mine = h.views.map((v) => v.key);
  return READY[key].filter((id) => key !== OVERVIEW || readable(id, mine)).map((id) => ({ id, size: TILES[id].size }));
}

const chosen = (h: HomeLayout, key: TabKey) =>
  key === OVERVIEW ? h.overview : (h.views.find((v) => v.key === key)?.tiles ?? null);

/** I riquadri di una vista così come si mostrano: scelti o di serie, senza quelli che non esistono o non si leggono più. */
export function tilesOf(h: Home, key: TabKey): Tile[] {
  const tiles = chosen(h, key) ?? readyTiles(key, h);
  const views = reachable(h);
  return tiles.filter((t) => chartOf(t.id) !== undefined || (isReady(t.id) && readable(t.id, views)));
}

export const isCustom = (h: HomeLayout, key: TabKey) => chosen(h, key) !== null;

/** Le schede: il riepilogo solo con più di un'attività. */
export const tabsOf = (h: HomeLayout): TabKey[] => {
  const keys = h.views.map((v) => v.key);
  return keys.length > 1 ? [OVERVIEW, ...keys] : keys;
};

export function setTiles(h: Home, key: TabKey, tiles: Tile[] | null): Home {
  if (key === OVERVIEW) return { ...h, overview: tiles };
  return { ...h, views: h.views.map((v) => (v.key === key ? { ...v, tiles } : v)) };
}

/** Sposta un riquadro al posto di un altro. */
export function moveTile(tiles: Tile[], id: string, to: number): Tile[] {
  const from = tiles.findIndex((t) => t.id === id);
  if (from < 0 || to < 0 || to >= tiles.length || from === to) return tiles;
  const next = [...tiles];
  next.splice(to, 0, ...next.splice(from, 1));
  return next;
}

export const resizeTile = (tiles: Tile[], id: string): Tile[] =>
  tiles.map((t) => (t.id === id ? { ...t, size: t.size === "half" ? "full" : "half" } : t));

export const addTile = (tiles: Tile[], id: string): Tile[] =>
  tiles.some((t) => t.id === id) ? tiles : [...tiles, { id, size: isReady(id) ? TILES[id].size : "half" }];

export function addView(h: Home, key: ViewKey): Home {
  if (has(h, key)) return h;
  return { ...h, views: [...h.views, { key, tiles: null }], available: h.available.filter((v) => v !== key) };
}

export function removeView(h: Home, key: ViewKey): Home {
  if (!has(h, key)) return h;
  return {
    ...h,
    views: h.views.filter((v) => v.key !== key),
    available: VIEWS.filter((v) => v === key || h.available.includes(v)),
  };
}

/** I riquadri pronti che si possono aggiungere, per attività. */
export function catalogue(h: Home, tiles: Tile[]): { view: ViewKey; ids: ReadyTile[] }[] {
  const present = new Set(tiles.map((t) => t.id));
  // «Un numero per ogni attività» non dice niente a chi ne ha una sola.
  if (h.views.length < 2) present.add("overview_numbers");
  return reachable(h).map((view) => ({
    view,
    ids: (Object.keys(TILES) as ReadyTile[]).filter(
      (id) => (TILES[id].of as readonly ViewKey[]).includes(view) && !present.has(id),
    ),
  }));
}

/** Le viste in cui un grafico salvato è già presente. */
export const placesOf = (h: Home, chart: string): TabKey[] =>
  tabsOf(h).filter((k) => tilesOf(h, k).some((t) => t.id === chartTile(chart)));

export type HomeSearch = { view?: TabKey };
export function validateHome(s: Record<string, unknown>): HomeSearch {
  const view = searchText(s.view);
  return view === OVERVIEW || VIEWS.includes(view as ViewKey) ? { view: view as TabKey } : {};
}
