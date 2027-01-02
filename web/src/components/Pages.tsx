import { useState } from "react";
import { useT } from "../i18n/react";

type PagesProps = {
  page: number;
  more: boolean;
  change: (page: number) => void;
  total?: number;
  size?: number;
  busy?: boolean;
};

export function Pages({ page, more, change, total, size = 25, busy = false }: PagesProps) {
  const t = useT();
  if (!page && !more) return null;
  return (
    <div data-testid="page-controls" className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-[13px]">
      <button className="btn touch-44" type="button" disabled={!page || busy} onClick={() => change(page - 1)}>
        {t("scale.prev")}
      </button>
      <span role="status" className="tabular text-muted">
        {total === undefined
          ? t("scale.page", { n: page + 1 })
          : t("scale.range", { from: page * size + 1, to: Math.min(total, (page + 1) * size), n: total })}
      </span>
      <button className="btn touch-44" type="button" disabled={!more || busy} onClick={() => change(page + 1)}>
        {t("scale.next")}
      </button>
    </div>
  );
}

// I filtri agiscono sempre sull'intero insieme. Un collegamento a una scheda
// apre la pagina che la contiene, anche se il primo caricamento è asincrono.
export function usePages<T>(rows: readonly T[], key: string, size = 25, focus = -1) {
  const [picked, set] = useState<{ key: string; page: number }>();
  const first = focus < 0 ? 0 : Math.floor(focus / size);
  const page = Math.min(picked?.key === key ? picked.page : first, Math.max(0, Math.ceil(rows.length / size) - 1));
  const start = page * size;
  return {
    items: rows.slice(start, start + size),
    start,
    controls: (
      <Pages
        page={page}
        size={size}
        total={rows.length}
        more={rows.length > start + size}
        change={(p) => set({ page: p, key })}
      />
    ),
  };
}

export function useFilteredPages<T>(
  rows: readonly T[],
  describe: (item: T) => unknown[],
  limit: number | { size: number; searchLabel: string } = 25,
  focus = -1,
  reset = "",
) {
  const t = useT();
  const { size, searchLabel } = typeof limit === "number" ? { size: limit, searchLabel: "" } : limit;
  const [value, setValue] = useState({ reset, word: "" });
  const word = value.reset === reset ? value.word : "";
  const setWord = (word: string) => setValue({ reset, word });
  const needle = word.trim().toLowerCase();
  const found = needle ? rows.filter((v) => describe(v).join(" ").toLowerCase().includes(needle)) : rows;
  const paged = usePages(found, JSON.stringify([reset, needle]), size, needle ? -1 : focus);
  return {
    ...paged,
    controls:
      (searchLabel && rows.length > 0) || rows.length > size || word ? (
        <div className="flex flex-wrap items-center gap-2 py-2">
          <input
            type="search"
            className="field max-w-xs"
            aria-label={searchLabel || t("scale.narrow")}
            placeholder={searchLabel || t("scale.narrow")}
            value={word}
            onChange={(e) => setWord(e.target.value)}
          />
          {paged.controls}
          {/* Senza righe già prima della ricerca la frase è di chi chiama: sa quale altro filtro le ha tolte. */}
          {rows.length > 0 && !found.length && (
            <p role="status" className="m-0 text-muted">
              {t("scale.empty")}
            </p>
          )}
        </div>
      ) : null,
  };
}
