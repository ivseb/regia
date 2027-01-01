// «Inizia da qui»: scelta di partenza con anteprima, passi calcolati dal sistema, prova finale, che cosa ha portato la
// partenza e ripristino dei processi. Vedi internal/api/setup.
import type { Key } from "../i18n/core";
import { queryString } from "../http";
import { call, type Definition, type FactInfo } from "./";
import type { PolicyDetail } from "./whoApprovesApi";

export type StepKey =
  "start" | "modules" | "people" | "team" | "advice" | "bodies" | "budget" | "regulations" | "code" | "trial";

export type SetupStep = {
  key: StepKey;
  done: boolean;
  not_needed?: boolean;
  /** Non è fatto, ma qualcuno ha detto che per ora va bene così. */
  skipped?: boolean;
  count: number;
  /** Perché resta da fare anche se qualcosa c'è già. */
  reason?: "uncovered_roles" | "no_teams" | "unassigned" | "unstaffed" | "unverified";
};
/** start: modello di partenza, «empty» se da vuoto, niente se non si è scelto; fresh: appena nata, si comincia dalla
 *  domanda; role_gaps: azioni che fermano il lavoro e che nessuno, a parte chi amministra, può fare. */
export type SetupState = {
  steps: SetupStep[];
  done: number;
  total: number;
  closed: boolean;
  start: string;
  fresh: boolean;
  model: string;
  role_gaps: number;
};

/** Come si vuole lavorare; i modelli che servono li sceglie il server. */
export type StartChoice = "regulated" | "standard" | "team" | "empty";
export type StartInput = { choice: StartChoice; finance?: boolean; board_key?: string; team_name?: string };

/** Un'altra organizzazione di chi amministra, da cui copiare la configurazione. */
export type CopySource = { tenant_id: string; name: string };

export type TrialCheck = { key: string; status: "ok" | "blocked" | "warning"; detail?: string; amount?: number };
export type TrialResult = { ready: boolean; checks: TrialCheck[] };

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
export type ItemKind =
  | "module"
  | "type"
  | "field"
  | "process"
  | "review_type"
  | "version"
  | "team"
  | "unit"
  | "work_space"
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
  | "change_model";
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
  key: string;
  available: boolean;
  items: SetupItem[];
  new: number;
  present: number;
  applied: boolean;
  story?: SetupStory;
};

/** Un nome con la condizione per cui serve; condizione vuota = sempre. */
export type Conditioned = { name: string; when: string };
export type ChapterKey = "request" | "project" | "release" | "incident" | "risk" | "work";
/** Come si lavora su una cosa: letto dal server nella configurazione vera (internal/api/setup/setup_story.go). */
export type StoryChapter = {
  key: ChapterKey;
  path: { name: string; approval?: boolean }[];
  side: string[];
  stages: string[];
  approval?: PolicyDetail;
  opinions: { unit: string; reviews: Conditioned[] }[];
  fields: string[];
  documents: Conditioned[];
  variants: { name: string; when: string; path: string[] }[];
  gates: { environment: string; mode: "block" | "warn"; rules: number }[];
  facts: FactInfo[];
};
export type SetupStory = { chapters: StoryChapter[]; bodies: string[]; offices: string[] };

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

// Incoerenze per area (internal/api/setup/setup_path.go), mostrate da «Inizia da qui» sotto il passo che le riguarda.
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
  initialize: (input: Record<string, FormDataEntryValue>) => call<void>("POST", "/auth/setup", input),
  changeTask: (input: { owner: string; state: LaunchTask["state"] | "cancel"; revision: number }) =>
    call("POST", "/setup/assignments", input),
  tasks: () => call<{ items: LaunchTask[] }>("GET", "/setup/assignments"),
  percorso: () => call<DependencyPath>("GET", "/setup/path"),
  state: () => call<SetupState>("GET", "/setup"),
  review: (step: StepKey) => call<SetupState>("POST", `/setup/steps/${step}/reviewed`),
  unreview: (step: StepKey) => call<SetupState>("DELETE", `/setup/steps/${step}/reviewed`),
  close: () => call<SetupState>("POST", "/setup/close"),
  reopen: () => call<SetupState>("DELETE", "/setup/close"),
  startPreview: (v: StartInput) => call<SetupPreview>("GET", `/setup/start${queryString(v)}`),
  startApply: (v: StartInput) => call<SetupPreview>("POST", "/setup/start", v),
  copySources: () => call<{ items: CopySource[] }>("GET", "/setup/copy"),
  copyPreview: (tenant: string) => call<SetupPreview>("GET", `/setup/copy/${encodeURIComponent(tenant)}`),
  copyApply: (tenant: string) => call<SetupPreview>("POST", `/setup/copy/${encodeURIComponent(tenant)}`),
  trial: (v: { requester: string; sponsor: string; unit: string }) => call<TrialResult>("POST", "/setup/test-run", v),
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
