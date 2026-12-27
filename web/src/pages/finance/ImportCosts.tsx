import { documentNumber } from "./cost-effect";
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { financeApi, type FinOverview, type ImportRun, type ImportTarget } from "../../api";
import { useT } from "../../i18n/react";
import { decodeCsv, isWorkbook, parseCsv } from "../../lib/csv";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
import { Select } from "../../components/select";
import { ErrorNote, date, useSingleSubmission } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import {
  COST_FIELDS,
  costCsv,
  dropTitleRows,
  guessColumns,
  missingFields,
  rememberColumns,
  type ColumnMap,
  type CostField,
} from "./cost-file";
import { Field, Table, Td, Th, useInvalidate } from "./finance-parts";
import { ImportHours } from "./ImportHours";
import { ImportRuns } from "./ImportRuns";

// Importazione dei costi da Excel o CSV: si sceglie il file e Regia riconosce le colonne dal nome. Prima di salvare si
// legge che cosa entrerà e quali righe vanno corrette.

/** Che cosa si importa: con le ore accese si sceglie tra costi e ore. */
export function ImportTab({ ov }: { ov: FinOverview }) {
  const t = useT();
  const [target, setTarget] = useState<ImportTarget>("cost_entries");
  const hoursOn = moduleOn(useMe().data, "timesheet");
  return (
    <>
      {hoursOn && (
        <nav
          aria-label={t("import.ore.target.label")}
          className="flex flex-wrap items-center gap-2"
          data-testid="import-target"
        >
          <span className="label">{t("import.ore.target.label")}</span>
          {(["cost_entries", "work_logs"] as const).map((k) => (
            <button
              key={k}
              type="button"
              aria-pressed={target === k}
              className={`btn ${target === k ? "border-accent bg-sel font-semibold" : ""}`}
              onClick={() => setTarget(k)}
            >
              {t(k === "cost_entries" ? "import.ore.target.costs" : "import.ore.target.hours")}
            </button>
          ))}
        </nav>
      )}
      {hoursOn && target === "work_logs" ? <ImportHours ov={ov} /> : <CostFile ov={ov} />}
    </>
  );
}

const MEMORY = "regia.costs.columns";
function remembered(): Record<string, string> {
  try {
    return JSON.parse(localStorage.getItem(MEMORY) ?? "{}") as Record<string, string>;
  } catch {
    return {};
  }
}
function remember(columns: Record<string, string>) {
  try {
    localStorage.setItem(MEMORY, JSON.stringify({ ...remembered(), ...columns }));
  } catch {
    // Senza spazio nel browser la prossima volta si riconosce di nuovo dal nome.
  }
}

type Sheet = {
  name: string;
  rows: string[][];
  /** Righe di titolo saltate, per dire il numero di riga vero. */ skipped: number;
};

async function readFile(file: File): Promise<Sheet> {
  const bytes = await file.arrayBuffer();
  const rows = isWorkbook(bytes) ? (await financeApi.readSheet(file)).rows : parseCsv(decodeCsv(bytes));
  return { name: file.name, ...dropTitleRows(rows) };
}

function CostFile({ ov }: { ov: FinOverview }) {
  const t = useT();
  const invalidate = useInvalidate();
  const [sheet, setSheet] = useState<Sheet | null>(null);
  const [map, setMap] = useState<ColumnMap>({});
  const [category, setCategory] = useState("");
  const categories = ov.categories.filter((c) => c.active);
  // Il server riconosce la voce dal codice o, se non ne ha uno, dal nome.
  const first = categories.find((c) => c.code === "CONS") ?? categories[0];
  const defaultCategory = category || first?.code || first?.name || "";
  const test = useMutation({
    mutationFn: (v: { sheet: Sheet; map: ColumnMap; category: string }) => {
      const { csv, mapping } = costCsv(v.sheet.rows, v.map, v.category);
      return financeApi.previewImport({ mapping, file_name: v.sheet.name, csv }).then((run) => ({ run, csv }));
    },
  });
  const save = useSingleSubmission({
    mutationFn: () => financeApi.confirmImport(test.data!.run.id, test.data!.csv, true),
    onSuccess: () => {
      remember(rememberColumns(sheet!.rows[0] ?? [], map));
      setSheet(null);
      test.reset();
      invalidate();
    },
  });
  // La prova parte da sola a ogni scelta: non salva niente.
  const check = (s: Sheet, m: ColumnMap, c = defaultCategory) => {
    setMap(m);
    save.reset();
    if (missingFields(m).length === 0 && s.rows.length > 1) test.mutate({ sheet: s, map: m, category: c });
    else test.reset();
  };
  const read = useMutation({
    mutationFn: readFile,
    onSuccess: (s) => {
      setSheet(s);
      check(s, guessColumns(s.rows[0] ?? [], remembered()));
    },
  });
  const missing = sheet && sheet.rows.length > 1 ? missingFields(map) : [];
  return (
    <div className="flex flex-col gap-4" data-testid="importa-costi">
      <Field label={t("costs.import.file")}>
        <input
          className="field w-auto max-w-md"
          type="file"
          accept=".xlsx,.csv,text/csv,text/plain"
          onChange={(e) => {
            const f = e.target.files?.[0];
            setSheet(null);
            test.reset();
            save.reset();
            if (f) read.mutate(f);
            // Lo stesso file, corretto e salvato, si deve poter scegliere di nuovo.
            e.target.value = "";
          }}
        />
      </Field>
      <ErrorNote error={read.error} />
      {sheet && sheet.rows.length < 2 && <p className="m-0">{t("costs.import.empty", { name: sheet.name })}</p>}
      {sheet && sheet.rows.length > 1 && (
        <>
          <p className="m-0 text-[13px]">
            {t("costs.import.read", { count: sheet.rows.length - 1, name: sheet.name })}
          </p>
          <Columns sheet={sheet} map={map} onChange={(m) => check(sheet, m)} />
          {!Object.values(map).includes("category") && (
            <Field label={t("costs.import.category")}>
              <Select
                className="field w-auto max-w-md"
                value={defaultCategory}
                onChange={(e) => {
                  setCategory(e.target.value);
                  check(sheet, map, e.target.value);
                }}
              >
                {categories.map((c) => (
                  <option key={c.id} value={c.code || c.name}>
                    {c.name}
                  </option>
                ))}
              </Select>
            </Field>
          )}
          {missing.length > 0 && (
            <p className="m-0 text-[13px] font-semibold text-flag" role="status">
              {t("costs.import.missing", { list: missing.map((f) => t(`costs.col.${f}`)).join(", ") })}
            </p>
          )}
        </>
      )}
      <ErrorNote error={test.error} />
      {sheet && test.data && (
        <Outcome
          run={test.data.run}
          skipped={sheet.skipped}
          currency={ov.settings.base_currency}
          pending={save.isPending || test.isPending}
          onImport={() => save.mutate()}
        />
      )}
      <ErrorNote error={save.error} />
      {save.data && (
        <p role="status" className="m-0 text-[13px] font-semibold">
          {t("costs.import.done", { count: save.data.rows_ok })}
        </p>
      )}
      <ImportRuns ov={ov} target="cost_entries" />
    </div>
  );
}

/** Excel tiene le date come numero di giorni: nell'esempio si legge la data. */
function example(value: string, field?: CostField) {
  const days = Number(value);
  if (field !== "entry_date" || !Number.isFinite(days) || days < 1) return value;
  return date(new Date(Date.UTC(1899, 11, 30) + Math.floor(days) * 86_400_000).toISOString().slice(0, 10));
}

/** Le colonne del file con ciò che contengono; si cambia solo quella riconosciuta male. */
function Columns({ sheet, map, onChange }: { sheet: Sheet; map: ColumnMap; onChange: (m: ColumnMap) => void }) {
  const t = useT();
  const [header, ...body] = sheet.rows;
  const set = (column: string, field: string) => {
    // Un campo sta in una colonna sola: sceglierlo qui lo toglie dall'altra.
    const next = Object.fromEntries(Object.entries(map).filter(([c, f]) => c !== column && f !== field)) as ColumnMap;
    if (field) next[column] = field as CostField;
    onChange(next);
  };
  return (
    <div className="max-w-3xl">
      <Table
        head={
          <>
            <Th>{t("costs.import.column")}</Th>
            <Th hide="hidden sm:table-cell">{t("costs.import.example")}</Th>
            <Th>{t("costs.import.contains")}</Th>
          </>
        }
      >
        {header.map((c, i) =>
          c && header.indexOf(c) === i ? (
            <tr key={c} className="border-b border-hair">
              <Td className="font-semibold [overflow-wrap:anywhere]">{c}</Td>
              <Td hide="hidden sm:table-cell" className="text-muted">
                <span className="block max-w-60 truncate">{example(body.find((r) => r[i])?.[i] ?? "", map[c])}</span>
              </Td>
              <Td>
                <Select
                  className="field"
                  aria-label={t("costs.import.containsOf", { column: c })}
                  value={map[c] ?? ""}
                  onChange={(e) => set(c, e.target.value)}
                >
                  <option value="">{t("costs.import.ignore")}</option>
                  {COST_FIELDS.map((f) => (
                    <option key={f} value={f}>
                      {t(`costs.col.${f}`)}
                    </option>
                  ))}
                </Select>
              </Td>
            </tr>
          ) : null,
        )}
      </Table>
    </div>
  );
}

function Outcome(p: { run: ImportRun; skipped: number; currency: string; pending: boolean; onImport: () => void }) {
  const t = useT();
  const { run } = p;
  const label = (f: string) => ((COST_FIELDS as readonly string[]).includes(f) ? t(`costs.col.${f as CostField}`) : f);
  return (
    <section className="flex max-w-3xl flex-col gap-3" aria-live="polite" data-testid="importa-esito">
      {run.rows_error > 0 && (
        <>
          <p className="m-0 text-[13px] font-semibold text-danger">
            {t("costs.import.toFix", { count: run.rows_error })}
          </p>
          <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
            {run.errors.slice(0, 50).map((e, i) => (
              <li key={i}>
                <strong>{t("costs.import.row", { row: e.row + p.skipped })}</strong>
                {e.field ? ` · ${label(e.field)}` : ""}: {e.message}
              </li>
            ))}
          </ul>
        </>
      )}
      {run.rows_duplicate > 0 && (
        <p className="m-0 text-[13px] text-muted">{t("costs.import.already", { count: run.rows_duplicate })}</p>
      )}
      {run.preview.length > 0 && (
        <Table
          head={
            <>
              <Th>{t("costs.date")}</Th>
              <Th>{t("costs.work")}</Th>
              <Th hide="hidden sm:table-cell">{t("costs.order")}</Th>
              <Th right>{t("costs.amount")}</Th>
            </>
          }
        >
          {run.preview.map((r) => (
            <tr key={r.row} className={`border-b border-hair ${r.duplicate ? "text-muted line-through" : ""}`}>
              <Td className="whitespace-nowrap">{date(r.entry_date)}</Td>
              <Td>
                {r.element_key}
                <span className="block text-[12px] text-muted">
                  {[r.kind === "committed" ? t("costs.order") : "", documentNumber(r.source_ref), r.description]
                    .filter(Boolean)
                    .join(" · ")}
                </span>
              </Td>
              <Td hide="hidden sm:table-cell">{r.order_ref}</Td>
              <Td right className="whitespace-nowrap">
                {moneyExact(r.amount_base_cents, p.currency)}
              </Td>
            </tr>
          ))}
        </Table>
      )}
      <button
        type="button"
        className="btn btn-primary self-start"
        disabled={p.pending || run.rows_ok === 0}
        onClick={p.onImport}
      >
        {t("costs.import.go", { count: run.rows_ok })}
      </button>
    </section>
  );
}
