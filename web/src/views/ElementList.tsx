// Lista di elementi con barra della query, filtri visuali, viste salvate e tabella generica
// (piano, passo 16). Lo stato sta nell'indirizzo della pagina: `q` (query), `v` (vista
// salvata), `g` (raggruppamento), `vista` (lista o tabella), `sel` (elemento in anteprima).
// Un indirizzo copiato apre la stessa lista con gli stessi filtri.
import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, ApiError, queryApi, type Element } from "../api";
import type { RefLabel } from "../api/fieldsApi";
import { useHeaderScope } from "../pages/programs/ScopePicker";
import { PageHeader, useMe } from "../shell";
import { QueryBar } from "../query";
import { ErrorNote } from "../components/ui";
import { ElementTable, type Selection, type TitleCell } from "./ElementTable";
import { FilterChips, fieldTitle } from "./FilterChips";
import { withoutPartAt } from "./filters";
import { ViewsBar } from "./ViewsBar";
import type { ListConfig } from "./lists";
import { viewsApi, type SavedView, type ViewKind, type ViewSettings } from "./viewsApi";
import { useTypeNames } from "../api/typesApi";
import { useT } from "../i18n/react";
import { hasEmptyState, EmptyList } from "./EmptyList";

import { listSearchString, type ListSearch } from "../routeSearch";

const NO_GROUP = "nessuno";
const QUERY_OPEN = "regia.liste.query";
const MAX_GROUPED = 1000;

type Layout = { cols: string[]; widths: Record<string, number> };

function loadLayout(key: string): Layout | null {
  try {
    const v = JSON.parse(localStorage.getItem(key) ?? "null");
    return v && Array.isArray(v.cols) ? { cols: v.cols, widths: v.widths ?? {} } : null;
  } catch {
    return null;
  }
}
function storeLayout(key: string, l: Layout) {
  try {
    localStorage.setItem(key, JSON.stringify(l));
  } catch {
    // Archiviazione non disponibile: la scelta vale fino al ricaricamento.
  }
}

const sameWidths = (a: Record<string, number>, b: Record<string, number>) => {
  const ka = Object.keys(a).filter((k) => a[k] !== b[k]);
  const kb = Object.keys(b).filter((k) => a[k] !== b[k]);
  return ka.length + kb.length === 0;
};

export function ElementList({
  config,
  search,
  onSearch,
  actions,
  renderTitle,
  renderList,
  detail,
  selection,
  hideHeader,
}: {
  config: ListConfig;
  search: ListSearch;
  onSearch: (s: ListSearch) => void;
  actions?: ReactNode;
  renderTitle?: TitleCell;
  /** Modalità "list" (se la pagina ne ha una propria); senza, c'è solo la tabella. */
  renderList?: (ctx: {
    items: Element[];
    labels: Record<string, RefLabel>;
    sel?: string;
    empty: boolean;
    query: string;
    onQuery: (q: string) => void;
  }) => ReactNode;
  /** Pannello di anteprima a destra. */
  detail?: ReactNode;
  selection?: Selection;
  hideHeader?: boolean;
}) {
  const t = useT();
  const page = config.page;
  const [viewTools, setViewTools] = useState(false);
  const me = useMe().data;
  const memberId = me?.active_tenant?.member_id ?? "";
  const perms = me?.active_tenant?.permissions ?? [];
  const isAdmin = perms.includes("*") || perms.includes("tenant.admin");

  // --- Vista attiva: quella nell'indirizzo, oppure la predefinita (mia, poi dell'organizzazione).
  const views = useQuery({ queryKey: ["views", page], queryFn: () => viewsApi.list(page), staleTime: 30_000 });
  const saved = views.data?.items ?? [];
  const pristine = search.q === undefined && search.g === undefined && search.view === undefined;
  const fromUrl = search.v ? saved.find((v) => v.id === search.v) : undefined;
  const fallback =
    !search.v && pristine ? (saved.find((v) => v.default_me) ?? saved.find((v) => v.default_tenant)) : undefined;
  const active: SavedView | undefined = fromUrl ?? fallback;
  // Finché non si sa quale vista vale non si lancia la ricerca (evita una query inutile).
  const settled = !views.isPending || (!search.v && !pristine);

  const baseline = active?.query ?? config.baseQuery;
  const query = search.q ?? baseline;
  const modes: readonly ("list" | "table")[] = renderList ? config.modes : ["table"];
  const kindOf = (k: ViewKind) => (k === "list" && modes.includes("list") ? "list" : "table");
  const mode: "list" | "table" =
    search.view && modes.includes(search.view) ? search.view : active ? kindOf(active.kind) : modes[0];
  const group = search.g === NO_GROUP ? undefined : (search.g ?? active?.settings.group ?? undefined);

  // --- Colonne e larghezze: della vista, altrimenti l'ultima scelta salvata nel browser.
  const storageKey = `regia.tabella.${page}.${memberId}`;
  const [edit, setEdit] = useState<(Layout & { key: string }) | null>(null);
  const viewKey = active?.id ?? "-";
  const base: Layout = useMemo(
    () =>
      active?.settings.cols?.length
        ? { cols: active.settings.cols, widths: active.settings.widths ?? {} }
        : (loadLayout(storageKey) ?? { cols: config.defaultCols, widths: {} }),
    [active?.settings.cols, active?.settings.widths, storageKey, config.defaultCols],
  );
  const layout = edit && edit.key === viewKey ? edit : base;
  const onLayout = (cols: string[], widths: Record<string, number>) => {
    setEdit({ key: viewKey, cols, widths });
    storeLayout(storageKey, { cols, widths });
  };

  // Barra della query aperta: la scelta di chi la usa resta nel browser.
  const [queryOpen, setQueryOpenState] = useState(() => {
    try {
      return localStorage.getItem(QUERY_OPEN) === "1";
    } catch {
      return false;
    }
  });
  const setQueryOpen = (on: boolean) => {
    try {
      localStorage.setItem(QUERY_OPEN, on ? "1" : "0");
    } catch {
      // senza archivio locale vale finché la pagina resta aperta
    }
    setQueryOpenState(on);
  };

  const settings: ViewSettings = { cols: layout.cols, widths: layout.widths, ...(group ? { group } : {}) };
  const current = { query, kind: (mode === "list" ? "list" : "table") as ViewKind, settings };
  const modified =
    !!active &&
    (query !== active.query ||
      current.kind !== active.kind ||
      (group ?? "") !== (active.settings.group ?? "") ||
      JSON.stringify(layout.cols) !== JSON.stringify(active.settings.cols ?? config.defaultCols) ||
      !sameWidths(layout.widths, active.settings.widths ?? {}));

  const selected = useHeaderScope(memberId);
  const program = config.typeKey === "business_request" ? selected.filter : "";
  // --- Ricerca.
  const list = useInfiniteQuery({
    queryKey: ["search", query, config.typeKey === "business_request", program],
    // Le richieste portano con sé le colonne della domanda (unità, sponsor, stima, scadenza, punteggio).
    queryFn: ({ pageParam }) =>
      api.search(query, pageParam, undefined, { demand: config.typeKey === "business_request", program }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next,
    enabled: settled,
  });
  const items = useMemo(() => list.data?.pages.flatMap((p) => p.items) ?? [], [list.data]);
  const labels = useMemo(
    () => Object.assign({}, ...(list.data?.pages.map((p) => p.labels ?? {}) ?? [])) as Record<string, RefLabel>,
    [list.data],
  );
  // Con il raggruppamento servono tutti i risultati (fino a un tetto) perché i conteggi siano veri.
  const { hasNextPage, isFetching, fetchNextPage } = list;
  useEffect(() => {
    if (group && mode === "table" && hasNextPage && !isFetching && items.length < MAX_GROUPED) fetchNextPage();
  }, [group, mode, hasNextPage, isFetching, fetchNextPage, items.length]);

  const tn = useTypeNames();
  // Una lista senza tipo principale (domande sul grafo) non chiede il tipo.
  const type = useQuery({
    queryKey: ["type", config.typeKey],
    queryFn: () => api.type(config.typeKey),
    staleTime: 300_000,
    enabled: !!config.typeKey,
  });
  const fields = useQuery({ queryKey: ["query-fields"], queryFn: queryApi.fields, staleTime: 300_000 });

  // --- Indirizzo: ogni cambio tiene agganciata la vista attiva, anche se arrivava dalla predefinita.
  const update = useCallback(
    (patch: Partial<ListSearch>) => {
      const next: ListSearch = { ...search, ...patch };
      if (active && !next.v) next.v = active.id;
      if (next.q !== undefined && next.q.trim() === baseline.trim()) next.q = undefined;
      onSearch(next);
    },
    [search, active, baseline, onSearch],
  );

  const [draft, setDraft] = useState(query);
  useEffect(() => setDraft(query), [query]);
  const run = (v: string) => update({ q: v.trim() });

  const apply = (v: SavedView | null) => onSearch({ v: v?.id });
  const reset = () => onSearch({ v: active?.id });
  const afterSave = (v: SavedView | null) => {
    setEdit(null);
    onSearch({ v: v?.id });
  };
  const copyLink = async () => {
    const u = new URL(window.location.href);
    u.search = listSearchString({
      q: query,
      v: active?.id,
      g: group || undefined,
      view: mode !== modes[0] ? mode : undefined,
    });
    try {
      await navigator.clipboard.writeText(u.toString());
      return true;
    } catch {
      window.prompt(t("views.promptCopy"), u.toString());
      return false;
    }
  };

  // Nemmeno un elemento di questo tipo: niente query in mostra, una frase e l'azione giusta.
  const probe = useQuery({
    queryKey: ["search-vuoto", config.typeKey],
    queryFn: () => api.search(`tipo: ${config.typeKey}`, undefined, 1), // i18n-ok: sintassi della query (parola chiave italiana)
    enabled:
      hasEmptyState(config.typeKey) && settled && !list.isPending && items.length === 0 && search.q === undefined,
    staleTime: 15_000,
  });
  const nothingAtAll =
    hasEmptyState(config.typeKey) && search.q === undefined && !!probe.data && probe.data.items.length === 0;
  const count = list.isPending && settled ? "…" : `${items.length}${list.hasNextPage ? "+" : ""}`;
  const apiErr = list.error instanceof ApiError && list.error.span;
  // Da un errore si esce con un clic: si toglie il pezzo sbagliato, o si torna all'elenco di partenza.
  const fix = apiErr ? withoutPartAt(query, apiErr.pos) : null;
  const fixField = fix?.part.kind === "clause" ? fix.part.field.toLowerCase() : "";
  const fixName = fields.data?.items.find((f) => f.names.includes(fixField));

  if (nothingAtAll) {
    return (
      <>
        {!hideHeader && (
          <PageHeader path={config.path} title={tn.plural(config.typeKey, config.title)} actions={actions} />
        )}
        <EmptyList typeKey={config.typeKey} />
      </>
    );
  }
  return (
    <>
      {!hideHeader && (
        <PageHeader path={config.path} title={tn.plural(config.typeKey, config.title)} actions={actions} />
      )}
      <button
        type="button"
        className="ux-view-toggle mx-4 flex min-h-11 items-center gap-2 text-left md:hidden"
        aria-expanded={viewTools}
        onClick={() => setViewTools(!viewTools)}
      >
        <span aria-hidden="true">{viewTools ? "−" : "+"}</span>
        <span className="font-semibold">{t("ux.views")}</span>
        {active && <span className="min-w-0 flex-1 truncate text-muted">{active.name}</span>}
        {modified && <span className="text-flag">{t("views.modified")}</span>}
      </button>
      <div className={viewTools ? "" : "max-md:hidden"}>
        <ViewsBar
          page={page}
          views={saved}
          active={active}
          modified={modified}
          current={current}
          isAdmin={isAdmin}
          onApply={apply}
          onReset={reset}
          onSaved={afterSave}
          onCopyLink={copyLink}
        />
      </div>
      <div className="mt-2" />
      {/* Barra della query con evidenziazione e autocompletamento; i chip sotto sono la stessa query.
          Chiusa per chi non la usa: si filtra con i chip, e la barra si apre
          a richiesta (la scelta resta), con una query nell'indirizzo o con un errore da correggere. */}
      {queryOpen || search.q !== undefined || !!list.error ? (
        <>
          <QueryBar
            value={draft}
            onChange={setDraft}
            onSubmit={run}
            submitted={{ query, error: list.error }}
            aside={
              <span
                className="flex items-center border-l border-hair px-3.5 font-mono text-[11.5px] text-muted tabular"
                aria-label={t("views.resultsLabel")}
              >
                {count}
              </span>
            }
          />
          {queryOpen && (
            <p className="m-0 px-4 md:px-7">
              <button
                type="button"
                className="text-[12px] text-muted underline hover:text-fg"
                aria-expanded="true"
                onClick={() => setQueryOpen(false)}
              >
                {t("views.queryHide")}
              </button>
            </p>
          )}
        </>
      ) : (
        <p className="m-0 flex flex-wrap items-baseline gap-x-3 px-4 text-[12.5px] md:px-7">
          <span className="text-muted tabular">{t("views.resultsText", { count })}</span>
          <button
            type="button"
            className="touch-44 text-accent underline"
            aria-expanded="false"
            onClick={() => setQueryOpen(true)}
          >
            {t("views.queryShow")}
          </button>
        </p>
      )}
      <FilterChips
        query={query}
        fields={fields.data?.items ?? []}
        onQuery={(q) => update({ q })}
        typeKey={config.typeKey}
      />
      <div
        role="tablist"
        aria-label={t("views.viewTabs")}
        className="ux-list-tabs mt-2 flex gap-6 border-b border-hair px-4 pt-2 md:px-7"
      >
        {modes.length > 1 &&
          modes.map((m) => {
            const on = mode === m;
            return (
              <button
                key={m}
                role="tab"
                aria-selected={on}
                className={on ? "border-b-2 border-fg pb-2.5 font-semibold" : "pb-2.5 text-muted hover:text-fg"}
                onClick={() => update({ view: m, ...(m === "list" ? { g: NO_GROUP } : {}) })}
              >
                {m === "list" ? t("views.modeList") : t("views.modeTable")}
              </button>
            );
          })}
        {modes.length === 1 && (
          <span role="tab" aria-selected="true" className="border-b-2 border-fg pb-2.5 font-semibold">
            {t("views.modeTable")}
          </span>
        )}
      </div>

      <div className="flex min-h-0 flex-1 flex-wrap">
        <div className="relative min-w-0 flex-[999_1_560px] overflow-x-auto pl-4 md:pl-7">
          {list.error ? (
            // Gli errori della query con la posizione sono già sottolineati nella barra.
            <div className="py-6">
              {apiErr ? (
                <>
                  <p className="mt-0 mb-3 text-muted">{t("views.fixQuery")}</p>
                  <div className="flex flex-wrap gap-2">
                    {fix && (
                      <button type="button" className="btn" onClick={() => run(fix.query)}>
                        {fix.part.kind === "sort"
                          ? t("views.removeSort")
                          : t("views.removeFilterOf", { title: fixName ? fieldTitle(fixName) : fixField })}
                      </button>
                    )}
                    {query.trim() !== baseline.trim() && (
                      <button type="button" className="btn" onClick={() => run(baseline)}>
                        {t("views.backToStart")}
                      </button>
                    )}
                  </div>
                </>
              ) : (
                <ErrorNote error={list.error} />
              )}
            </div>
          ) : mode === "list" && renderList ? (
            renderList({
              items,
              labels,
              sel: search.sel,
              empty: !list.isPending && items.length === 0,
              query,
              onQuery: run,
            })
          ) : (
            <ElementTable
              items={items}
              labels={labels}
              query={query}
              onQuery={run}
              cols={layout.cols}
              widths={layout.widths}
              onLayout={onLayout}
              defaultCols={config.defaultCols}
              group={group}
              onGroup={(g) => update({ g: g ?? NO_GROUP, ...(renderList && g ? { view: "table" } : {}) })}
              states={type.data?.states}
              sel={search.sel}
              empty={!list.isPending && settled && items.length === 0}
              emptyText={config.emptyText}
              renderTitle={renderTitle}
              selection={selection}
              partial={!!group && list.hasNextPage}
              typeKey={config.typeKey}
            />
          )}
          {list.hasNextPage && (!group || items.length >= MAX_GROUPED) && (
            <button className="btn my-4" onClick={() => list.fetchNextPage()} disabled={list.isFetchingNextPage}>
              {list.isFetchingNextPage ? t("views.loading") : t("views.loadMore")}
            </button>
          )}
        </div>
        {detail}
      </div>
    </>
  );
}
