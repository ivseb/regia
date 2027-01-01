import { historyQuery, type WindowParams } from "../components/HistoryPages";
// API DevSecOps (passo 21): pannello dell'asset e
// dell'applicazione, panoramica del portafoglio, storico di un servizio, configurazione.
// Modulo a parte, caricato con le pagine DevSecOps: il bundle iniziale non cresce.
import { call, q } from "./";

export type CheckResult = {
  name: string;
  mode: "off" | "warn" | "block";
  outcome: "passed" | "failed" | "skipped" | "not_run";
  skip?: { by: string; reason?: string };
  summary?: string;
  url?: string;
};
export type ChecksStatus = "ok" | "warn" | "exception" | "failed" | "none";

export type ChangeRef = {
  id: string;
  number: string;
  aliases: string[];
  title: string;
  request_id: string | null;
  request_key: string | null;
  request_title: string | null;
  request_state: string | null;
  linked_by: "key" | "field" | "manual" | null;
  /** Chiave dell'elemento del change (CHG-12), se ne ha uno. */
  element_key?: string | null;
  /** L'elemento del change, se ne ha uno. */
  element_id?: string | null;
};

export type VulnSummary = {
  critical: number;
  high: number;
  medium: number;
  low: number;
  fixable_critical: number;
  fixable_high: number;
};

export type Release = {
  id: string;
  service_id: string;
  service: string;
  application_id: string | null;
  application: string | null;
  environment: string;
  production: boolean;
  version: string;
  commit: string | null;
  image: string | null;
  digest: string | null;
  at: string;
  requested_by: string | null;
  approved_by: string | null;
  approved_at: string | null;
  pull_request: string | null;
  release_url: string | null;
  change: ChangeRef | null;
  change_number: string | null;
  cves_at_release: VulnSummary | null;
  checks: CheckResult[];
  checks_status: ChecksStatus;
  /** Chi ha inviato il rilascio a Regia (il membro del token della pipeline) e quando. */
  received_by?: string | null;
  received_at?: string | null;
  /** Dichiarato a mano dal release manager, senza pipeline: chi, quando e perché (devsecops/plans_manual.go). */
  manual?: ManualDecl | null;
  /** La registrazione a mano è stata annullata: chi, quando e perché (devsecops/release_void.go). */
  voided?: ManualDecl | null;
};

/** La dichiarazione a mano di un rilascio. */
export type ManualDecl = { by: string | null; at: string; reason: string };

export type CVECounts = VulnSummary & {
  image: { critical: number; high: number };
  app: { critical: number; high: number };
  scanned_at?: string;
  scanners?: string[];
  declared?: boolean;
};

export type Runtime = { name: string; version: string; end_of_support: string | null; unsupported: boolean };
export type EnvCell = { version: string; at: string; last_status: string; last_at: string };

export type ServiceRow = {
  id: string;
  name: string;
  repository: string | null;
  provider: string | null;
  url: string | null;
  application_id: string | null;
  application_key: string | null;
  application: string | null;
  on_pipeline: boolean;
  first_seen_at: string | null;
  last_seen_at: string | null;
  prod_version: string;
  prod_since: string | null;
  release: Release | null;
  cves_today: CVECounts | null;
  cves_at_release: CVECounts | null;
  runtimes: Runtime[];
  days_since_release: number | null;
  stale: boolean;
  environments: Record<string, EnvCell>;
  releases: number;
};

export type Trend = { now: number; week_ago: number };
export type KPIs = {
  critical_cves: Trend;
  blocking_checks: Trend;
  stale: Trend;
  stale_days: number;
  services: number;
  on_pipeline: number;
  unscanned?: number;
  no_checks?: number;
  third_party_critical?: number;
};
export type Env = { id: string; name: string; production: boolean; ordinal: number };
/** Che cosa è un ambiente, detto da chi configura ("" = non ancora detto). */
export type EnvKind = "" | "development" | "integration" | "testing" | "preproduction" | "production";
export const ENV_KINDS: Exclude<EnvKind, "">[] = [
  "development",
  "integration",
  "testing",
  "preproduction",
  "production",
];
/** Un ambiente come lo vede la configurazione: tipo, se ignorarlo, gli altri nomi, quanto è usato. */
export type EnvConfig = Env & {
  kind: EnvKind;
  ignored: boolean;
  aliases: string[];
  services: number;
  last_deploy: string | null;
};
export type EnvPatch = {
  production?: boolean;
  ordinal?: number;
  kind?: EnvKind;
  ignored?: boolean;
  aliases?: string[];
};
/** I rami duraturi (glob alla shell); default = valgono quelli predefiniti. */
/** branch_days: dopo quanti giorni senza lavoro un ramo esce dal pannello Sviluppo. */
export type Branches = { durable_branches: string[]; default: boolean; branch_days: number };
export type ChangeGroup = { total?: number; change: ChangeRef | null; releases: Release[]; last: string };

export type AppRef = {
  id: string;
  key: string;
  name: string;
  code: string | null;
  criticality: string | null;
  supports_critical_function: boolean;
  team: string | null;
};

export type Panel = {
  subject: { id: string; key: string; title: string; type: string };
  applications: AppRef[];
  kpis: KPIs;
  services: ServiceRow[];
  environments: Env[];
  changes: ChangeGroup[];
  can_configure: boolean;
};

export type ServiceHistory = ServiceRow & {
  page?: { total: number };
  declared_application: string | null;
  mapping_source: "pipeline" | "manual" | null;
  history: Release[];
};

export type RuntimeEOL = { name: string; version: string; end_of_support: string };
export type Settings = {
  production_envs: string[];
  stale_days: number;
  change_field: string;
  runtimes: RuntimeEOL[];
  updated_at: string | null;
  default: boolean;
};
export type ConfigService = {
  id: string;
  name: string;
  repository: string | null;
  provider: string | null;
  declared_application: string | null;
  application_id: string | null;
  application_key: string | null;
  application: string | null;
  mapping_source: "pipeline" | "manual" | null;
  first_seen_at: string | null;
  last_seen_at: string | null;
  archived_at: string | null;
  archived_note: string | null;
};
export type Config = {
  unmapped: number;
  archived: number;
  settings: Settings;
  environments: EnvConfig[];
  services: ConfigService[];
  applications: { id: string; key: string; name: string; code: string | null }[];
  request_fields: { key: string; name: string }[];
  changes: ChangeRef[];
  can_edit: boolean;
};

/** La scheda del software di terze parti (GET /devsecops/elements/{ref}/third-party). */
export type TPRunning = { environment: string; production: boolean; version: string; since: string };
export type TPService = { id: string; name: string; running: TPRunning[]; analyzed_at: string | null };
export type TPUpdate = {
  id: string;
  service: string;
  title: string;
  url: string | null;
  state: "open" | "pending_approval";
  update_type: string;
  packages: { name: string; from?: string; to?: string }[];
  /** Il confronto con l'immagine proposta, se la pipeline l'ha mandato (null: non analizzato). */
  impact?: TPImpact | null;
  opened_at: string;
  seen_at: string;
};
export type TPImpact = {
  closes: { critical: number; high: number; other: number };
  adds: { critical: number; high: number; other: number };
  remains: { critical: number; high: number; other: number };
  target?: string;
  analyzed_at: string;
};
export type TPSplit = { critical: number; high: number; other: number };
export type TPPackage = {
  name: string;
  installed_version: string | null;
  fixed_in: string | null;
  critical: number;
  high: number;
  kev: number;
  count: number;
};
export type TPGroup = {
  key: "product" | "bundled" | "os" | "libraries";
  subtype?: string;
  critical: number;
  high: number;
  other: number;
  kev: number;
  with_fix: number;
  packages: TPPackage[];
  more: number;
};
export type TPHighlight = {
  id: string;
  cve: string;
  severity: string;
  package: string | null;
  installed_version: string | null;
  fixed_in: string | null;
  kev: boolean;
  services: string[];
};
/** Le applicazioni riunite in un prodotto, o l'anteprima (products.go). */
export type JoinResult = {
  applications: { key: string; title: string; services: string[] }[];
  statements_lost: number;
  statements_gained: number;
};
export type ThirdPartySheet = {
  can_join: boolean;
  services: TPService[];
  updates: TPUpdate[];
  fix: { with_fix: TPSplit; without_fix: TPSplit };
  totals: { critical: number; high: number; medium: number; low: number; kev: number };
  groups: TPGroup[];
  highlights: TPHighlight[];
};

export const dsoApi = {
  thirdParty: (ref: string) => call<ThirdPartySheet>("GET", `/devsecops/elements/${q(ref)}/third-party`),
  join: (ref: string, applications: string[], dry_run: boolean) =>
    call<JoinResult>("POST", `/devsecops/elements/${q(ref)}/join`, { applications, dry_run }),
  panel: (ref: string) => call<Panel>("GET", `/devsecops/elements/${q(ref)}/panel?summary=1`),
  changeGroups: (ref: string, page: WindowParams, group = "") =>
    call<{ items: ChangeGroup[]; page: { total: number } }>(
      "GET",
      `/devsecops/elements/${q(ref)}/panel?section=changes&group=${q(group)}&${historyQuery(page)}`,
    ),
  service: (id: string, page?: WindowParams) =>
    call<ServiceHistory>("GET", `/devsecops/services/${q(id)}${page ? "?" + historyQuery(page) : ""}`),
  config: () => call<Config>("GET", "/devsecops/config?summary=1"),
  configServices: (section: "services" | "archived", page: WindowParams & { search: string }) =>
    call<{ items: ConfigService[]; page: { total: number } }>(
      "GET",
      "/devsecops/config?section=" + section + "&" + historyQuery(page, page.search),
    ),
  configChanges: (page: WindowParams & { search: string }) =>
    call<{ items: ChangeRef[]; page: { total: number } }>(
      "GET",
      "/devsecops/config?section=changes&" + historyQuery(page, page.search),
    ),
  saveSettings: (s: Pick<Settings, "production_envs" | "stale_days" | "change_field" | "runtimes">) =>
    call<Settings>("PUT", "/devsecops/config/settings", s),
  updateEnv: (id: string, body: EnvPatch) => call<void>("PATCH", `/devsecops/environments/${q(id)}`, body),
  branches: () => call<Branches>("GET", "/devsecops/config/branches"),
  saveBranches: (b: { durable_branches: string[]; branch_days?: number }) =>
    call<Branches>("PUT", "/devsecops/config/branches", b),
  assignIntake: (id: string, owner: string) =>
    call<ServiceHistory>("PATCH", `/devsecops/services/${q(id)}`, { intake_owner_id: owner }),
  mapService: (id: string, application: string) =>
    call<ServiceHistory>("PATCH", `/devsecops/services/${q(id)}`, { application }),
  archiveService: (id: string, archived: boolean, note?: string) =>
    call<ServiceHistory>("PATCH", `/devsecops/services/${q(id)}`, { archived, note: note ?? "" }),
  createService: (name: string, application: string, repository?: string) =>
    call<ServiceHistory>("POST", "/devsecops/services", {
      format: "regia.devsecops/v1",
      name,
      application,
      repository,
    }),
  updateChange: (id: string, body: { request?: string; number?: string }) =>
    call<ChangeRef>("PATCH", `/devsecops/changes/${q(id)}`, body),
};
