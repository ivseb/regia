// Le applicazioni viste dalla sicurezza (internal/api/devsecops/devsecops_posture.go, fleet): da dove si raggiungono,
// che cosa correggere ed entro quando, come stanno in ogni ambiente. Mappa, elenco e scheda leggono tutti da qui.
import { call } from "./";
import { queryString } from "../http";
import type { ReachApp } from "./reachApi";
import type { When, Zone } from "../lib/fleet";

export type PlaceState = "grave" | "unchecked" | "fine";

export type Place = {
  name: string;
  production: boolean;
  state: PlaceState;
  grave: number;
  versions: string[];
  services: number;
  unchecked: number;
};
export type AssetRef = { id: string; key: string; title: string };
export type FleetApp = ReachApp & {
  zone: Zone;
  when: When;
  assets: AssetRef[];
  places: Place[];
  criticality: "" | "low" | "medium" | "high" | "critical";
  checked_at: string | null;
  built_at: string | null;
  services: number;
};
export type Fleet = { at: string; items: FleetApp[]; secures: boolean; acts: boolean; environments: string[] };

export const fleetApi = {
  list: (f: { application?: string; mine?: boolean } = {}) =>
    call<Fleet>(
      "GET",
      `/devsecops/fleet${queryString({ application: f.application, mine: f.mine ? "1" : undefined })}`,
    ),
};
