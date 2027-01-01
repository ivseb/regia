// Indicatori configurabili e monitoraggio per eccezione. Server: internal/api/report/indicators.go.
import { call, q } from "./";
import type { AreaSignal, PortfolioProject, Signals } from "./projectsApi";

export type IndStatus = "ok" | "warn" | "alert" | "nodata";
export type IndAggregate = "ratio" | "count" | "avg" | "max";
export type IndUnit = "percent" | "count" | "days";
export type IndPeriod = "month" | "quarter" | "year" | "rolling_30" | "rolling_90" | "now";
export type IndDirection = "higher_better" | "lower_better";

export type MeasureRef = { measure: string; params: Record<string, unknown> };

export type IndValue = {
  period_start: string;
  period_end: string;
  /** Il valore della scomposizione; null per il totale. «_none» = elementi senza valore nel campo. */
  breakdown_value: string | null;
  numerator: number | null;
  denominator: number | null;
  value: number | null;
  status: IndStatus;
  /** Perché manca il dato: measure_missing, incomplete, denominator_zero, no_data, error. */
  note: string;
  detail: { count?: number; avg?: number; max?: number };
  computed_at: string;
};

export type Indicator = {
  id: string;
  key: string;
  name: string;
  description: string;
  /** L'area di lavoro che riguarda (WORK_AREAS); vuota = tutti. */
  area: string;
  numerator: MeasureRef;
  denominator: MeasureRef | null;
  aggregate: IndAggregate;
  unit: IndUnit;
  period: IndPeriod;
  target: number | null;
  direction: IndDirection;
  warn: number | null;
  alert: number | null;
  breakdown: { field: string } | null;
  source: string;
  enabled: boolean;
  starter: boolean;
  created_at: string;
  current: IndValue | null;
  history: IndValue[];
  parts: IndValue[];
  /** Parametri ancora da completare e misure che il catalogo non ha. */
  missing: { measure: string; param: string }[];
  unavailable: string[];
};

export type IndicatorInput = Partial<{
  key: string;
  name: string;
  description: string;
  area: string;
  numerator: MeasureRef;
  denominator: MeasureRef;
  aggregate: IndAggregate;
  unit: IndUnit;
  period: IndPeriod;
  target: number;
  clear_target: boolean;
  direction: IndDirection;
  warn: number;
  clear_warn: boolean;
  alert: number;
  clear_alert: boolean;
  breakdown: { field: string };
  clear_breakdown: boolean;
  source: string;
  enabled: boolean;
}>;

export type MeasureParam = {
  key: string;
  kind: "text" | "number" | "bool" | "enum" | "enum_list" | "review_type" | "query";
  options?: string[];
  default?: unknown;
};

export type Catalog = {
  measures: { name: string; params: MeasureParam[]; breakdown: boolean; stock: boolean }[];
  review_types: { key: string; name: string }[];
  fields: { key: string; name: string }[];
  aggregates: IndAggregate[];
  units: IndUnit[];
  periods: IndPeriod[];
  directions: IndDirection[];
};

export type Ambito = "schedule" | "budget" | "scope" | "quality";

/** Un progetto del portafoglio con il semaforo di qualità e gli ambiti fuori tolleranza. */
export type MonitoredProject = Omit<PortfolioProject, "signals"> & {
  signals: Signals & { quality: AreaSignal };
  quality_reasons: string[];
  out: Ambito[];
};

export type Monitoring = {
  indicators: Indicator[];
  projects: MonitoredProject[];
  budgets: Omit<MonitoredProject, "out">[];
  projects_total: number;
};

export type IndicatorList = { items: Indicator[]; can_configure: boolean; starter_missing: number };
export type IndicatorSummary = Record<"alert" | "warn" | "ok" | "nodata" | "total" | "off_threshold", number> & {
  /** La persona ha almeno un progetto da seguire. */
  projects: boolean;
  can_configure: boolean;
};

export const indicatorsApi = {
  /** Quelli che riguardano il lavoro della persona. */
  list: () => call<IndicatorList>("GET", "/indicators"),
  /** Tutti, per chi li configura. */
  all: () => call<IndicatorList>("GET", "/indicators?scope=all"),
  get: (id: string) => call<Indicator>("GET", `/indicators/${q(id)}`),
  catalog: () => call<Catalog>("GET", "/indicators/catalog"),
  summary: () => call<IndicatorSummary>("GET", "/indicators/summary"),
  create: (b: IndicatorInput & { key: string; name: string }) => call<Indicator>("POST", "/indicators", b),
  update: (id: string, b: IndicatorInput) => call<Indicator>("PATCH", `/indicators/${q(id)}`, b),
  remove: (id: string) => call<void>("DELETE", `/indicators/${q(id)}`),
  compute: (id: string) => call<Indicator>("POST", `/indicators/${q(id)}/compute`),
  starter: () => call<{ added: string[]; skipped: number }>("POST", "/indicators/starter"),
  quality: () => call<{ quality_blockers_max: number; can_configure: boolean }>("GET", "/indicators/quality-settings"),
  saveQuality: (n: number) =>
    call<{ quality_blockers_max: number }>("PUT", "/indicators/quality-settings", { quality_blockers_max: n }),
  monitoring: () => call<Monitoring>("GET", "/monitoring"),
};
