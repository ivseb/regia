// «Crea grafico» (/charts/new): che cosa contare, come dividerlo e come mostrarlo, con il risultato accanto. Le scelte
// stanno nell'indirizzo: indietro le annulla e il collegamento si può mandare a un collega, che conta il suo.
import { useState, type ReactNode } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { chartQueryOptions, type ChartData } from "../../api/chartsApi";
import { ErrorNote, Loading, useExitWarning } from "../../components/ui";
import { Select } from "../../components/select";
import { csvText, downloadText } from "../../configHub/csvModels";
import { tr } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { change, fromSaved, normalize, OPTIONS, sameChart, SOURCES, FORMS } from "../../lib/charts";
import type { ChartSearch, ChartSpec } from "../../lib/charts";
import type { TabKey } from "../../lib/home";
import { useStateName } from "../../lib/stateLabels";
import { moduleOn } from "../../modules";
import { PageHeader, useMe } from "../../shell";
import { ChartItems } from "./ChartItems";
import { ChartView } from "./ChartView";
import { Choices } from "./Choices";
import { useSavedCharts } from "./data";
import { chartTitle, countText, groupName, measureName } from "./labels";
import { SaveChart } from "./SaveChart";

type Props = { search: ChartSearch; onSearch: (s: ChartSearch) => void };

export function ChartEditor({ search, onSearch }: Props) {
  const t = useT();
  const navigate = useNavigate();
  const me = useMe().data;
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
  const sources = SOURCES.filter((s) => s === spec.source || moduleOn(me, s === "requests" ? "demand" : "devsecops"));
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
              disabled={!data.data?.count}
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
          name={saved?.name ?? chartTitle(spec)}
          view={search.view}
          onSaved={done}
          onClose={() => setSaving(false)}
        />
      )}
      <div className="flex min-w-0 flex-col gap-6 px-4 pt-2 pb-24 md:px-7">
        {search.v && !saved && !list.error && <p className="m-0 text-muted">{t("charts.gone")}</p>}
        {saved && !mine && <p className="m-0 text-muted">{t("charts.notYours", { name: saved.owner_name ?? "" })}</p>}
        <div className="flex min-w-0 flex-wrap items-end gap-x-5 gap-y-3 border-b border-hair pb-4">
          <Labeled label={t("charts.from")}>
            <Select
              className="field"
              aria-label={t("charts.from")}
              value={spec.source}
              onChange={(e) => set({ source: e.target.value as ChartSpec["source"] })}
            >
              {sources.map((s) => (
                <option key={s} value={s}>
                  {t(`charts.source.${s}`)}
                </option>
              ))}
            </Select>
          </Labeled>
          <Labeled label={t(`charts.filter.${spec.source}`)}>
            <Select
              className="field"
              aria-label={t(`charts.filter.${spec.source}`)}
              value={spec.filter ?? "all"}
              onChange={(e) => set({ filter: e.target.value === "all" ? undefined : e.target.value })}
            >
              <option value="all">{t(`charts.filterAll.${spec.source}`)}</option>
              {(data.data?.filters ?? []).map((f) => (
                <option key={f.key} value={f.key}>
                  {f.label}
                </option>
              ))}
            </Select>
          </Labeled>
        </div>
        <div className="grid min-w-0 grid-cols-1 gap-x-12 gap-y-7 md:grid-cols-[16rem_minmax(0,1fr)]">
          <Controls spec={spec} onChange={set} />
          <div className="flex min-w-0 flex-col gap-5" data-testid="chart-preview">
            <div>
              <h2 className="m-0 text-[20px] leading-tight font-bold">{chartTitle(spec)}</h2>
              {data.data && data.data.count > 0 && (
                <p className="m-0 mt-1 text-muted">
                  {countText(spec, data.data.count)}. {spec.form !== "number" && t("charts.pickHint")}
                </p>
              )}
            </div>
            <ErrorNote error={data.error ?? list.error} />
            {data.isPending && <Loading rows={5} />}
            {data.data && (
              <ChartView
                spec={spec}
                data={data.data}
                picked={pick}
                onPick={(k) => setPick((p) => (p === k ? undefined : k))}
              />
            )}
            {data.data && group && !data.isPlaceholderData && (
              <ChartItems
                spec={spec}
                data={data.data}
                group={groupName(spec, group, state)}
                onClose={() => setPick(undefined)}
              />
            )}
          </div>
        </div>
      </div>
    </>
  );
}

function Labeled({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-[0_1_260px] flex-col gap-1 max-sm:flex-[1_1_100%]">
      <span className="text-[14px] font-semibold">{label}</span>
      {children}
    </div>
  );
}

function Controls({ spec, onChange }: { spec: ChartSpec; onChange: (p: Partial<ChartSpec>) => void }) {
  const t = useT();
  const { measures, by } = OPTIONS[spec.source];
  return (
    <div className="flex min-w-0 flex-col gap-6">
      <Choices
        wide
        title={t("charts.what")}
        value={spec.measure}
        options={measures.map((m) => ({ value: m, label: measureName({ source: spec.source, measure: m }) }))}
        onChange={(measure) => onChange({ measure })}
      />
      <Choices
        title={t("charts.split")}
        value={spec.by}
        options={by.map((b) => ({ value: b, label: t(`charts.by.${b}`) }))}
        onChange={(b) => onChange({ by: b })}
      />
      <Choices
        title={t("charts.show")}
        value={spec.form}
        options={FORMS.map((f) => ({
          value: f,
          label: t(`charts.form.${f}`),
          disabled: f === "line" && spec.by !== "month",
        }))}
        onChange={(form) => onChange({ form })}
        note={spec.by === "month" ? undefined : t("charts.lineHint")}
      />
    </div>
  );
}

/** Il foglio di calcolo con i gruppi del grafico: numeri interi, senza unità, da sommare. */
function exportData(spec: ChartSpec, data: ChartData, state: (name: string) => string) {
  const cell = (n: number) => String(spec.measure === "budget" ? n / 100 : n).replace(".", ",");
  downloadText(
    `${chartTitle(spec)}.csv`,
    csvText({
      file: "",
      header: [tr(`charts.by.${spec.by}`), measureName(spec), measureName({ source: spec.source, measure: "count" })],
      rows: data.groups.map((g) => [groupName(spec, g, state), cell(g.value), String(g.count)]),
    }),
  );
}
