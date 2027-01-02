// Ordinare un elenco: l'intestazione che si preme e, dove le intestazioni non ci sono, la scelta «Ordina per».
import type { ReactNode } from "react";
import { useT } from "../i18n/react";
import { nextSort, sortBy, sortDir, type SortDir } from "../lib/sorting";
import { Select } from "./select";

/** Il pulsante dentro un'intestazione, con la freccia del verso. */
export function SortButton({ label, dir, onClick }: { label: string; dir?: SortDir; onClick: () => void }) {
  const t = useT();
  return (
    <button
      type="button"
      className={`label inline-flex items-center gap-1 [text-align:inherit] ${dir ? "text-accent" : "text-fg hover:text-accent"}`}
      title={t("views.sortBy", { name: label.toLowerCase() })}
      onClick={onClick}
    >
      {label}
      <span aria-hidden="true" className="font-mono">
        {dir ? (dir === "asc" ? "↑" : "↓") : ""}
      </span>
    </button>
  );
}

export type SortProps = { sort: string | undefined; onSort: (sort: string | undefined) => void };

/** Un'intestazione che ordina; first è il verso della prima pressione (per esempio, prima i più gravi). */
export function SortTh({
  field,
  label,
  first,
  className,
  hint,
  sort,
  onSort,
}: SortProps & { field: string; label: string; first?: SortDir; className?: string; hint?: string }) {
  const dir = sortDir(sort, field);
  return (
    <th scope="col" className={className} title={hint} aria-sort={dir && (dir === "asc" ? "ascending" : "descending")}>
      <SortButton label={label} dir={dir} onClick={() => onSort(nextSort(sort, field, first))} />
    </th>
  );
}

export type SortOption = { field: string; label: string; first?: SortDir };

/** «Ordina per» con il suo verso: per gli elenchi senza intestazioni e per il telefono. */
export function SortPicker({
  options,
  sort,
  onSort,
  className = "",
}: SortProps & { options: readonly SortOption[]; className?: string }): ReactNode {
  const t = useT();
  const current = options.find((o) => sortDir(sort, o.field));
  const dir = current && sortDir(sort, current.field);
  return (
    <span className={`flex min-w-0 flex-wrap items-end gap-2 ${className}`}>
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t("views.sortPicker")}</span>
        <Select
          className="field w-52 max-w-full"
          value={current?.field ?? ""}
          onChange={(e) => {
            const o = options.find((x) => x.field === e.target.value);
            onSort(o && sortBy(o.field, o.first ?? "asc"));
          }}
        >
          <option value="">{t("views.sortStart")}</option>
          {options.map((o) => (
            <option key={o.field} value={o.field}>
              {o.label}
            </option>
          ))}
        </Select>
      </label>
      {current && (
        <button
          type="button"
          className="btn touch-44"
          onClick={() => onSort(sortBy(current.field, dir === "asc" ? "desc" : "asc"))}
        >
          {t(dir === "asc" ? "views.sortAscending" : "views.sortDescending")}
        </button>
      )}
    </span>
  );
}
