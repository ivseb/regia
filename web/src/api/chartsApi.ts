// I dati di un grafico: ognuno conta solo ciò che può aprire (server: internal/api/home/charts.go).
import { call } from "../http";
import { chartQuery, type ChartSpec } from "../lib/charts";

export type ChartGroup = { key: string; label: string; value: number; count: number };
export type ChartItem = { id: string; ref: string; title: string; note: string; value: number };
export type ChartData = {
  groups: ChartGroup[];
  total: number;
  count: number;
  items: ChartItem[];
  /** Quante voci ha il gruppo scelto (tutte, senza scelta): `items` ne elenca al massimo 50. */
  item_count: number;
  /** Le unità o le applicazioni a cui ci si può limitare. */
  filters: { key: string; label: string }[];
  /** Una voce può stare in più gruppi: la somma dei gruppi supera il totale. */
  overlap: boolean;
};

export const chartsApi = {
  data: (spec: ChartSpec, pick?: string) =>
    call<ChartData>(
      "GET",
      `/charts/data?${chartQuery(spec)}${pick === undefined ? "" : `&pick=${encodeURIComponent(pick)}`}`,
    ),
};

/** La lettura di un grafico, con la stessa chiave ovunque: due riquadri uguali fanno una chiamata sola. */
export const chartQueryOptions = (spec: ChartSpec, pick?: string) => ({
  queryKey: ["charts", chartQuery(spec), pick ?? null],
  queryFn: () => chartsApi.data(spec, pick),
  staleTime: 30_000,
});
