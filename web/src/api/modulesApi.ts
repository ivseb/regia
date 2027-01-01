import { call } from "../http";

export type ModuleKey =
  | "discovery"
  | "demand"
  | "projects"
  | "work"
  | "timesheet"
  | "knowledge"
  | "devsecops"
  | "grc"
  | "architecture"
  | "continuity"
  | "testing";

export type ModuleInfo = {
  key: ModuleKey;
  name: string;
  description: string;
  effect: string;
  enabled: boolean;
  updated_at: string | null;
  updated_by: string | null;
};

type ModuleList = { items: ModuleInfo[] };
const path = "/tenant/modules";

export const modulesApi = {
  list: () => call<ModuleList>("GET", path),
  save: (modules: Partial<Record<ModuleKey, boolean>>) => call<ModuleList>("PUT", path, { modules }),
};
