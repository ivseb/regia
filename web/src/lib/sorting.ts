// L'ordinamento scelto da un'intestazione, come sta nell'indirizzo e come lo legge il server:
// «due» crescente, «-due» decrescente, assente l'ordine con cui l'elenco nasce. Funzioni pure.

export type SortDir = "asc" | "desc";

/** Il verso di una colonna, se l'elenco è ordinato per quella. */
export function sortDir(sort: string | undefined, field: string): SortDir | undefined {
  return sort === field ? "asc" : sort === `-${field}` ? "desc" : undefined;
}

export const sortBy = (field: string, dir: SortDir) => (dir === "desc" ? `-${field}` : field);

/** Premendo un'intestazione: il primo verso, poi l'altro, poi di nuovo l'ordine di partenza. */
export function nextSort(sort: string | undefined, field: string, first: SortDir = "asc"): string | undefined {
  const dir = sortDir(sort, field);
  if (!dir) return sortBy(field, first);
  return dir === first ? sortBy(field, first === "asc" ? "desc" : "asc") : undefined;
}

/** L'ordinamento scritto nell'indirizzo, se è di una delle colonne; altrimenti assente. */
export function validSort(value: unknown, fields: readonly string[]): string | undefined {
  return fields.flatMap((f) => [f, `-${f}`]).find((s) => s === value);
}

type Comparable = string | number | null | undefined;

/** Le righe nell'ordine scelto. Chi non ha il dato resta in fondo nei due versi; a parità resta l'ordine di partenza. */
export function sortRows<T>(
  rows: readonly T[],
  sort: string | undefined,
  columns: Record<string, (row: T) => Comparable[]>,
): readonly T[] {
  const desc = !!sort?.startsWith("-");
  const values = sort ? columns[desc ? sort.slice(1) : sort] : undefined;
  if (!values) return rows;
  const empty = (v: Comparable) => v === null || v === undefined || v === "";
  return rows
    .map((row) => ({ row, by: values(row) }))
    .sort((a, b) => {
      for (const [i, x] of a.by.entries()) {
        const y = b.by[i];
        if (empty(x) || empty(y)) {
          if (empty(x) !== empty(y)) return empty(x) ? 1 : -1;
          continue;
        }
        const order =
          typeof x === "number" && typeof y === "number"
            ? x - y
            : String(x).localeCompare(String(y), undefined, { numeric: true, sensitivity: "base" });
        if (order) return desc ? -order : order;
      }
      return 0;
    })
    .map((x) => x.row);
}
