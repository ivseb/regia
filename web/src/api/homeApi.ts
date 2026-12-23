// La pagina iniziale della persona e i dati dei grafici (server: internal/api/home).
import { call } from "../http";

export type ViewKey = "requests" | "projects" | "releases" | "security";
export type TileSize = "half" | "full";
export type Tile = { id: string; size: TileSize };

/** `tiles` null: la vista è com'è di serie. `available`: le viste che la persona può ancora aggiungere. */
export type HomeView = { key: ViewKey; tiles: Tile[] | null };
export type HomeLayout = { overview: Tile[] | null; views: HomeView[] };
export type Home = HomeLayout & { available: ViewKey[] };

export const homeApi = {
  get: () => call<Home>("GET", "/home"),
  /** Una vista data dal ruolo che manca nell'elenco resta tolta. */
  save: (h: HomeLayout) => call<Home>("PUT", "/home", { overview: h.overview, views: h.views }),
};
