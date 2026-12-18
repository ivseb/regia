import { useCallback, useEffect, useState } from "react";
import { useT } from "../i18n/react";

export type WindowParams = { limit: number; offset: number };

export function historyQuery({ limit, offset }: WindowParams, search = "") {
  const params = new URLSearchParams({ limit: String(limit), offset: String(offset) });
  if (search) params.set("search", search);
  return params.toString();
}

// I filtri fanno parte della chiave già al primo render, per non chiedere
// l'ultima pagina del vecchio filtro al cambio di perimetro.
export function useHistoryPage(filters: unknown, limit = 25) {
  const key = JSON.stringify([filters, limit]);
  const [picked, set] = useState({ key, offset: 0 });
  if (picked.key !== key) set({ key, offset: 0 });
  const offset = picked.key === key ? picked.offset : 0;
  const change = useCallback((next: number) => set({ key, offset: next }), [key]);
  return {
    params: { limit, offset },
    controls: (total?: number, busy = false) => (
      <HistoryNav limit={limit} offset={offset} total={total} busy={busy} change={change} />
    ),
  };
}

// La ricerca viene applicata sul server prima di contare e paginare.
export function useHistorySearch(scope: string, label?: string, limit = 25) {
  const t = useT();
  const [filter, set] = useState({ scope, value: "", search: "" });
  if (filter.scope !== scope) set({ scope, value: "", search: "" });
  const { value, search } = filter;
  useEffect(() => {
    if (value.trim() === search) return;
    const id = setTimeout(() => set((current) => ({ ...current, search: current.value.trim() })), 250);
    return () => clearTimeout(id);
  }, [value, search]);
  const page = useHistoryPage([scope, search], limit);
  return {
    params: { ...page.params, search },
    controls: (total?: number, busy = false) => (
      <div className="flex flex-wrap items-center gap-2">
        {(!!value || !!search || (total ?? 0) > limit) && (
          <input
            type="search"
            className="field max-w-xs"
            aria-label={label || t("scale.narrow")}
            placeholder={label || t("scale.narrow")}
            value={value}
            onChange={(e) => set({ ...filter, value: e.target.value })}
          />
        )}
        {page.controls(total, busy)}
        {!!search && !busy && total === 0 && <span role="status">{t("scale.empty")}</span>}
      </div>
    ),
  };
}

function HistoryNav({
  offset,
  limit,
  total,
  busy,
  change,
}: WindowParams & { total?: number; busy: boolean; change: (next: number) => void }) {
  const t = useT();
  const last = total == null ? offset : Math.max(0, Math.ceil(total / limit) - 1) * limit;
  useEffect(() => {
    // Una modifica può rimuovere l'ultima riga della pagina.
    if (!busy && offset > last) change(last);
  }, [busy, offset, last, change]);
  if (busy && total == null)
    return (
      <span aria-live="polite" className="text-sm text-muted">
        {t("oversight.loadingPage")}
      </span>
    );
  if (!total || offset > last) return null;
  const range = t("scale.range", { from: offset + 1, to: Math.min(total, offset + limit), n: total });
  if (!last) return <span className="tabular text-xs text-muted">{range}</span>;
  return (
    <div
      data-testid="page-controls"
      data-history="true"
      className="flex min-w-0 flex-wrap items-center gap-2 py-1 text-[13px]"
      aria-busy={busy}
    >
      {last > limit && (
        <button className="btn touch-44" type="button" disabled={!offset || busy} onClick={() => change(0)}>
          {t("oversight.firstPage")}
        </button>
      )}
      <button className="btn touch-44" type="button" disabled={!offset || busy} onClick={() => change(offset - limit)}>
        {t("scale.prev")}
      </button>
      <span role="status" className="tabular text-muted">
        {range}
      </span>
      <button
        className="btn touch-44"
        type="button"
        disabled={offset >= last || busy}
        onClick={() => change(offset + limit)}
      >
        {t("scale.next")}
      </button>
      {last > limit && (
        <button className="btn touch-44" type="button" disabled={offset >= last || busy} onClick={() => change(last)}>
          {t("oversight.lastPage")}
        </button>
      )}
    </div>
  );
}
