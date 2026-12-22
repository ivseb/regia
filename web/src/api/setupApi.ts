// Primo avvio guidato: passi calcolati dal sistema, modelli per tipo
// di azienda con anteprima, cosa è applicato e ripristino dei processi di partenza. Vedi internal/api/setup.go.
import type { Key } from "../i18n/core";
import { call, type Definition } from "./";

export type StepKey =
  | "organization"
  | "modules"
  | "people"
  | "team"
  | "spaces"
  | "process"
  | "assessments"
  | "bodies"
  | "regulations"
  | "code"
  | "request";

/** starter: c'è già qualcosa, ma viene da un modello o dall'avvio e nessuno l'ha riguardato («di partenza, da rivedere»). */
export type SetupStep = {
  key: StepKey;
  done: boolean;
  not_needed?: boolean;
  starter?: boolean;
  count: number;
  reason?: "uncovered_roles";
};
/** role_gaps: azioni che fermano il lavoro e che nessuno, a parte chi amministra, può fare (tengono aperto «Persone»). */
export type SetupState = {
  steps: SetupStep[];
  done: number;
  total: number;
  closed: boolean;
  model: string;
  role_gaps: number;
};

export type ModelKey =
  | "bank_insurance"
  | "lean_demand"
  | "regulated_sdlc"
  | "demand_project"
  | "solo_person"
  | "software_house"
  | "sme"
  | "public_sector"
  | "consultant";
/** Parametri facoltativi di un modello (oggi solo «solo_person»): chiave della board e nome del team. */
export type ModelParams = { board_key?: string; team_name?: string };
function paramsQuery(p?: ModelParams): string {
  const q = new URLSearchParams();
  if (p?.board_key) q.set("board_key", p.board_key);
  if (p?.team_name) q.set("team_name", p.team_name);
  const s = q.toString();
  return s ? `?${s}` : "";
}

export type ModelRow = { key: ModelKey; available: boolean; applied: boolean };

export type ItemKind =
  | "module"
  | "type"
  | "field"
  | "process"
  | "review_type"
  | "version"
  | "team"
  | "board"
  | "body"
  | "catalog"
  // Modello «SDLC regolato»
  | "setting"
  | "space"
  | "plan_template"
  | "document_plan"
  | "approval_policy"
  | "gate_rule"
  | "waiver_class"
  | "change_model"
  | "agenda";
export type SetupItem = {
  kind: ItemKind;
  key: string;
  name: string;
  state: "new" | "present";
  unverified?: boolean;
  detail?: number;
  off?: boolean;
  using?: string;
};
export type SetupPreview = {
  key: ModelKey;
  available: boolean;
  items: SetupItem[];
  new: number;
  present: number;
  applied: boolean;
};

export type AppliedProcess = {
  key: string;
  name: string;
  type: string;
  type_name: string;
  version: number;
  state: "original" | "modified" | "unknown";
  archived: boolean;
  has_draft: boolean;
  restored_at: string | null;
  /** Il modello che l'ha portato, se il registro lo sa; vuoto = non si sa. */
  model: string;
};
export type AppliedCatalog = {
  key: string;
  name: string;
  starter: string;
  unverified: boolean;
  verified_at: string | null;
  verified_by: string | null;
  model: string;
};
export type Applied = {
  models: { key: string; applied_at: string; applied_by: string | null }[];
  processes: AppliedProcess[];
  catalogs: AppliedCatalog[];
  bodies: { key: string; name: string; model: string }[];
  modules: { key: string; name: string; enabled: boolean }[];
};
export type RestorePreview = {
  key: string;
  name: string;
  modified: boolean;
  version: number;
  has_draft: boolean;
  elements: number;
  current: Definition | null;
  original: Definition;
};

// Incoerenze per area (internal/api/setup_path.go), mostrate da «Inizia da qui» sotto il passo che le riguarda.
export type TappaKey = "people" | "team" | "processes" | "assessments" | "spaces" | "modules";
export type IssueCode =
  | "team_without_members"
  | "team_without_space"
  | "process_not_published"
  | "starter_process"
  | "assessment_team_without_members"
  | "assessment_without_rule"
  | "missing_assessment_rule"
  | "approval_without_policy"
  | "space_without_owner"
  | "team_space_without_contact"
  // «Chi fa cosa»: azioni che fermano il lavoro di un modulo acceso e che nessuno, a parte chi amministra, può fare.
  | "uncovered_roles";
export type Tappa = {
  key: TappaKey;
  status: "done" | "partial" | "todo";
  optional?: boolean;
  not_needed?: boolean;
  counts: Record<string, number>;
  issues: { code: IssueCode; count: number }[];
  modules?: { key: string; name: string; enabled: boolean }[];
};
export type DependencyPath = {
  stages: Tappa[];
  done: number;
  total: number;
  fresh: boolean;
  model: string;
  closed: boolean;
  next: string;
};

export type LaunchTask = {
  owner: string;
  revision: number;
  area: import("../pages/configuration/ownersModel").ConfigArea;
  kind: string;
  key: string;
  state: "open" | "review" | "done";
};
export const setupApi = {
  tasks: () => call<{ items: LaunchTask[] }>("GET", "/setup/assignments"),
  percorso: () => call<DependencyPath>("GET", "/setup/path"),
  state: () => call<SetupState>("GET", "/setup"),
  review: (step: StepKey) => call<SetupState>("POST", `/setup/steps/${step}/reviewed`),
  unreview: (step: StepKey) => call<SetupState>("DELETE", `/setup/steps/${step}/reviewed`),
  close: () => call<SetupState>("POST", "/setup/close"),
  reopen: () => call<SetupState>("DELETE", "/setup/close"),
  models: () => call<{ items: ModelRow[] }>("GET", "/setup/models"),
  preview: (key: string, params?: ModelParams) =>
    call<SetupPreview>("GET", `/setup/models/${encodeURIComponent(key)}${paramsQuery(params)}`),
  apply: (key: string, params?: ModelParams) =>
    call<SetupPreview>("POST", `/setup/models/${encodeURIComponent(key)}`, params),
  applied: () => call<Applied>("GET", "/setup/applied"),
  restorePreview: (key: string) => call<RestorePreview>("GET", `/setup/applied/processes/${encodeURIComponent(key)}`),
  restore: (key: string, fromVersion: number) =>
    call<Applied>("POST", `/setup/applied/processes/${encodeURIComponent(key)}/restore`, {
      from_version: fromVersion,
    }),
  verify: (key: string) => call<Applied>("POST", `/setup/applied/catalogs/${encodeURIComponent(key)}/verify`),
};

export const MODEL_KEYS: ModelKey[] = [
  "bank_insurance",
  "lean_demand",
  "regulated_sdlc",
  "demand_project",
  "solo_person",
  "software_house",
  "sme",
  "public_sector",
  "consultant",
];

/** Chiave del testo di un modello (nome, testo, cambia, somma): i modelli nuovi hanno i loro testi nell'area «giro». */
export function modelKey(k: string, part: string): Key {
  return (
    k === "demand_project" ? `config.demandProjectModel.${k}.${part}` : `settings.avvio.modello.${k}.${part}`
  ) as Key;
}
