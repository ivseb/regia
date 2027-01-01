// Esposizione delle installazioni e dei fornitori.
import { call, queryString } from "../http";

export type Supplier = {
  id: string;
  name: string;
  services: number;
  unknown: number;
  issues: number;
  accepted: number;
  overdue: number;
  kev: number;
};
type Risk = {
  id: string;
  environment_id: string;
  environment: string;
  name: string;
  owner?: string;
  team?: string;
  ref?: string;
  title?: string;
  kev: boolean;
  epss: number | null;
  critical_function: boolean;
  version: string;
  cve?: string;
  package: string;
  severity: string;
  stage: string;
  accepted: boolean;
  until?: string;
  exposure?: string;
  overdue: boolean;
  due_at?: string;
};
type Exposure = {
  installs: number;
  unverified: number;
  total: number;
  accepted: number;
  open: number;
  overdue: number;
  kev: number;
  internet: number;
  items: Risk[];
  suppliers: Supplier[];
};

type Filters = { status: string; application: string; origin: string; mine: boolean; offset: number };

export const exposureApi = {
  list: (filters: Filters, signal?: AbortSignal) =>
    call<Exposure>("GET", "/devsecops/vuln/exposure" + queryString(filters, "1"), undefined, undefined, signal),
};
