// I dati di un grafico: ognuno conta solo ciò che può aprire (server: internal/api/home/charts.go).
import { call } from "../http";
import { chartQuery, type ChartMeasure, type ChartSpec } from "../lib/charts";

/** La parte e l'intero di una percentuale: centesimi, minuti o quanti sono. */
export type Share = { part?: number; whole?: number };
export type ChartGroup = Share & { key: string; label: string; value: number; count: number };
export type ChartItem = {
  id: string;
  ref: string;
  title: string;
  note: string;
  value: number;
  /** La fine di un progetto o il giorno di un rilascio (AAAA-MM-GG). */
  day?: string;
  /** La scheda di un rilascio. */
  page?: string;
};
export type ChartData = Share & {
  groups: ChartGroup[];
  total: number;
  count: number;
  items: ChartItem[];
  /** Quante voci ha il gruppo scelto (tutte, senza scelta): `items` ne elenca al massimo 50. */
  item_count: number;
  /** Le unità, le applicazioni, i programmi o i team a cui ci si può limitare. */
  filters: { key: string; label: string }[];
  /** Una voce può stare in più gruppi: la somma dei gruppi supera il totale. */
  overlap: boolean;
  /** Di chi sono le ore contate. */
  scope?: "all" | "team" | "own";
  /** Le misure di questa fonte che chi guarda non può leggere. */
  locked?: ChartMeasure[];
  /** Le voci erano troppe: le più piccole non sono contate. */
  partial?: boolean;
  /** I minuti senza tariffa, che il costo non comprende. */
  unpriced?: number;
};

export const chartsApi = {
  data: (spec: ChartSpec, pick?: string) =>
    call<ChartData>(
      "GET",
      `/charts/data?${chartQuery(spec)}${pick === undefined ? "" : `&pick=${encodeURIComponent(pick)}`}`,
    ),
};

/** La lettura di un grafico, con la stessa chiave ovunque: due riquadri uguali fanno una chiamata sola. */
/** Il grafico con le scelte da cui nasce: mentre arriva il successivo si continua a disegnare con le sue. */
export type DrawnChart = ChartData & { of: ChartSpec };

export const chartQueryOptions = (spec: ChartSpec, pick?: string) => ({
  queryKey: ["charts", chartQuery(spec), pick ?? null],
  queryFn: async (): Promise<DrawnChart> => ({ ...(await chartsApi.data(spec, pick)), of: spec }),
  staleTime: 30_000,
});
