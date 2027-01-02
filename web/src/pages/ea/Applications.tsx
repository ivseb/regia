// L'elenco delle applicazioni, per chi preferisce cercare invece di guardare la mappa. Chi legge tutta l'organizzazione
// filtra, ordina e raggruppa; gli altri hanno le sole applicazioni che possono vedere, a pagine.
import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { canReadMap, eaApi } from "../../api/eaApi";
import { Pages, usePages } from "../../components/Pages";
import { Select } from "../../components/select";
import { critLabel, useCriticalityLabels } from "../../lib/criticality";
import { ErrorNote, Loading } from "../../components/ui";
import type { Key } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { useDebounced } from "../../lib/useDebounced";
import { useMe } from "../../shell";
import {
  ROW_FILTERS,
  ROW_GROUPS,
  ROW_ORDERS,
  applicationRow,
  filterRows,
  graphRows,
  groupRows,
  groupsInPage,
  orderRows,
  searchRows,
  type RowFilter,
  type RowGroup,
  type RowOrder,
} from "./catalogModel";
import { CatalogTable } from "./CatalogTable";
import { adjacency } from "./graphModel";
import { ImportCSV, NewApplication } from "./NewApplication";

export function Applications({ canWrite, create }: { canWrite: boolean; create?: boolean }) {
  const everything = canReadMap(useMe().data?.active_tenant?.permissions ?? []);
  const start = canWrite && (
    <div className="flex flex-wrap items-start gap-3">
      <NewApplication open={create} />
      <ImportCSV />
    </div>
  );
  return everything ? <Catalog start={start} canWrite={canWrite} /> : <Visible start={start} canWrite={canWrite} />;
}

type ListProps = { start: React.ReactNode; canWrite: boolean };

/** Senza applicazioni non c'è niente da cercare né una tabella da leggere: si dice da dove si comincia. */
function Empty({ start, canWrite }: ListProps) {
  const t = useT();
  return (
    <>
      <p className="m-0 max-w-3xl" data-testid="catalog-start">
        {t("ea.first.why.catalog")} {t(canWrite ? "ea.first.catalogStart" : "ea.first.ask")}
      </p>
      {start}
    </>
  );
}

function SearchField({ value, onChange, hint }: { value: string; onChange: (v: string) => void; hint: string }) {
  const t = useT();
  return (
    <label className="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
      <span className="label">{t("governance.risks.cerca")}</span>
      <input className="field" value={value} onChange={(e) => onChange(e.target.value)} placeholder={hint} />
    </label>
  );
}

function Catalog({ start, canWrite }: ListProps) {
  const t = useT();
  useCriticalityLabels();
  const graph = useQuery({ queryKey: ["ea", "graph"], queryFn: eaApi.graph, staleTime: 30_000 });
  const about = useQuery({ queryKey: ["ea", "landscape"], queryFn: eaApi.landscape, staleTime: 30_000 });
  const [text, setText] = useState("");
  const [filter, setFilter] = useState<RowFilter | "">("");
  const [group, setGroup] = useState<RowGroup>("none");
  const [order, setOrder] = useState<RowOrder>("importance");
  const [today] = useState(() => new Date().toISOString().slice(0, 10));
  const rows = useMemo(() => {
    const g = graph.data;
    if (!g || !about.data) return null;
    return graphRows(g, new Map(about.data.items.map((a) => [a.id, a])), adjacency(g.edges, g.edge_types));
  }, [graph.data, about.data]);
  const found = useMemo(
    () => orderRows(searchRows(filterRows(rows ?? [], filter, today), text), order),
    [rows, filter, today, text, order],
  );
  // Si raggruppa tutto e poi si taglia: il numero accanto al gruppo è di tutto il gruppo, non della pagina.
  const groups = useMemo(() => groupRows(found, group, t("ea.catalog.ungrouped")), [found, group, t]);
  const slice = usePages(
    groups.flatMap((g) => g.rows),
    JSON.stringify([text, filter, order, group]),
    50,
  );
  if (!rows)
    return graph.error || about.error ? (
      <ErrorNote error={graph.error ?? about.error} />
    ) : (
      <Loading className="text-muted" />
    );
  if (rows.length === 0) return <Empty start={start} canWrite={canWrite} />;
  // Si offrono solo le domande che hanno una risposta: un filtro a zero sarebbe un vicolo cieco.
  const chips = ROW_FILTERS.map((f) => [f, filterRows(rows, f, today).length] as const).filter(([, n]) => n > 0);
  // Se l'azienda ha dato un altro nome alla criticità più alta, il filtro usa quello.
  const named = critLabel("critical", "");
  const chip = (f: RowFilter | "", n: number) => (
    <button
      key={f}
      type="button"
      aria-pressed={filter === f}
      className="btn touch-44 aria-pressed:border-accent aria-pressed:bg-sel"
      onClick={() => setFilter(filter === f ? "" : f)}
    >
      {f === "critical" && named
        ? t("ea.catalog.filter.criticalNamed", { count: n, name: named })
        : t(`ea.catalog.filter.${f || "all"}` as Key, { count: n })}
    </button>
  );
  return (
    <>
      {start}
      <div className="flex flex-wrap gap-2" role="group" aria-label={t("ea.landscape.filters")}>
        {chip("", filterRows(rows, "", today).length)}
        {chips.map(([f, n]) => chip(f, n))}
      </div>
      <div className="flex flex-wrap items-end gap-3">
        <SearchField value={text} onChange={setText} hint={t("ea.catalog.searchHint")} />
        <Pick
          label={t("ea.catalog.groupBy")}
          value={group}
          options={ROW_GROUPS.map((k) => [k, t(`ea.catalog.group.${k}`)])}
          onChange={(k) => setGroup(k as typeof group)}
        />
        <Pick
          label={t("ea.catalog.first")}
          value={order}
          options={ROW_ORDERS.map((k) => [k, t(`ea.catalog.order.${k}`)])}
          onChange={(k) => setOrder(k as typeof order)}
        />
      </div>
      {slice.controls}
      {found.length === 0 ? (
        <p className="m-0 text-muted">{t("ea.catalog.noMatch")}</p>
      ) : (
        <CatalogTable groups={groupsInPage(groups, slice.start, slice.items.length)} />
      )}
    </>
  );
}

function Pick({ label, value, options, onChange }: PickProps) {
  return (
    <label className="flex w-48 max-w-full flex-col gap-1">
      <span className="label">{label}</span>
      <Select className="field" value={value} onChange={(e) => onChange(e.target.value)}>
        {options.map(([k, name]) => (
          <option key={k} value={k}>
            {name}
          </option>
        ))}
      </Select>
    </label>
  );
}
type PickProps = { label: string; value: string; options: [string, string][]; onChange: (v: string) => void };

/** Le sole applicazioni che chi guarda può vedere: le cerca e le impagina il server. */
function Visible({ start, canWrite }: ListProps) {
  const t = useT();
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const needle = useDebounced(search.trim(), 200);
  const apps = useQuery({
    queryKey: ["applications", needle, "catalog", page],
    queryFn: () => api.applicationsCatalog(needle, page),
  });
  const items = apps.data?.items;
  if (!search && !needle && page === 0 && items?.length === 0) return <Empty start={start} canWrite={canWrite} />;
  return (
    <>
      <SearchField
        value={search}
        onChange={(v) => (setPage(0), setSearch(v))}
        hint={t("ea.catalog.searchHintVisible")}
      />
      {start}
      <ErrorNote error={apps.error} />
      <Pages page={page} change={setPage} busy={apps.isFetching} more={!!apps.data?.more} />
      {items?.length === 0 && <p className="m-0 text-muted">{t("ea.catalog.noMatch")}</p>}
      {!!items?.length && (
        <CatalogTable groups={[{ name: "", rows: items.map(applicationRow), total: items.length }]} />
      )}
    </>
  );
}
