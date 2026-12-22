// Il cruscotto DevSecOps (GET /devsecops/dashboard, internal/modules/devsecops/metrics/dashboard.go): una riga per
// installazione. Filtri, somme e raggruppamenti si fanno qui, così un clic su un grafico aggiorna tutti gli altri.
import type { EnvColumn, Origine } from "../components/environments";

export type Coppia = { critical: number; high: number };
export type Gravita = Coppia & {
  medium: number;
  low: number;
  kev: number;
  fixable: number;
  image: Coppia;
  app: Coppia;
};
export type InstallationToday = {
  service_id: string;
  service: string;
  application_ref: string | null;
  application: string | null;
  origin: Origine;
  team_id: string | null;
  team: string | null;
  assets: string[];
  environment_id: string;
  environment: string;
  production: boolean;
  version: string;
  commit: string;
  since: string;
  release_id: string;
  change: string;
  change_title: string;
  requested_by: string;
  approved_by: string;
  checks: "ok" | "warn" | "exception" | "failed" | "none";
  runtimes: { name: string; version: string; end_of_support: string | null; unsupported: boolean }[];
  waiting: string;
  /** null: la versione che gira non è mai stata analizzata, che non vuol dire pulita. */
  today: Gravita | null;
  scanned_at: string | null;
  old_scan: boolean;
  at_release: Coppia | null;
  days: number;
  stale: boolean;
  versus: { version: string; same: boolean; known: boolean; added: number; fixed: number } | null;
  /** Critiche e alte a ogni istante di `points`; null: non girava o non era analizzata. */
  series: ([number, number] | null)[];
  week: Coppia & { known: boolean; blocking: boolean; stale: boolean };
};
export type Arrival = {
  service_id: string;
  environment: string;
  version: string;
  release_id: string;
  at: string;
  change: string;
  change_title: string;
};
export type Cruscotto = {
  points: string[];
  environments: EnvColumn[];
  assets: { ref: string; title: string }[];
  installs: InstallationToday[];
  releases: Arrival[];
  stale_days: number;
  scan_days: number;
  truncated: boolean;
};

export const PERIODI = [30, 90, 360] as const;
export type Periodo = (typeof PERIODI)[number];
export const SOLO = ["critical", "high", "controls", "stalled", "analysis"] as const;
export type Solo = (typeof SOLO)[number];
export type Gruppo = "area" | "asset" | "app";

/** I filtri della pagina. env assente: la produzione; «tutti»: ogni ambiente; altrimenti il nome. */
export type DashboardFilters = { asset?: string; area?: string; env?: string; app?: string; only?: Solo };

export const blocked = (x: InstallationToday) => x.checks === "failed" || x.checks === "exception";
export const daAnalizzare = (x: InstallationToday) => !x.today || x.old_scan;

const PROVA: Record<Solo, (x: InstallationToday) => boolean> = {
  critical: (x) => (x.today?.critical ?? 0) > 0,
  high: (x) => (x.today?.high ?? 0) > 0,
  controls: blocked,
  stalled: (x) => x.stale,
  analysis: daAnalizzare,
};

/** L'indirizzo della pagina: i filtri, come raggruppare la griglia e il periodo. */
export type DashboardSearch = DashboardFilters & { by?: Gruppo; days?: Periodo };

const inEnvironment = (x: InstallationToday, env?: string) =>
  !env ? x.production : env === "tutti" || x.environment === env;

/** Le installazioni del filtro. `senza`: i filtri da ignorare (un grafico non si restringe da solo). */
export function filtra(
  items: InstallationToday[],
  f: DashboardFilters,
  senza: (keyof DashboardFilters)[] = [],
): InstallationToday[] {
  const vale = (k: keyof DashboardFilters) => !senza.includes(k);
  return items.filter(
    (x) =>
      (!vale("env") || inEnvironment(x, f.env)) &&
      (!vale("asset") || !f.asset || x.assets.includes(f.asset)) &&
      (!vale("area") || !f.area || (x.team_id ?? "nessuna") === f.area) &&
      (!vale("app") || !f.app || (x.application_ref ?? x.service_id) === f.app) &&
      (!vale("only") || !f.only || PROVA[f.only](x)),
  );
}

export type Somma = Coppia & { n: number; analyzed: number };
export function somma(items: InstallationToday[]): Somma {
  const out: Somma = { critical: 0, high: 0, n: items.length, analyzed: 0 };
  for (const x of items) {
    if (!x.today) continue;
    out.analyzed++;
    out.critical += x.today.critical;
    out.high += x.today.high;
  }
  return out;
}

/** L'andamento: critiche e alte a ogni istante, e quante installazioni erano analizzate allora. Nessuna: null. */
export function andamento(
  items: InstallationToday[],
  n: number,
): ({ critical: number; high: number; analyzed: number } | null)[] {
  return Array.from({ length: n }, (_, i) => {
    const v = items.map((x) => x.series[i]).filter((s) => !!s);
    return v.length === 0
      ? null
      : { critical: v.reduce((a, s) => a + s[0], 0), high: v.reduce((a, s) => a + s[1], 0), analyzed: v.length };
  });
}

/**
 * La differenza con sette giorni fa, solo sulle installazioni analizzate sia allora sia oggi: un servizio collegato
 * ieri non è un peggioramento. null: non c'è niente di confrontabile.
 */
export function weeklyCompliance(
  items: InstallationToday[],
  che: "critical" | "high",
): { diff: number; su: number } | null {
  const v = items.filter((x) => x.week.known && x.today);
  return v.length === 0 ? null : { diff: v.reduce((a, x) => a + (x.today?.[che] ?? 0) - x.week[che], 0), su: v.length };
}

/** Quanti servizi (non installazioni) soddisfano la condizione. */
export const servizi = (items: InstallationToday[], se: (x: InstallationToday) => boolean): number =>
  new Set(items.filter(se).map((x) => x.service_id)).size;

export type GroupRow = { key: string; title: string; items: InstallationToday[] };
/** I gruppi della griglia; un'applicazione può stare in più asset. Prima chi ha più critiche, poi più alte. */
export function gruppi(
  items: InstallationToday[],
  per: Gruppo,
  assets: { ref: string; title: string }[],
  nessuno: string,
): GroupRow[] {
  const by = new Map<string, GroupRow>();
  const add = (key: string, title: string, x: InstallationToday) => {
    const g = by.get(key) ?? { key, title, items: [] };
    g.items.push(x);
    by.set(key, g);
  };
  const nomi = new Map(assets.map((a) => [a.ref, a.title]));
  for (const x of items) {
    if (per === "area") add(x.team_id ?? "nessuna", x.team ?? nessuno, x);
    else if (per === "app") add(x.application_ref ?? x.service_id, x.application ?? x.service, x);
    else if (x.assets.length === 0) add("", nessuno, x);
    else for (const a of x.assets) add(a, nomi.get(a) ?? a, x);
  }
  return [...by.values()].sort((a, b) => worst(somma(a.items), somma(b.items)) || a.title.localeCompare(b.title));
}

const worst = (a: Coppia, b: Coppia) => b.critical - a.critical || b.high - a.high;
const zero: Coppia = { critical: 0, high: 0 };
/** Dalla più grave; a pari numeri prima chi non è mai stato analizzato, poi per nome. */
export const perGravita = (a: InstallationToday, b: InstallationToday): number =>
  worst(a.today ?? zero, b.today ?? zero) ||
  Number(!!a.today) - Number(!!b.today) ||
  a.service.localeCompare(b.service) ||
  a.environment.localeCompare(b.environment);

export type ExitTogether = { key: string; change: string; title: string; at: string; items: Arrival[] };
/** Gli arrivi raggruppati per change: i servizi usciti insieme stanno insieme. Senza change, uno per uno. */
export function perChange(items: Arrival[]): ExitTogether[] {
  const by = new Map<string, ExitTogether>();
  for (const r of items) {
    const key = r.change ? `c:${r.change}` : `r:${r.release_id || `${r.service_id} ${r.version}`}`;
    const g = by.get(key) ?? { key, change: r.change, title: r.change_title, at: r.at, items: [] };
    g.items.push(r);
    by.set(key, g);
  }
  return [...by.values()];
}

/** Quanti arrivi in ogni intervallo tra un istante e il successivo. */
export function byInterval(items: Arrival[], points: string[]): number[] {
  const t = points.map((p) => new Date(p).getTime());
  const out = t.map(() => 0);
  for (const r of items) {
    const at = new Date(r.at).getTime();
    const i = t.findIndex((x) => at <= x);
    if (i >= 0) out[i]++;
    else if (out.length > 0) out[out.length - 1]++;
  }
  return out;
}

/** Il massimo dell'asse, arrotondato a un numero facile da leggere. */
export function ceiling(max: number): number {
  if (max <= 4) return 4;
  const p = 10 ** Math.floor(Math.log10(max));
  return [1, 2, 4, 5, 10].map((k) => k * p).find((v) => v >= max) ?? max;
}
