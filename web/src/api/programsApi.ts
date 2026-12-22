import { call, queryString } from "../http";
export type Option = { id: string; name: string };
export type Program = Option & { duties: string[]; apps: Option[]; mode: string };
export type Overview = {
  conditions: (Option & {
    cycle: string;
    app: string;
    application: string;
    target: string;
    due: string;
    canClose: boolean;
    workaround: string;
  })[];
  tasks: (Option & { cycle: string; version: string })[];
  admin: boolean;
  planning: boolean;
  explore: boolean;
  shared: boolean;
  programs: Program[];
  /** Unità che si possono scegliere come perimetro, nell'ordine dell'albero. */
  units: (Option & { kind: string; depth: number })[];
};
export type Assignment = { member: string; group: string; team: string; duty: string; until: string };
export type Config = Option & {
  triage: string;
  owner: string;
  unit: string;
  mode: string;
  descendants: boolean;
  until: string;
  archived: boolean;
  revision: number;
  applications: { id: string; team: string; planner?: string }[];
  assignments: Assignment[];
  spaces?: string[];
};
export type Settings = {
  programs: Config[];
  members: Option[];
  teams: (Option & { ready: boolean; space: string | null })[];
  spaces: (Option & { kind: string })[];
  units: Option[];
  groups: Option[];
  applications: (Option & { team: string | null })[];
};
export type Audience = (Option & { duties: string[]; planning: string[] })[];
export type Defect = {
  id: string;
  ref: string;
  program: string;
  headline: string;
  application: string;
  team: string;
  observed: string;
  expected: string;
  urgency: string;
  impact: string;
  severity: string;
  stage: string;
  version: string;
  environment: string;
  actions: string[];
  revision: number;
  technical: boolean;
  updates: { id: string; action: string; name: string; message: string; internal: boolean; file: string; at: string }[];
};
export type Target = { program: string; signer: string; cycle: string; mandatory: boolean; status?: string };
export type Plan = {
  anchor: string;
  revision: number;
  members: Option[];
  programs: (Option & { owner: string })[];
  cycles: Option[];
  bodies: Option[];
  defects: Option[];
  targets: Target[];
  warning_days: number;
  days: number;
  final_member: string;
  final_body: string;
  requirements: string[];
  uncovered: boolean;
  conditions: (Option & {
    target: string;
    owner: string;
    verifier: string;
    rationale: string;
    closed: boolean;
    due: string;
  })[];
};
type Item = {
  program: string;
  owner: string;
  title: string;
  ref: string | null;
  summary: string;
  milestone: string | null;
};
export type Mandate = {
  program: Option;
  application: Option;
  project: Option;
  signer: Option;
  testers: Option[];
  cycles: (Option & { version: string; status: string; ready: boolean })[];
};
const path = "/org/programs",
  defects = "/work/defects";
const planPath = (id: string) => "/testing/cycles/" + id + "/acceptance-plan";
export const programsApi = {
  preparation: () => call<Mandate[]>("GET", "/testing/program-preparation"),
  prepare: (body: object) => call<{ id: string }>("POST", "/testing/program-preparation", body),
  submit: (id: string) => call<void>("POST", "/testing/program-preparation/" + id + "/submit"),
  overview: () => call<Overview>("GET", path),
  items: (program: string, mine: boolean) => call<Item[]>("GET", path + "/items" + queryString({ program, mine })),
  settings: () => call<Settings>("GET", path + "/configuration"),
  save: (c: Config, preview: boolean) =>
    call<{ id: string; before: Audience; after: Audience }>(
      "POST",
      path + "/configuration" + queryString({ preview }),
      c,
    ),
  publish: (data: object) => call<void>("POST", path + "/items", data),
  defects: () => call<Defect[]>("GET", defects),
  report: (data: object) => call<{ id: string }>("POST", defects, data),
  update: (id: string, data: object) => call<void>("POST", defects + "/" + id + "/updates", data),
  attach: (id: string, data: FormData) => call<void>("POST", defects + "/" + id + "/evidence", data),
  plan: (id: string) => call<Plan>("GET", planPath(id)),
  savePlan: (id: string, data: object) => call<void>("PUT", planPath(id), data),
  condition: (id: string, data: object) => call<void>("POST", planPath(id) + "/conditions", data),
};
