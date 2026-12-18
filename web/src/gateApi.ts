import { historyQuery, type WindowParams } from "./components/HistoryPages";
// API del gate di rilascio (piano, passo 21, fase 4; replica/devsecops.md §3.5): regole per
// ambiente, anteprima, decisioni, override, mappatura delle evidenze GRC.
// Modulo a parte, caricato con le pagine DevSecOps: il bundle iniziale non cresce.
import { call, type FactInfo } from "./api";
import { tr } from "./i18n/core";

const q = encodeURIComponent;

export type GateResult = "pass" | "warn" | "fail";
export type RuleKind =
  | "requirements"
  | "vulnerabilities"
  | "change_approved"
  | "window"
  | "checks"
  | "tests"
  | "code_quality"
  | "acceptance"
  | "security_test"
  | "condition";

export type GateRule = {
  id: string;
  kind: RuleKind;
  enabled: boolean;
  level: "block" | "warn";
  label?: string;
  params?: Record<string, unknown>;
};

/**
 * Parametro servicenow della regola change_approved (connettore ServiceNow in sola lettura):
 * "" non conta; "accept" basta l'approvazione in ServiceNow e un rifiuto blocca; "require"
 * serve sempre, insieme alla fase se indicata. Con "" serve almeno una fase.
 */
export type ChangeServiceNow = "" | "accept" | "require";
export type ChangeApprovedParams = { phases?: string[]; require_change?: boolean; servicenow?: ChangeServiceNow };

/**
 * Parametri della regola tests (test del numero di change: oggi da ALM in lettura, poi dal test
 * management di Regia). max_blocked nullo = i bloccati non contano; defects_severity "" = i
 * difetti non contano, altrimenti contano quelli di quella gravità e delle più alte.
 */
export type DefectsSeverity = "" | "critical" | "high" | "medium" | "low";
export type TestsParams = {
  max_failed: number;
  max_blocked: number | null;
  min_executed_pct: number;
  defects_severity: DefectsSeverity;
  max_open_defects: number;
  require_results: boolean;
};
export const TESTS_DEFAULTS: TestsParams = {
  max_failed: 0,
  max_blocked: null,
  min_executed_pct: 100,
  defects_severity: "high",
  max_open_defects: 0,
  require_results: true,
};
const SEVERITIES: DefectsSeverity[] = ["", "critical", "high", "medium", "low"];

/** I parametri della regola tests completi (il server legge una chiave mancante come zero): i mancanti o sbagliati prendono il predefinito. */
export function testsParams(p: Record<string, unknown> | undefined): TestsParams {
  const v = p ?? {};
  const int = (x: unknown, d: number, max: number) =>
    typeof x === "number" && Number.isInteger(x) && x >= 0 && x <= max ? x : d;
  return {
    max_failed: int(v.max_failed, TESTS_DEFAULTS.max_failed, 100000),
    max_blocked: v.max_blocked === null || v.max_blocked === undefined ? null : int(v.max_blocked, 0, 100000),
    min_executed_pct: int(v.min_executed_pct, TESTS_DEFAULTS.min_executed_pct, 100),
    defects_severity: SEVERITIES.includes(v.defects_severity as DefectsSeverity)
      ? (v.defects_severity as DefectsSeverity)
      : TESTS_DEFAULTS.defects_severity,
    max_open_defects: int(v.max_open_defects, TESTS_DEFAULTS.max_open_defects, 100000),
    require_results: typeof v.require_results === "boolean" ? v.require_results : TESTS_DEFAULTS.require_results,
  };
}

/**
 * Parametri della regola code_quality (quality gate di Sonar dal connettore in sola lettura):
 * require_analysis = senza progetti Sonar letti il gate non passa; max_age_days = l'ultima
 * analisi non può essere più vecchia di tanti giorni (0 = non conta).
 */
export type QualityParams = { require_analysis: boolean; max_age_days: number };
export const QUALITY_DEFAULTS: QualityParams = { require_analysis: false, max_age_days: 0 };

/** I parametri della regola code_quality completi: i mancanti o sbagliati prendono il predefinito. */
export function qualityParams(p: Record<string, unknown> | undefined): QualityParams {
  const v = p ?? {};
  const days = v.max_age_days;
  return {
    require_analysis: typeof v.require_analysis === "boolean" ? v.require_analysis : QUALITY_DEFAULTS.require_analysis,
    max_age_days:
      typeof days === "number" && Number.isInteger(days) && days >= 0 && days <= 3650
        ? days
        : QUALITY_DEFAULTS.max_age_days,
  };
}

export type GatePolicy = {
  id?: string;
  environment: string;
  mode: "off" | "warn" | "block";
  rules: GateRule[];
  override_enabled: boolean;
  override_hours: number;
  updated_at?: string;
};

export type GateRef = { id: string; key: string; code?: string; title: string; url: string };

export type GateReason = {
  rule: string;
  kind: string;
  label: string;
  status: GateResult;
  message: string;
  url?: string;
  overridden?: boolean;
};

export type OverrideRef = { id: string; status: string; reason: string; expires_at?: string };

export type GateOutcome = {
  result: GateResult;
  raw_result: GateResult;
  mode: "off" | "warn" | "block" | "none";
  environment: string;
  application: GateRef;
  request?: GateRef;
  service?: string;
  version?: string;
  reasons: GateReason[];
  summary: string;
  overridden?: boolean;
  override?: OverrideRef;
  decision_id?: string;
  url: string;
  checked_at: string;
};

export type OverrideView = {
  id: string;
  decision_id: string;
  application: GateRef;
  request?: GateRef;
  environment: string;
  version?: string;
  reason: string;
  hours: number;
  status: "pending" | "approved" | "rejected" | "revoked" | "expired";
  requested_by: string;
  requested_at: string;
  decided_at?: string;
  expires_at?: string;
  approval_request_id?: string;
};

export type DecisionView = {
  history?: { older: number; prior_failed: boolean };
  artifact_digest?: string;
  id: string;
  application: GateRef;
  request?: GateRef;
  service?: string;
  environment: string;
  version?: string;
  commit?: string;
  change?: string;
  result: GateResult;
  raw_result: GateResult;
  mode: string;
  overridden: boolean;
  reasons: GateReason[];
  actor: string;
  at: string;
  can_override: boolean;
  /** L'override si potrebbe chiedere ma non da te: i responsabili dell'applicazione a cui chiederlo (vuoto se nessuno). */
  override_by?: string[];
  override_max_hours?: number;
  /** Chi approva l'override, per nome. */
  override_approvers?: string[];
  override?: OverrideView;
  /** Azioni nella riga del motivo «Change autorizzato»: collegare il change a una richiesta, pianificare il rilascio. */
  can_link_change?: boolean;
  can_plan?: boolean;
  /** Il rilascio della pipeline con questo servizio, ambiente e versione, se c'è. */
  release_id?: string;
  /** Chiesta quando la versione girava già in quell'ambiente: non dice niente su come è uscita. */
  after_install?: boolean;
};

/** Da dove il pannello ha preso la versione da valutare. */
export type CellSource = "planned" | "deployed" | "last_decision" | "change" | "none";

export type GateCell = {
  no_policy?: boolean;
  application: GateRef;
  environment: string;
  production: boolean;
  /** Assente quando non si sa che cosa valutare (needs_input): il pannello chiede versione e change. */
  outcome?: GateOutcome;
  version?: string;
  change?: string;
  source: CellSource;
  planned_for?: string;
  needs_input?: boolean;
  /** La versione gira già nell'ambiente: non si valuta «adesso», vale `recorded` (assente: la pipeline non ha chiesto il gate). */
  installed?: boolean;
  recorded?: GateRecorded;
  /** L'override per questo esito: come per le decisioni (can_override, override_by, override_max_hours), più «già in attesa». */
  can_override?: boolean;
  override_by?: string[];
  override_max_hours?: number;
  /** Chi approva l'override, per nome. */
  override_approvers?: string[];
  override_pending?: boolean;
};

export type GatePanel = {
  page?: { total: number };
  override_page?: { total: number };
  partial?: boolean;
  subject: { id: string; key: string; title: string; type: string };
  cells: GateCell[];
  decisions: DecisionView[];
  overrides: OverrideView[];
  configured: boolean;
  can_configure: boolean;
};

export type GateApprover = { member?: string; role?: string; name?: string };
export type EvidenceMapItem = {
  source: string;
  control: string;
  control_title?: string;
  valid_days: number | null;
  production_only: boolean;
};
export type EvidenceConfig = {
  items: EvidenceMapItem[];
  controls: { key: string; title: string }[];
  check_names: string[];
  enabled: boolean;
};

export type GateConfig = {
  policies: GatePolicy[];
  environments: { id: string; name: string; production: boolean; ordinal: number }[];
  request_phases: { name: string; category: string }[];
  approvers: GateApprover[];
  roles: { key: string; name: string }[];
  evidence: EvidenceConfig;
  default_rules: GateRule[];
  facts: Record<string, FactInfo[]>;
  samples: Record<string, string>;
  can_edit: boolean;
  /** Per ambiente (nome in minuscolo), le applicazioni con un'installazione in esercizio. */
  apps_by_env?: Record<string, string[]>;
};

/** Una versione delle regole di un ambiente (storico, «Torna a questa»). */
export type GatePolicyVersion = {
  version: number;
  current: boolean;
  /** La versione è finita perché le regole dell'ambiente sono state tolte. */
  removed: boolean;
  by: string | null;
  at: string | null;
  replaced_by: string | null;
  replaced_at: string | null;
  mode: GatePolicy["mode"];
  rules: GateRule[];
  override_enabled: boolean;
  override_hours: number;
};

/** Una versione di cui si chiede lo stato del gate di produzione (pagine «Rilasci»). */
export type ReleaseGateItem = {
  check_id: string;
  application: string;
  service?: string;
  version: string;
  change?: string;
  environment?: string;
  installed?: boolean;
};
/** Come si è andati avanti senza il via libera pieno: un override, il gate in avviso, la pipeline che non ha atteso. */
export type GateAccepted = {
  how: "override" | "warn" | "ignored" | "no_decision";
  by?: string;
  approved_by?: string[];
  at?: string;
  reason?: string;
};
/** La decisione registrata per una versione già installata: che cosa rispose il gate, per quale change, quando. */
export type GateRecorded = { outcome: GateResult; overridden?: boolean; change?: string; at: string };
export type ReleaseGateReply =
  | ReleaseGate
  | {
      check_id: string;
      check_status: "unavailable" | "no_policy";
      installed: boolean;
      version: string;
      environment: string;
    };
export type ReleaseGate = {
  check_id: string;
  check_status: "evaluated";
  production: boolean;
  installed: boolean;
  application: GateRef;
  version: string;
  environment: string;
  result: GateResult;
  blocked: boolean;
  mode: string;
  summary: string;
  /** Solo i motivi che non passano. */
  reasons: GateReason[];
  accepted?: GateAccepted;
  /** Versione già installata: la decisione di quando è stata installata (non la valutazione di adesso). */
  recorded?: GateRecorded;
  can_override?: boolean;
};

export type PreviewInput = {
  application: string;
  environment: string;
  request?: string;
  service?: string;
  version?: string;
  commit?: string;
  change?: string;
  /** L'istante da simulare, RFC 3339; vuoto = adesso. */
  at?: string;
  policy?: GatePolicy;
};

/** La domanda di una simulazione, da cui si può chiedere l'override (il server ne registra la decisione). */
export type ProvaInput = {
  application: string;
  environment: string;
  version?: string;
  change?: string;
  request?: string;
  at?: string;
};

export const gateApi = {
  config: () => call<GateConfig>("GET", "/devsecops/gate/config"),
  panel: (ref: string, offset = 0, overrides = 0) =>
    call<GatePanel>("GET", `/devsecops/elements/${q(ref)}/gate?offset=${offset}&override_offset=${overrides}`),
  decisions: (p: { offset?: number; leader?: string; result?: string; limit?: number; change?: string } = {}) => {
    const s = new URLSearchParams();
    if (p.offset != null) {
      s.set("view", p.leader ? "history" : "summary");
      s.set("offset", String(p.offset));
    }
    if (p.leader) s.set("leader", p.leader);
    if (p.result) s.set("result", p.result);
    if (p.change) s.set("change", p.change);
    if (p.limit) s.set("limit", String(p.limit));
    return call<{ items: DecisionView[]; page?: { total: number; blocks: number } }>(
      "GET",
      `/devsecops/gate/decisions${s.size ? "?" + s : ""}`,
    );
  },
  savePolicy: (env: string, p: Omit<GatePolicy, "environment">) =>
    call<GatePolicy>("PUT", `/devsecops/gate/policies/${q(env)}`, p),
  policyHistory: (env: string, page: WindowParams) =>
    call<{ items: GatePolicyVersion[]; page: { total: number } }>(
      "GET",
      `/devsecops/gate/policies/${q(env)}/history?${historyQuery(page)}`,
    ),
  deletePolicy: (env: string) => call<void>("DELETE", `/devsecops/gate/policies/${q(env)}`),
  saveApprovers: (approvers: GateApprover[]) =>
    call<{ approvers: GateApprover[] }>("PUT", "/devsecops/gate/approvers", { approvers }),
  saveEvidenceMap: (items: EvidenceMapItem[]) => call<EvidenceConfig>("PUT", "/devsecops/gate/evidence-map", { items }),
  releaseGates: (items: ReleaseGateItem[]) =>
    call<{ items: ReleaseGateReply[]; can_configure: boolean }>("POST", "/devsecops/gate/release", { items }),
  preview: (p: PreviewInput) => call<GateOutcome>("POST", "/devsecops/gate/preview", p),
  requestOverride: (decision: string, reason: string, hours?: number) =>
    call<OverrideView>("POST", "/devsecops/gate/overrides", { decision, reason, hours }),
  /** Dalla simulazione: il server registra la decisione di quella domanda e chiede di superarla. */
  requestOverrideProva: (prova: ProvaInput, reason: string, hours?: number) =>
    call<OverrideView>("POST", "/devsecops/gate/overrides", { prova, reason, hours }),
  revokeOverride: (id: string) => call<void>("POST", `/devsecops/gate/overrides/${q(id)}/revoke`),
};

export const RULE_NAMES: Record<RuleKind, string> = {
  get requirements() {
    return tr("governance.gateapi.requisiti_di_progetto");
  },
  get vulnerabilities() {
    return tr("governance.vulnerabilities.vulnerabilita");
  },
  get change_approved() {
    return tr("governance.gateapi.change_approvato");
  },
  get window() {
    return tr("governance.gateapi.finestra_di_rilascio");
  },
  get checks() {
    return tr("governance.gateapi.controlli_della_pipeline");
  },
  get tests() {
    return tr("altro.alm.gate.name");
  },
  get code_quality() {
    return tr("altro.sonar.gate.name");
  },
  get acceptance() {
    return tr("test.gate.name");
  },
  get security_test() {
    return tr("governance.gateapi.test_di_sicurezza");
  },
  get condition() {
    return tr("governance.gateapi.condizione_libera");
  },
};

export const RULE_HELP: Record<RuleKind, string> = {
  get requirements() {
    return tr("governance.gateapi.ogni_requisito_applicabile_all_applicazione");
  },
  get vulnerabilities() {
    return tr("governance.gateapi.nessuna_cve_oltre_la_soglia");
  },
  get change_approved() {
    return tr("governance.gateapi.la_richiesta_collegata_al_change");
  },
  get window() {
    return tr("governance.gateapi.si_rilascia_solo_nei_giorni");
  },
  get checks() {
    return tr("governance.gateapi.i_controlli_scelti_sono_superati");
  },
  get tests() {
    return tr("altro.alm.gate.help");
  },
  get code_quality() {
    return tr("altro.sonar.gate.help");
  },
  get acceptance() {
    return tr("test.gate.help");
  },
  get security_test() {
    return tr("governance.gateapi.test_di_sicurezza_aiuto");
  },
  get condition() {
    return tr("governance.gateapi.una_condizione_sui_dati_dell");
  },
};

/** Nome leggibile di un controllo della pipeline (gli stessi della politica); i nomi sconosciuti restano com'sono. */
const CHECK_LABELS: Record<string, string> = {
  get test() {
    return tr("governance.gateapi.test_automatici");
  },
  get tests() {
    return tr("governance.gateapi.test_automatici");
  },
  get unit() {
    return tr("governance.gateapi.test_automatici");
  },
  get lint() {
    return tr("governance.gateapi.qualita_del_codice");
  },
  get secrets() {
    return tr("governance.gateapi.segreti_nel_codice");
  },
  get dependencies() {
    return tr("governance.gateapi.dipendenze_vulnerabili");
  },
  get cves() {
    return tr("governance.gateapi.dipendenze_vulnerabili");
  },
  get cve() {
    return tr("governance.gateapi.dipendenze_vulnerabili");
  },
  get sca() {
    return tr("governance.gateapi.dipendenze_vulnerabili");
  },
  get sast() {
    return tr("governance.gateapi.analisi_statica_della_sicurezza");
  },
  get image() {
    return tr("governance.gateapi.immagine_del_container");
  },
  get container() {
    return tr("governance.gateapi.immagine_del_container");
  },
};
export const checkLabel = (name: string): string => CHECK_LABELS[name.toLowerCase()] ?? name;
