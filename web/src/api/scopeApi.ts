import { call } from "../http";
import type { ScheduledWindow } from "./releasesApi";

/** Il perimetro di un piano aperto comprende solo le chiavi visibili a chi lo consulta. */
export type ScopePlan = {
  window?: ScheduledWindow;
  change?: string;
  id: string;
  version: string;
  name: string;
  team: string;
  environment: string;
  date: string | null;
  frozen: boolean;
  keys: string[];
  done: number;
};

export type ScopeInput = {
  action: "assign" | "remove" | "move" | "name" | "confirm" | "freeze" | "duty";
  member?: string;
  duty?: string;
  backup?: string;
  plan: string;
  keys?: string[];
  from?: string;
  name?: string;
  reason?: string;
};

export const scopeApi = {
  board: () => call<{ plans: ScopePlan[]; manage: boolean }>("GET", "/devsecops/scope"),
  update: (input: ScopeInput) => call<{ ok: boolean }>("POST", "/devsecops/scope", input),
};
