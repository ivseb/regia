// Editor della formula di un campo calcolato (Configurazione → Campi, docs/campi.md): una tabella a due
// entrate (righe = opzioni del primo campo elenco, colonne = opzioni del secondo, in ogni cella il valore scelto
// tra le opzioni del risultato) oppure una percentuale di un campo numerico. Le celle sono indicate per id
// dell'opzione, così rinominare un'opzione non rompe la tabella. La griglia scorre in orizzontale nel suo riquadro.
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Select } from "../select";
import { fieldsApi, type FieldConfig, type Formula } from "../fieldsApi";
import { useT } from "../i18n/react";

const NUMERIC = ["integer", "decimal", "duration", "money"];

/** Toglie dalla tabella le celle che non hanno più una riga, una colonna o un valore tra le opzioni. */
export function prune(f: Formula, rows?: FieldConfig, cols?: FieldConfig): Formula {
  if (f.kind !== "matrix") return f;
  const rid = new Set((rows?.options ?? []).map((o) => o.id));
  const cid = new Set((cols?.options ?? []).map((o) => o.id));
  const out: Record<string, Record<string, string>> = {};
  for (const [r, cs] of Object.entries(f.cells ?? {})) {
    if (!rid.has(r)) continue;
    for (const [c, v] of Object.entries(cs)) {
      if (cid.has(c) && (f.options ?? []).includes(v)) (out[r] ??= {})[c] = v;
    }
  }
  return { ...f, cells: out };
}

export function FormulaEditor({
  value,
  onChange,
  ownKey,
}: {
  value?: Formula;
  onChange: (f: Formula | undefined) => void;
  ownKey: string;
}) {
  const t = useT();
  const list = useQuery({ queryKey: ["fields-admin"], queryFn: fieldsApi.list });
  const all = (list.data?.items ?? []).filter((f) => f.key !== ownKey && !f.archived);
  const enums = all.filter((f) => f.data_type === "enum" && !f.multi);
  const numerics = all.filter(
    (f) => NUMERIC.includes(f.data_type) || (f.data_type === "computed" && f.settings.formula?.kind === "percent"),
  );
  const rateFields = numerics.filter((f) => f.data_type !== "money");
  const byKey = (k?: string) => all.find((f) => f.key === k);
  const [optionsText, setOptionsText] = useState((value?.options ?? []).join("\n"));
  const kind = value?.kind ?? "";
  const set = (patch: Partial<Formula>) => {
    const next = { ...(value as Formula), ...patch };
    onChange(prune(next, byKey(next.rows), byKey(next.cols)));
  };
  const rowsField = byKey(value?.rows);
  const colsField = byKey(value?.cols);
  const resultOptions = value?.options ?? [];
  const rowOptions = (rowsField?.options ?? []).filter((o) => !o.archived);
  const colOptions = (colsField?.options ?? []).filter((o) => !o.archived);
  const setCell = (r: string, c: string, v: string) => {
    const cells = { ...(value?.cells ?? {}), [r]: { ...(value?.cells?.[r] ?? {}) } };
    if (v) cells[r][c] = v;
    else delete cells[r][c];
    onChange({ ...(value as Formula), cells });
  };
  const fixedRate = value?.rate_field === undefined;
  return (
    <div className="flex flex-col gap-3" data-testid="formula-editor">
      <label className="flex min-w-0 flex-col gap-1.5">
        <span className="label">{t("configurazione.campiCalcolati.kind")}</span>
        <Select
          className="field"
          required
          value={kind}
          onChange={(e) => {
            const k = e.target.value;
            if (k === "matrix") onChange({ kind: "matrix", options: [], cells: {} });
            else if (k === "percent") onChange({ kind: "percent", rate: 10 });
            else onChange(undefined);
            setOptionsText("");
          }}
        >
          <option value="">{t("configurazione.campiCalcolati.chooseKind")}</option>
          <option value="matrix">{t("configurazione.campiCalcolati.kindMatrix")}</option>
          <option value="percent">{t("configurazione.campiCalcolati.kindPercent")}</option>
        </Select>
      </label>
      {kind === "matrix" && (
        <>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="flex min-w-0 flex-col gap-1.5">
              <span className="label">{t("configurazione.campiCalcolati.rows")}</span>
              <Select
                className="field"
                required
                value={value?.rows ?? ""}
                onChange={(e) => set({ rows: e.target.value || undefined })}
              >
                <option value="">{t("configurazione.campiCalcolati.chooseField")}</option>
                {enums
                  .filter((f) => f.key !== value?.cols)
                  .map((f) => (
                    <option key={f.key} value={f.key}>
                      {f.name}
                    </option>
                  ))}
              </Select>
            </label>
            <label className="flex min-w-0 flex-col gap-1.5">
              <span className="label">{t("configurazione.campiCalcolati.cols")}</span>
              <Select
                className="field"
                required
                value={value?.cols ?? ""}
                onChange={(e) => set({ cols: e.target.value || undefined })}
              >
                <option value="">{t("configurazione.campiCalcolati.chooseField")}</option>
                {enums
                  .filter((f) => f.key !== value?.rows)
                  .map((f) => (
                    <option key={f.key} value={f.key}>
                      {f.name}
                    </option>
                  ))}
              </Select>
            </label>
          </div>
          <p className="m-0 text-[12px] text-muted">{t("configurazione.campiCalcolati.listHint")}</p>
          <label className="flex min-w-0 flex-col gap-1.5">
            <span className="label">{t("configurazione.campiCalcolati.resultOptions")}</span>
            <textarea
              className="field min-h-20"
              value={optionsText}
              onChange={(e) => {
                setOptionsText(e.target.value);
                const opts = e.target.value
                  .split("\n")
                  .map((l) => l.trim())
                  .filter(Boolean);
                set({
                  options: opts.filter((o, i) => opts.findIndex((x) => x.toLowerCase() === o.toLowerCase()) === i),
                });
              }}
            />
            <span className="text-[12px] text-muted">{t("configurazione.campiCalcolati.resultOptionsHint")}</span>
          </label>
          {rowsField && colsField && resultOptions.length > 0 && (
            <div className="flex min-w-0 flex-col gap-1.5">
              <span className="label">{t("configurazione.campiCalcolati.table")}</span>
              {/* La griglia scorre dentro il suo riquadro: la pagina no (anche a 375 px). */}
              <div
                className="max-w-full overflow-x-auto border border-hair"
                data-testid="formula-griglia"
                tabIndex={0}
                role="region"
                aria-label={t("configurazione.campiCalcolati.table")}
              >
                <table className="border-collapse">
                  <thead>
                    <tr>
                      <th
                        scope="col"
                        className="min-w-[9rem] border-b border-hair p-2 text-left text-[12px] font-semibold text-muted"
                      >
                        {rowsField.name} ↓ · {colsField.name} →
                      </th>
                      {colOptions.map((c) => (
                        <th
                          key={c.id}
                          scope="col"
                          className="min-w-[8rem] border-b border-l border-hair p-2 text-left text-[12.5px] font-semibold"
                        >
                          {c.name}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {rowOptions.map((r) => (
                      <tr key={r.id}>
                        <th scope="row" className="border-b border-hair p-2 text-left text-[12.5px] font-semibold">
                          {r.name}
                        </th>
                        {colOptions.map((c) => (
                          <td key={c.id} className="border-b border-l border-hair p-1">
                            <Select
                              className="field w-full py-1"
                              aria-label={t("configurazione.campiCalcolati.cell", { row: r.name, col: c.name })}
                              value={value?.cells?.[r.id]?.[c.id] ?? ""}
                              onChange={(e) => setCell(r.id, c.id, e.target.value)}
                            >
                              <option value="">—</option>
                              {resultOptions.map((o) => (
                                <option key={o} value={o}>
                                  {o}
                                </option>
                              ))}
                            </Select>
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <span className="text-[12px] text-muted">{t("configurazione.campiCalcolati.tableHint")}</span>
            </div>
          )}
        </>
      )}
      {kind === "percent" && (
        <>
          <label className="flex min-w-0 flex-col gap-1.5">
            <span className="label">{t("configurazione.campiCalcolati.of")}</span>
            <Select
              className="field"
              required
              value={value?.of ?? ""}
              onChange={(e) => set({ of: e.target.value || undefined })}
            >
              <option value="">{t("configurazione.campiCalcolati.chooseField")}</option>
              {numerics.map((f) => (
                <option key={f.key} value={f.key}>
                  {f.name}
                </option>
              ))}
            </Select>
            <span className="text-[12px] text-muted">{t("configurazione.campiCalcolati.ofHint")}</span>
          </label>
          <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
            <legend className="label mb-1.5 p-0">{t("configurazione.campiCalcolati.rate")}</legend>
            <label className="flex items-center gap-2">
              <input
                type="radio"
                name="rate-kind"
                className="size-4 accent-[var(--accent)]"
                checked={fixedRate}
                onChange={() => onChange({ ...(value as Formula), rate_field: undefined, rate: value?.rate ?? 10 })}
              />
              {t("configurazione.campiCalcolati.rateFixed")}
              <input
                className="field w-24 tabular"
                inputMode="decimal"
                disabled={!fixedRate}
                aria-label={t("configurazione.campiCalcolati.rateFixed")}
                value={value?.rate ?? ""}
                onChange={(e) =>
                  set({ rate: e.target.value.trim() === "" ? undefined : Number(e.target.value.replace(",", ".")) })
                }
              />
              <span aria-hidden="true">%</span>
            </label>
            <label className="flex flex-wrap items-center gap-2">
              <input
                type="radio"
                name="rate-kind"
                className="size-4 accent-[var(--accent)]"
                checked={!fixedRate}
                onChange={() =>
                  onChange({ ...(value as Formula), rate: undefined, rate_field: rateFields[0]?.key ?? "" })
                }
              />
              {t("configurazione.campiCalcolati.rateField")}
              <Select
                className="field min-w-0 flex-1"
                disabled={fixedRate}
                aria-label={t("configurazione.campiCalcolati.rateField")}
                value={value?.rate_field ?? ""}
                onChange={(e) => set({ rate_field: e.target.value })}
              >
                <option value="">{t("configurazione.campiCalcolati.chooseField")}</option>
                {rateFields
                  .filter((f) => f.key !== value?.of)
                  .map((f) => (
                    <option key={f.key} value={f.key}>
                      {f.name}
                    </option>
                  ))}
              </Select>
            </label>
          </fieldset>
        </>
      )}
    </div>
  );
}
