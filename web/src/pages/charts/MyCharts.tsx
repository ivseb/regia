// «I miei grafici» (/charts): i grafici fatti e quelli condivisi, dove stanno nella pagina iniziale e che cosa farne.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { homeApi, type Home } from "../../api/homeApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fromSaved } from "../../lib/charts";
import { placesOf } from "../../lib/home";
import { PageHeader } from "../../shell";
import { viewsApi, type SavedView } from "../../views/viewsApi";
import { CHARTS_PAGE, useSavedCharts } from "./data";
import { chartTitle } from "./labels";

export function MyCharts() {
  const t = useT();
  const qc = useQueryClient();
  const list = useSavedCharts();
  const home = useQuery({ queryKey: ["home"], queryFn: homeApi.get });
  const remove = useMutation({
    mutationFn: viewsApi.remove,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["views", CHARTS_PAGE] }),
  });
  const ask = (v: SavedView) => {
    const text = t(v.scope === "private" ? "charts.deleteAsk" : "charts.deleteAskShared", { name: v.name });
    if (window.confirm(text)) remove.mutate(v.id);
  };
  const items = list.data ?? [];
  return (
    <>
      <PageHeader
        path={t("todo.nav.section")}
        title={t("charts.mine")}
        aiuto={t("charts.mineHelp")}
        actions={
          <Link to="/charts/new" className="btn btn-primary no-underline">
            {t("charts.create")}
          </Link>
        }
      />
      <div className="flex max-w-5xl min-w-0 flex-col gap-3 px-4 pt-2 pb-24 md:px-7">
        <ErrorNote error={list.error ?? remove.error} />
        {list.isPending && <Loading rows={4} />}
        {list.data && items.length === 0 && <p className="m-0 max-w-2xl text-[16px]">{t("charts.empty")}</p>}
        <ul className="m-0 flex list-none flex-col p-0" data-testid="my-charts">
          {items.map((v) => (
            <ChartRow key={v.id} v={v} home={home.data} busy={remove.isPending} onDelete={() => ask(v)} />
          ))}
        </ul>
      </div>
    </>
  );
}

function ChartRow({ v, home, busy, onDelete }: { v: SavedView; home?: Home; busy: boolean; onDelete: () => void }) {
  const t = useT();
  const title = chartTitle(fromSaved(v));
  const places = home ? placesOf(home, v.id) : [];
  const facts = [
    title !== v.name && title,
    v.mine ? shared(v, t) : t("charts.sharedBy", { name: v.owner_name ?? "" }),
    places.length > 0 && t("charts.on", { list: places.map((k) => t(`home.tab.${k}`)).join(", ") }),
  ].filter((x): x is string => !!x);
  return (
    <li className="flex min-w-0 flex-wrap items-center justify-between gap-x-6 gap-y-2 border-b border-hair py-3.5">
      <span className="flex min-w-0 flex-[1_1_320px] flex-col gap-0.5">
        <Link
          to="/charts/new"
          search={{ v: v.id }}
          className="text-[16px] font-semibold text-accent [overflow-wrap:anywhere]"
        >
          {v.name}
        </Link>
        <span className="text-[13.5px] text-muted">{facts.join(" · ")}</span>
      </span>
      <span className="flex gap-2">
        <Link to="/charts/new" search={{ v: v.id }} className="btn no-underline">
          {t(v.can_edit ? "charts.modify" : "charts.copy")}
        </Link>
        {v.can_edit && (
          <button type="button" className="btn btn-quiet" disabled={busy} onClick={onDelete}>
            {t("charts.delete")}
          </button>
        )}
      </span>
    </li>
  );
}

function shared(v: SavedView, t: ReturnType<typeof useT>) {
  if (v.scope === "group") return t("charts.scope.group", { name: v.group_name ?? "" });
  return t(`charts.scope.${v.scope}`);
}
