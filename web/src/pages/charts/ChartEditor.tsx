// «Crea grafico» (/charts/new): che cosa contare, come dividerlo e come mostrarlo, con il risultato accanto. Le scelte
// stanno nell'indirizzo: indietro le annulla e il collegamento si può mandare a un collega, che conta il suo.
import { useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { chartQueryOptions, type ChartData } from "../../api/chartsApi";
import { ErrorNote, Loading, useExitWarning } from "../../components/ui";
import { csvText, downloadText } from "../../configHub/csvModels";
import { tr } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { change, fromSaved, isShare, normalize, sameChart } from "../../lib/charts";
import type { ChartSearch, ChartSpec } from "../../lib/charts";
import type { TabKey } from "../../lib/home";
import { useStateName } from "../../lib/stateLabels";
import { PageHeader } from "../../shell";
import { ChartItems } from "./ChartItems";
import { ChartView } from "./ChartView";
import { Controls, Sources } from "./Controls";
import { useSavedCharts } from "./data";
import { chartTitle, groupName, measureName, totalText } from "./labels";
import { SaveChart } from "./SaveChart";

type Props = { search: ChartSearch; onSearch: (s: ChartSearch) => void };

export function ChartEditor({ search, onSearch }: Props) {
  const t = useT();
  const navigate = useNavigate();
  const list = useSavedCharts(!!search.v);
  const saved = list.data?.find((v) => v.id === search.v);
  const mine = saved?.can_edit ? saved : undefined;
  const original = saved && fromSaved(saved);
  const spec = search.source || !original ? normalize(search) : original;
  const [pick, setPick] = useState<string>();
  const [saving, setSaving] = useState(false);
  const data = useQuery({
    ...chartQueryOptions(spec, pick),
    placeholderData: keepPreviousData,
    enabled: !list.isLoading,
  });
  const free = useExitWarning(!!mine && !!original && !sameChart(spec, original));
  const state = useStateName();
  const set = (patch: Partial<ChartSpec>) => {
    setPick(undefined);
    onSearch({ ...change(spec, patch), v: search.v, view: search.view });
  };
  // Mentre arriva il grafico nuovo resta disegnato il precedente, con i suoi nomi e le sue unità.
  const drawn = data.data ? { ...data.data.of, form: spec.form } : spec;
  const current = data.data?.of.source === spec.source ? data.data : undefined;
  const title = chartTitle(spec, data.data?.scope === "own");
  const group = data.data?.groups.find((g) => g.key === pick);
  const done = (place: TabKey | "") => {
    free();
    void navigate(place ? { to: "/home", search: { view: place } } : { to: "/charts" });
  };
  if (list.isLoading) return <Loading className="p-7" />;
  return (
    <>
      <PageHeader
        path={t("charts.mine")}
        title={t(mine ? "charts.edit" : "charts.create")}
        aiuto={t("charts.help")}
        actions={
          <>
            {!saving && (
              <Link to={search.view ? "/home" : "/charts"} className="btn btn-quiet no-underline">
                {t("charts.cancel")}
              </Link>
            )}
            <button
              type="button"
              className="btn"
              disabled={!data.data?.count || data.isPlaceholderData}
              onClick={() => data.data && exportData(spec, data.data, state)}
            >
              {t("charts.export")}
            </button>
            {!saving && (
              <button type="button" className="btn btn-primary" disabled={!data.data} onClick={() => setSaving(true)}>
                {t(saved && !mine ? "charts.saveCopy" : "charts.save")}
              </button>
            )}
          </>
        }
      />
      {saving && (
        <SaveChart
          spec={spec}
          saved={mine}
          name={saved?.name ?? title}
          view={search.view}
          onSaved={done}
          onClose={() => setSaving(false)}
        />
      )}
      <div className="flex min-w-0 flex-col gap-6 px-4 pt-2 pb-24 md:px-7">
        {search.v && !saved && !list.error && <p className="m-0 text-muted">{t("charts.gone")}</p>}
        {saved && !mine && <p className="m-0 text-muted">{t("charts.notYours", { name: saved.owner_name ?? "" })}</p>}
        <Sources spec={spec} data={current} onChange={set} />
        <div className="grid min-w-0 grid-cols-1 gap-x-12 gap-y-7 md:grid-cols-[16rem_minmax(0,1fr)]">
          <Controls spec={spec} data={current} onChange={set} />
          <div className="flex min-w-0 flex-col gap-5" data-testid="chart-preview">
            <div>
              <h2 className="m-0 text-[20px] leading-tight font-bold">
                {chartTitle(drawn, data.data?.scope === "own")}
              </h2>
              {data.data && data.data.count > 0 && (
                <p className="m-0 mt-1 text-muted">
                  {totalText(drawn, data.data)}. {drawn.form !== "number" && t("charts.pickHint")}
                </p>
              )}
            </div>
            <ErrorNote error={data.error ?? list.error} />
            {data.isPending && <Loading rows={5} />}
            {data.data && (
              <ChartView
                spec={drawn}
                data={data.data}
                picked={pick}
                onPick={(k) => setPick((p) => (p === k ? undefined : k))}
              />
            )}
            {data.data && group && !data.isPlaceholderData && (
              <ChartItems spec={drawn} data={data.data} group={group} onClose={() => setPick(undefined)} />
            )}
          </div>
        </div>
      </div>
    </>
  );
}

/** Quanto vale nel foglio un'unità del server: i centesimi diventano euro, i minuti ore. */
const UNIT: Partial<Record<ChartSpec["measure"], number>> = {
  budget: 100,
  cost: 100,
  spent: 100,
  hours: 60,
  estimate: 60,
};

/** Il foglio di calcolo con i gruppi del grafico: numeri interi, senza unità, da sommare. */
function exportData(spec: ChartSpec, data: ChartData, state: (name: string) => string) {
  const { measure } = spec;
  const cell = (n: number, unit = 1) => String(Math.round((n / unit) * 100) / 100).replace(".", ",");
  const unit = UNIT[measure];
  // Le percentuali non si sommano: accanto ci sono le due quantità da cui nascono.
  const share = isShare(measure) ? (measure as "spent" | "failed" | "estimate") : undefined;
  downloadText(
    `${chartTitle(spec, data.scope === "own")}.csv`,
    csvText({
      file: "",
      header: [
        tr(`charts.by.${spec.by}`),
        measureName(spec) + (share ? " (%)" : ""),
        ...(share ? [tr(`charts.part.${share}`), tr(`charts.whole.${share}`)] : [tr(`charts.howMany.${spec.source}`)]),
      ],
      rows: data.groups.map((g) => [
        groupName(spec, g, state),
        cell(g.value, share ? 1 : unit),
        ...(share ? [cell(g.part ?? 0, unit), cell(g.whole ?? 0, unit)] : [String(g.count)]),
      ]),
    }),
  );
}
