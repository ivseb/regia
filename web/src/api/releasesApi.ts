// Rilasci (DevSecOps): gli elementi contenuti in un rilascio, «in produzione dal…» di un
// elemento e dei suoi discendenti, le impostazioni dei rilasci, la certificazione del rilascio
// per numero di change e le note per il business (AI, funzione Bozze). Server:
// internal/api/devsecops/releases.go, internal/modules/devsecops/{release_items,certification,close_keywords}.go.
import { call, q } from "./";
import type { ManualDecl, Release, VulnSummary } from "./devsecopsApi";

export type NoteGroup = "new" | "fix" | "other";

export type ReleaseItem = {
  proof?: "manifest" | "attested" | "commit" | "unknown" | "absent";
  evidence?: string;
  tests?: number;
  passed?: number;
  failed?: number;
  id: string;
  key: string;
  title: string;
  type: string;
  type_name: string;
  state: string;
  state_category: string;
  group: NoteGroup;
  commits: number;
  /** L'elemento ha commit successivi su questo servizio: il lavoro prosegue in un rilascio seguente. */
  continues: boolean;
  /** Collegato a mano dal release manager: id del collegamento, chi, quando e perché. */
  manual?: ManualLink;
};

export type ManualLink = {
  planned?: boolean;
  baseline?: boolean;
  id: string;
  by: string | null;
  at: string;
  reason: string;
};

/** Rilascio pianificato dal release manager (devsecops/plans.go). */
export type ReleasePlan = {
  frozen_at?: string;
  display_name?: string;
  id: string;
  version: string;
  application_id: string | null;
  application_key: string | null;
  application: string | null;
  space_key: string | null;
  space: string | null;
  service: string | null;
  environment: string;
  production: boolean;
  change: Release["change"];
  /** AAAA-MM-GG */
  planned_for: string | null;
  /** La finestra scritta sul piano (quella del change, se c'è, sta in `scheduled_window`). */
  window_start?: string | null;
  window_end?: string | null;
  scheduled_window?: ScheduledWindow | null;
  note: string;
  status: "planned" | "released" | "cancelled";
  release_id: string | null;
  attached_at: string | null;
  created_by: string | null;
  created_at: string;
  cancelled_by: string | null;
  cancelled_at: string | null;
  cancel_reason: string | null;
  /** Il rilascio di un asset di cui il piano fa parte. */
  asset?: { id: string; key: string; title: string } | null;
};

export type ReleaseStatus = "planned" | "published" | "released" | "production" | "cancelled";

/** Riga dell'elenco dei rilasci: della pipeline (kind release) o pianificato (kind plan). */
export type ReleaseRow = {
  kind: "release" | "plan";
  id: string;
  version: string;
  service: string;
  application: string;
  application_code: string;
  application_key: string;
  space: string;
  environment: string;
  production: boolean;
  status: ReleaseStatus;
  at: string | null;
  planned_for: string | null;
  change_number: string | null;
  request_key: string | null;
  request_title: string | null;
  plan_id: string | null;
  manual_items: number;
  /** È la versione che gira adesso nel suo ambiente (l'ultima del servizio). */
  current?: boolean;
  /** Per una versione pubblicata (environment vuoto): gli ambienti dove gira adesso. */
  running_in?: string[];
  /** Dichiarato a mano, senza pipeline. */
  manual?: ManualDecl | null;
  /** Quando esce: dal change o dal piano. */
  scheduled_window?: ScheduledWindow | null;
};

export type ReleaseList = {
  items: ReleaseRow[];
  /** Quanti rilasci rispondono ai filtri, non solo quelli della pagina. */
  total: number;
  environments: string[];
  truncated: boolean;
  spaces: { key: string; name: string }[];
  can_plan: boolean;
  /** Le applicazioni che hanno rilasci, per il filtro dell'elenco. */
  applications?: { key: string; code: string; name: string }[];
  /** Chi può concedere il ruolo «Release manager» (per chi non può pianificare). */
  grantors: string[];
};

export type ReleaseFilter = {
  exact?: string;
  limit?: number;
  offset?: number;
  q?: string;
  change?: string;
  environment?: string;
  status?: ReleaseStatus | "";
  application?: string;
  sort?: string;
};

/** La finestra di un rilascio: dal change quando ha la sua, altrimenti dal piano. */
export type ScheduledWindow = { start: string; end: string | null; source: "change" | "plan" };

export type PlanInput = {
  version: string;
  window_start?: string;
  window_end?: string;
  application?: string;
  space?: string;
  service?: string;
  environment?: string;
  change?: string;
  request?: string;
  planned_for?: string;
  note?: string;
};

export type AssetReleaseRow = {
  application_id: string;
  key: string;
  code: string | null;
  name: string;
  /** Vuoto: l'applicazione intera; altrimenti un suo servizio, quando ne ha più d'uno. */
  service_id: string;
  service: string;
  shared: boolean;
  running: string;
  proposed: string;
  version: string;
  status: "" | "planned" | "released";
};
export type AssetReleaseForm = {
  id: string;
  asset: { key: string; title: string };
  environment: string;
  change: string;
  change_id: string;
  planned_for: string | null;
  note: string;
  rows: AssetReleaseRow[];
  /** La richiesta del change e, se una voce è già uscita, il change non si cambia più. */
  request: string;
  request_title: string;
  change_locked: boolean;
};
export type AssetReleaseInput = {
  asset?: string;
  environment?: string;
  change?: string;
  request?: string;
  planned_for?: string;
  items: { application: string; service?: string; version: string }[];
  reason?: string;
};

export type ReleaseDetail = {
  dependencies?: { source: string; key: string; state: string; done: boolean }[];
  conflicts?: { kind: string; message: string }[];
  office?: boolean;
  change_managers?: string[];
  operations?: string[];
  duties?: {
    duty: string;
    member: string;
    name: string;
    active: boolean;
    backup: string;
    substitute: string;
    available: boolean;
  }[];
  removed?: { key: string; reason: string; baseline: boolean; at: string }[];
  release: Release;
  /** Quando esce: dal change o dal piano. */
  scheduled_window?: ScheduledWindow | null;
  /** Intervallo dei commit: (from, to]. from nullo = primo rilascio del servizio nell'ambiente. */
  window: { from: string | null; to: string; previous_version: string | null };
  items: ReleaseItem[];
  /** Elementi del rilascio che chi guarda non può leggere. */
  hidden: number;
  commits: number;
  /** Chi guarda può collegare il change del rilascio a una richiesta. */
  can_link_request?: boolean;
  /** Il rilascio pianificato: con status «planned» la pipeline non l'ha ancora dichiarato. */
  plan?: ReleasePlan | null;
  /** Chi guarda può collegare e togliere gli elementi (release manager). */
  can_manage?: boolean;
  /** Chi può concedere il ruolo «Release manager». */
  grantors?: string[];
  /** Il change nello strumento esterno (ServiceNow), se c'è. */
  change_url?: string;
  /** Sicurezza della versione rilasciata: al rilascio e oggi (nullo per un rilascio pianificato). */
  security?: ReleaseSecurity | null;
  /** Dove è arrivata la versione: un ambiente per riga, nell'ordine del catalogo. */
  arrived?: ArrivedEnv[] | null;
  /** Commit, CVE e pacchetti cambiati rispetto al rilascio precedente (nullo per un rilascio pianificato). */
  changes?: ReleaseChanges | null;
  /** Il prossimo passo di un rilascio pianificato (devsecops/plans_manual.go). */
  next?: NextStep | null;
  /** La registrazione a mano di un rilascio pianificato ancora aperto. */
  declare?: DeclareInfo | null;
  /** Chi guarda può collegare o cambiare il change del rilascio già uscito; annullare la registrazione a mano. */
  can_set_change?: boolean;
  can_void?: boolean;
};

/** change: manca il change; authorize: il change non è autorizzato; pipeline: si aspetta la versione; certify: è arrivato. */
export type NextStep = {
  kind: "change" | "authorize" | "pipeline" | "certify";
  change_number?: string;
  change_key?: string;
  change_state?: string;
  /** L'autorizzazione è già chiesta: si aspetta la decisione di who. */
  pending?: boolean;
  who: string[];
  /** Cosa manca al change prima dell'autorizzazione: window (finestra), rollback (strategia). */
  missing?: ("window" | "rollback")[];
};

export type DeclareInfo = {
  can: boolean;
  needs_application: boolean;
  service?: string;
  services: string[];
  /** L'applicazione ha già ricevuto rilasci da una pipeline. */
  pipeline?: { releases: number; service: string; last_at: string } | null;
};

export type PlanUpdate = {
  version: string;
  change?: string;
  request?: string;
  planned_for?: string;
  note?: string;
  window_start?: string;
  window_end?: string;
};
export type DeclareInput = { at?: string; reason: string; service?: string };

export type ReleaseCommit = { sha: string; title: string; author: string; at: string; url: string };
export type CveChange = { cve: string; package: string; severity: string; installed: string; fixed_in: string };
export type PackageChange = { name: string; type: string; from: string; to: string };

/** Cosa è cambiato rispetto al rilascio precedente; ogni blocco dice perché manca (reason). */
export type ReleaseChanges = {
  previous_version: string;
  log: { available: boolean; reason?: string; partial: boolean; total: number; commits: ReleaseCommit[] };
  cve: {
    available: boolean;
    reason?: string;
    introduced: CveChange[];
    closed: CveChange[];
    unchanged: number;
    introduced_total: number;
    closed_total: number;
  };
  sbom: {
    available: boolean;
    reason?: string;
    added: PackageChange[];
    removed: PackageChange[];
    changed: PackageChange[];
    added_total: number;
    removed_total: number;
    changed_total: number;
  };
};

/** Le CVE ancora da decidere di una versione in un momento; analyzed falso = mai analizzata. */
export type VersionScan = {
  analyzed: boolean;
  scanned_at: string | null;
  scanners: string[];
  critical: number;
  high: number;
  kev: number;
  /** Critiche e alte con una versione che le corregge. */
  fixable: number;
};

export type ReleaseSecurity = {
  service_id: string;
  service: string;
  version: string;
  at_release: VersionScan;
  today: VersionScan;
  sbom: { format: string; components: number; received_at: string } | null;
  checks_status: string;
  declared: {
    critical: number;
    high: number;
    medium: number;
    low: number;
    fixable_critical: number;
    fixable_high: number;
  } | null;
};

export type ArrivedEnv = {
  environment: string;
  production: boolean;
  at: string;
  release_id: string | null;
  current: boolean;
  replaced_by: string | null;
  artifact_changed?: boolean;
  replaced_at: string | null;
  /** L'installazione è stata dismessa: lì non gira più niente. */
  retired_at?: string | null;
  /** Il change e l'approvazione di quell'arrivo, se il deploy li dichiara. */
  change?: string | null;
  approved_by?: string | null;
  approved_at?: string | null;
};

export type ElementProduction = {
  in_production: boolean;
  at: string | null;
  version: string;
  service: string;
  release_id: string | null;
  first_at: string;
  last_at: string;
  /** Servizi con commit non ancora in produzione. */
  pending: string[];
};

export type ProductionItem = {
  key: string;
  title: string;
  type: string;
  type_name: string;
  state: string;
  state_category: string;
  production: ElementProduction | null;
};

export type Production = {
  self: ElementProduction | null;
  items: ProductionItem[];
  total: number;
  in_production: number;
  last_at: string | null;
};

export type CertSection = "change" | "releases" | "items" | "tests" | "sonar" | "security" | "gate";
export const CERT_SECTIONS: CertSection[] = ["change", "releases", "items", "tests", "sonar", "security", "gate"];

export type ReleaseSettings = {
  close_on_keywords: boolean;
  cert_sections: CertSection[];
  /** Eccezioni per spazio (senza riga lo spazio eredita). */
  spaces: { key: string; name: string; close_on_keywords: boolean }[];
  updated_at: string | null;
  can_configure: boolean;
};

export type ReleaseSettingsInput = {
  close_on_keywords: boolean;
  cert_sections?: CertSection[];
  /** Tutte le eccezioni: sostituiscono le precedenti; close_on_keywords nullo = eredita. */
  spaces?: { key: string; close_on_keywords: boolean | null }[];
};

export type TestRun = {
  application_id?: string;
  cycle_id?: string;
  acceptance_status?: string;
  /** pipeline oggi; poi alm e test management nativo. */
  origin: string;
  service: string;
  version: string;
  name: string;
  outcome: string;
  summary: string;
  url: string;
  executed: number | null;
  passed: number | null;
  failed: number | null;
  skipped: number | null;
  /** Test pianificati (test set di ALM e test management); assenti per la pipeline. */
  planned?: number | null;
  blocked?: number | null;
  not_run?: number | null;
  /** Per i test set: progetto · ciclo · release. */
  detail?: string;
};

export type TestTotals = {
  executed: number;
  passed: number;
  failed: number;
  skipped: number;
  /** Assenti nelle istantanee più vecchie. */
  planned?: number;
  blocked?: number;
  not_run?: number;
  counted: boolean;
};

export type DefectSeverity = "critical" | "high" | "medium" | "low" | "unknown";

/** Difetti aperti dei test del change (assenti nelle istantanee più vecchie). */
export type CertDefects = {
  open: number;
  by_severity: Partial<Record<DefectSeverity, number>>;
  /** Al massimo 50, i più gravi prima. */
  items: {
    key: string;
    summary: string;
    severity: string;
    raw_severity: string;
    status: string;
    project: string;
    url: string;
  }[];
};

export type CertFindingKind =
  | "change_checks_ko"
  | "change_conditions_open"
  | "tests_failed"
  | "defects_critical"
  | "defects_high"
  | "open_bugs"
  | "cves_critical"
  | "gate_failed"
  | "gate_overridden"
  | "sonar_failed"
  | "tests_not_run";

/** Il fascicolo del change con elemento (internal/modules/devsecops/release/certification_change.go); manca nelle certificazioni di prima. */
export type ChangeFile = {
  key: string;
  title: string;
  state: string;
  class?: string;
  impact?: string;
  exposure?: string;
  risk?: string;
  model?: string;
  window_start?: string;
  window_end?: string;
  rollback?: string;
  observation_days?: number;
  outcome?: string;
  change_manager?: string;
  application_owner?: string;
  operations_owner?: string;
  authorization?: { via: string; via_text: string; by?: string; at: string | null; ref?: string };
  decisions: {
    stage: string;
    status: string;
    requested_by?: string;
    requested_at: string;
    closed_at?: string;
    steps: {
      approver: string;
      decision: string;
      decided_by?: string;
      decided_at?: string;
      comment?: string;
      conditions?: string;
      meeting_at?: string;
    }[];
  }[];
  meetings: { body: string; at: string; outcome?: string; note?: string; conditions?: string }[];
  conditions: { text: string; owner?: string; due?: string | null; status: "open" | "met"; met_at?: string | null }[];
  verifications: { item: string; outcome: string; note?: string; by?: string; at?: string | null }[];
  rolled_back: boolean;
  handover?: { by?: string; at: string };
};

export type Certification = {
  change: {
    id: string;
    number: string;
    aliases: string[];
    title: string;
    request: { key: string; title: string; state: string } | null;
    /** La change letta dal connettore ServiceNow, se c'è (assente nelle istantanee più vecchie). */
    servicenow?: ServiceNowChange | null;
  };
  sections: CertSection[];
  /** Il fascicolo del change (assente nelle certificazioni di prima e per i change senza elemento). */
  change_file?: ChangeFile | null;
  releases: Release[];
  /** Rilasci pianificati del change non ancora dichiarati dalla pipeline (assenti nelle istantanee più vecchie). */
  plans?: ReleasePlan[];
  items: ReleaseItem[];
  hidden: number;
  tests: TestRun[];
  test_totals: TestTotals;
  defects?: CertDefects | null;
  sonar: { service: string; version: string; name: string; outcome: string; summary: string; url: string }[];
  security: { service: string; version: string; environment: string; cves: VulnSummary | null }[];
  gate: {
    service: string;
    environment: string;
    version: string;
    outcome: "pass" | "warn" | "fail";
    overridden: boolean;
    at: string;
  }[];
  approvals: {
    service: string;
    version: string;
    environment: string;
    requested_by: string | null;
    approved_by: string | null;
    approved_at: string | null;
  }[];
  /** I rilievi in testa al documento (assente nelle istantanee più vecchie). */
  verdict?: {
    outcome: "clean" | "findings" | "incomplete";
    findings: { kind: CertFindingKind; count: number }[];
    missing: ("tests" | "security" | "test_scope" | "incomplete_runs")[];
  } | null;
  /** Quando i dati sono stati letti (per un'istantanea: quando è stata generata). */
  at: string;
  /** L'istantanea mostrata; nullo = dati dal vivo. */
  version: CertVersion | null;
  generated: CertVersion[];
  can_generate: boolean;
  /** Indirizzo stabile della pagina, da mettere nella change. */
  path: string;
  /** C'è un controllo GRC mappato sulla sorgente «certification»: la generazione registra un'evidenza. */
  evidence_mapped: boolean;
  /** Chi guarda può collegare il change a una richiesta. */
  can_link_request?: boolean;
  /** Chi può concedere il ruolo «Release manager» (per chi non può generare). */
  grantors?: string[];
};

/** Change di ServiceNow: state è il valore grezzo (-5 nuova … -2 pianificata, 3 chiusa, 4 annullata). */
export type ServiceNowChange = {
  state: string;
  /** not requested | requested | approved | rejected (vuoto se manca). */
  approval: string;
  type: string;
  planned_start?: string | null;
  planned_end?: string | null;
  actual_start?: string | null;
  actual_end?: string | null;
  url: string;
  updated_at?: string | null;
};

export type CertVersion = {
  version: number;
  at: string;
  by: string | null;
  sha256: string;
  evidence_key: string | null;
};

/** Chi concede il ruolo «Release manager»: i nomi, o il testo di riserva (l'amministratore). */
export const grantorNames = (names: string[] | undefined, fallback: string): string =>
  names && names.length > 0 ? names.join(", ") : fallback;

export const releasesApi = {
  release: (id: string) => call<ReleaseDetail>("GET", `/devsecops/releases/${q(id)}`),
  production: (ref: string) => call<Production>("GET", `/elements/${q(ref)}/production`),
  settings: () => call<ReleaseSettings>("GET", "/devsecops/release-settings"),
  saveSettings: (s: ReleaseSettingsInput) => call<ReleaseSettings>("PUT", "/devsecops/release-settings", s),
  certification: (number: string, version?: number) =>
    call<Certification>("GET", `/devsecops/changes/${q(number)}/certification${version ? `?version=${version}` : ""}`),
  generateCertification: (number: string) =>
    call<Certification>("POST", `/devsecops/changes/${q(number)}/certification`),
  businessNotes: (release: string, hint?: string) =>
    call<{ text: string }>("POST", "/ai/release-notes", { release, hint: hint ?? "" }),
  // Elenco, rilasci pianificati ed elementi collegati a mano (devsecops/plans.go).
  list: (f: ReleaseFilter) => {
    const p = new URLSearchParams();
    for (const [k, v] of Object.entries(f)) if (v) p.set(k, String(v));
    const s = p.toString();
    return call<ReleaseList>("GET", `/devsecops/releases${s ? `?${s}` : ""}`);
  },
  plan: (input: PlanInput) => call<ReleaseDetail>("POST", "/devsecops/release-plans", input),
  cancelPlan: (id: string, reason: string) =>
    call<ReleaseDetail>("POST", `/devsecops/release-plans/${q(id)}/cancel`, { reason }),
  updatePlan: (id: string, input: PlanUpdate) => call<ReleaseDetail>("PUT", `/devsecops/release-plans/${q(id)}`, input),
  setReleaseChange: (id: string, input: { change?: string; request?: string }) =>
    call<ReleaseDetail>("PUT", `/devsecops/releases/${q(id)}/change`, input),
  voidRelease: (id: string, reason: string) =>
    call<ReleaseDetail>("POST", `/devsecops/releases/${q(id)}/void`, { reason }),
  declarePlan: (id: string, input: DeclareInput) =>
    call<ReleaseDetail>("POST", `/devsecops/release-plans/${q(id)}/declare`, input),
  // Il rilascio di un asset (devsecops/assetplans.go).
  assetForm: (p: { asset?: string; environment?: string; id?: string }) =>
    call<AssetReleaseForm>(
      "GET",
      `/devsecops/asset-releases/form?${new URLSearchParams(Object.entries(p).filter((e): e is [string, string] => !!e[1]))}`,
    ),
  planAsset: (input: AssetReleaseInput) => call<AssetReleaseForm>("POST", "/devsecops/asset-releases", input),
  updateAsset: (id: string, input: AssetReleaseInput) =>
    call<AssetReleaseForm>("PUT", `/devsecops/asset-releases/${q(id)}`, input),
  cancelAsset: (id: string, reason: string) =>
    call<{ ok: boolean }>("POST", `/devsecops/asset-releases/${q(id)}/cancel`, { reason }),
  addItem: (release: string, element: string, reason: string) =>
    call<ReleaseDetail>("POST", `/devsecops/releases/${q(release)}/items`, { element, reason }),
  removeItem: (link: string, reason: string) =>
    call<ReleaseDetail>("POST", `/devsecops/release-items/${q(link)}/remove`, { reason }),
};
