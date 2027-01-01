import { call } from "../http";

export const switches = [
  "coverage",
  "independent_reviews",
  "controlled_docs",
  "independent_bia",
  "benefits",
  "mandates",
  "config_reason",
] as const;
export type Rules = Partial<Record<(typeof switches)[number], boolean>>;
export type State = {
  revision: number;
  rules: Rules;
  tom: boolean;
  groups: { id: string; name: string; size: number; uses: number }[];
  bodies: { name: string; size: number; quorum: number; shared: string[] }[];
  named: { name: string; person: string; active: boolean; backups: string[] }[];
  offices: { area: string; kind: string; key: string; size: number }[];
  reviews: {
    id: string;
    action: string;
    actor: string;
    mine: boolean;
    reason: string;
    at: string;
    ref?: string;
  }[];
  pending: number;
};
const path = "/admin/responsibilities";
export const responsibilitiesApi = {
  read: () => call<State>("GET", path),
  change: (input: { action: string; id?: string; note: string; rules: Rules; revision: number }) =>
    call<State>("POST", path, input),
};
