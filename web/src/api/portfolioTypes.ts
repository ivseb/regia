import { type RankScope } from "./rankingTypes";
import { type RequestWindow } from "./planningTypes";

// Valutazione e priorità del portafoglio, governance.

export type ScaleLevel = { value: number; label: string };
export type Criterion = {
  key: string;
  name: string;
  description?: string;
  weight: number;
  direction: "higher_better" | "lower_better";
  scale: ScaleLevel[];
  suggest?: { when: string; value: number }[];
  suggest_fact?: string;
};
export type ScorecardDefinition = {
  name: string;
  description?: string;
  method: string;
  scorer_roles: string[];
  criteria: Criterion[];
};
export type ScorecardVersion = {
  id: string;
  key: string;
  version: number;
  status: "draft" | "published" | "superseded";
  type: string | null;
  notes: string;
  created_at: string;
  published_at: string | null;
  published_by: string | null;
  results: number;
  definition?: ScorecardDefinition;
};
export type Scorecard = {
  key: string;
  name: string;
  type: string | null;
  current: ScorecardVersion | null;
  draft: ScorecardVersion | null;
  versions: ScorecardVersion[];
  can_edit: boolean;
};
export type Vote = { value: number; note?: string };
export type ScoreResult = {
  id: string;
  version: number;
  version_id: string;
  values: Record<string, Vote>;
  total: number;
  comment: string;
  scored_by: string | null;
  scored_at: string;
};
export type Evaluation = {
  scorecard: ScorecardVersion | null;
  can_score: boolean;
  score: number | null;
  current: ScoreResult | null;
  current_definition?: ScorecardDefinition;
  stale: boolean;
  proposals: Record<string, { value: number; reason: string }>;
  /** Nomi leggibili dei dati citati dai motivi delle proposte (chiave → nome). */
  fact_names?: Record<string, string>;
  /** Nomi leggibili dei valori che sono codici, per gli stessi dati (chiave → codice → nome). */
  value_names?: Record<string, Record<string, string>>;
  history: ScoreResult[];
};
export type PortfolioSettings = {
  mandatory_first: boolean;
  budget_cents: number | null;
  estimate_basis: "low" | "mid" | "high";
  excluded_phases: string[];
  rank_roles: string[];
  updated_at: string | null;
  updated_by: string | null;
};
export type RankItem = {
  position: number;
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  is_mandatory: boolean;
  driver: string | null;
  regulatory_deadline: string | null;
  desired_date: string | null;
  estimate_low_cents: number | null;
  estimate_high_cents: number | null;
  estimate_cents: number | null;
  score: number | null;
  score_version: number | null;
  score_stale: boolean;
  value_per_cost: number | null;
  cumulative_cents: number;
  funded: boolean | null;
  pinned: boolean;
  pin_reason: string | null;
  pinned_by: string | null;
  pinned_at: string | null;
  can_move: boolean;
  /** L'esito nella campagna che decide per il portafoglio; assente se la richiesta non è in gara. */
  race?: RankRace;
};
export type RankRace = {
  outcome: "inside" | "over" | "not_now" | "paid";
  asked_cents: number;
  amount_cents: number;
  later_cents: number;
  paid_by?: string;
  note?: string;
};
/** La campagna aperta o chiusa che decide chi entra: con lei la graduatoria non ha una linea di taglio. */
export type RankCampaign = {
  id: string;
  title: string;
  fiscal_year: string;
  status: "open" | "closed";
  fund: string;
  envelope_cents: number | null;
  remaining_cents: number | null;
  inside_cents: number;
  inside_count: number;
  over_count: number;
  not_now_count: number;
  /** Si approva tutta insieme: la decisione manca ancora, o c'è già. */
  waits?: boolean;
  approved?: boolean;
};
export type Ranking = {
  campaign?: RankCampaign;
  items: RankItem[];
  settings: PortfolioSettings;
  budget_cents: number | null;
  total_cents: number;
  funded_cents: number;
  funded_count: number;
  cut: number | null;
  mandatory: number;
  can_admin: boolean;
  scorecard: { key: string; name: string; version: number } | null;
  // Da dove viene il budget: plafond o residuo di un esercizio, impostato a mano, assente.
  /** Presente quando la graduatoria è ristretta a un'area (e a un periodo). */
  scope?: RankScope;
  budget_source: {
    kind: "fiscal_year" | "manual" | "none" | "allocation";
    fiscal_year?: string;
    basis?: "envelope" | "residual";
    suggested: { id: string; name: string; envelope_cents: number } | null;
  };
};

// Cabina di portafoglio: graduatoria, plafond, capacità dei team, roadmap e scenari in una chiamata.
export type ControlRoomRow = {
  sponsor: string;
  unit: string;
  risk: ("late" | "unplanned" | "no_estimate" | "no_score")[];
  efforts: { team_id: string; days: number; weeks: number[] }[];
};
export type ControlRoomCeiling = {
  id: string;
  name: string;
  envelope_cents: number;
  allocated_cents: number;
  residual_cents: number;
  linked: boolean;
  basis: "envelope" | "residual";
};
export type ControlRoomTeam = { id: string; name: string; capacity: number[]; base: number[] };
export type SavedSimulation = {
  request: string;
  offset: number;
  overload: number;
  before: number;
  outside: number;
  conflicts: number;
  affected: number;
  dates: Record<string, string>;
};
export type PortfolioScenario = {
  simulation?: SavedSimulation;
  id: string;
  name: string;
  cut: number;
  budget_cents: number | null;
  item_keys: string[];
  created_by: string | null;
  created_at: string;
};
export type Cabina = {
  dependencies?: Record<string, string[]>;
  release_dates?: Record<string, string>;
  actual?: Record<string, string>;
  ranking: Ranking;
  budget_origin: "allocation" | "fiscal_year" | "ceiling" | "simulation" | "manual" | "none" | "area_none";
  ceiling: ControlRoomCeiling | null;
  rows: Record<string, ControlRoomRow>;
  windows: Record<string, RequestWindow>;
  weeks: string[];
  teams: ControlRoomTeam[];
  scenarios: PortfolioScenario[];
};
