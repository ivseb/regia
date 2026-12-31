import type { RequestSheet } from "../../api/budgetSheetApi";
import { fmtMonth } from "../../components/finance-ui";
import { MoneyInput } from "../../components/MoneyInput";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { laterCount, linesTotal, newLine, setLaterCount, type LineText } from "./sheet-model";

/** Quanto costa e per che cosa: una riga per voce, con un importo per anno, e i totali quando gli importi sono più di uno. */
export function BudgetLinesForm({
  lines,
  onLines,
  categories,
  cur,
  year,
  laterYears,
}: {
  lines: LineText[];
  onLines: (lines: LineText[]) => void;
  categories: RequestSheet["categories"];
  cur: string;
  year: string;
  /** I nomi degli anni dopo quello del budget che si possono aggiungere. */
  laterYears: string[];
}) {
  const t = useT();
  const many = lines.length > 1;
  const count = laterCount(lines);
  const years = [year, ...laterYears.slice(0, count)];
  const total = linesTotal(lines);
  const costLabel = (i: number, y: number) =>
    count
      ? t("requestBudget.costIn", { n: i + 1, year: years[y] })
      : many
        ? t("requestBudget.costN", { n: i + 1 })
        : t("requestBudget.cost");
  const set = (i: number, p: Partial<LineText>) => onLines(lines.map((l, j) => (j === i ? { ...l, ...p } : l)));
  return (
    <div className="flex flex-col gap-3">
      <ul className="m-0 flex list-none flex-col gap-3 p-0">
        {lines.map((l, i) => (
          <li key={l.id ?? `new-${i}`} className="flex flex-wrap items-start gap-3">
            {years.map((name, y) => (
              <label key={y} className="flex w-36 flex-col gap-1">
                <span className="text-[13px] font-semibold">{count ? name : t("requestBudget.cost")}</span>
                <MoneyInput
                  aria-label={costLabel(i, y)}
                  value={y ? (l.later?.[y - 1] ?? "") : l.amount}
                  onValue={(amount) =>
                    set(i, y ? { later: l.later!.map((v, k) => (k === y - 1 ? amount : v)) } : { amount })
                  }
                />
              </label>
            ))}
            <label className="flex min-w-48 flex-1 flex-col gap-1 sm:max-w-64">
              <span className="text-[13px] font-semibold">{t("requestBudget.what")}</span>
              <Select
                className="field"
                aria-label={many ? t("requestBudget.whatN", { n: i + 1 }) : t("requestBudget.what")}
                value={l.category}
                onChange={(e) => set(i, { category: e.target.value })}
              >
                {!l.category && <option value="">{t("requestBudget.choose")}</option>}
                {categories.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </Select>
              {l.period && <span className="text-[12px] text-muted">{fmtMonth(l.period)}</span>}
            </label>
            <label className="flex min-w-48 flex-1 flex-col gap-1">
              <span className="text-[13px]">{t("requestBudget.note")}</span>
              <input
                className="field"
                aria-label={many ? t("requestBudget.noteN", { n: i + 1 }) : t("requestBudget.note")}
                value={l.note}
                onChange={(e) => set(i, { note: e.target.value })}
              />
            </label>
            {many && (
              <button
                type="button"
                className="btn self-end px-2.5"
                aria-label={t("requestBudget.removeLine", { n: i + 1 })}
                title={t("requestBudget.removeLine", { n: i + 1 })}
                onClick={() => onLines(lines.filter((_, j) => j !== i))}
              >
                ×
              </button>
            )}
          </li>
        ))}
      </ul>
      <p className="m-0 flex flex-wrap items-baseline gap-x-5 gap-y-1">
        <button
          type="button"
          className="text-[13px] text-accent underline"
          onClick={() => onLines(setLaterCount([...lines, newLine(categories)], count))}
        >
          {t("requestBudget.addLine")}
        </button>
        {count < laterYears.length && (
          <button
            type="button"
            className="text-[13px] text-accent underline"
            onClick={() => onLines(setLaterCount(lines, count + 1))}
          >
            {t("requestBudget.addYear", { year: laterYears[count] })}
          </button>
        )}
        {count > 0 && (
          <button
            type="button"
            className="text-[13px] text-accent underline"
            onClick={() => onLines(setLaterCount(lines, count - 1))}
          >
            {t("requestBudget.removeYear", { year: years[count] })}
          </button>
        )}
      </p>
      {(many || count > 0) && (
        <p className="m-0 flex flex-wrap gap-x-6 gap-y-1 text-[14px]" data-testid="totale-voci">
          {count > 0 &&
            years.map((name, y) => (
              <span key={y}>
                {name} <strong className="tabular">{moneyExact(y ? total.later[y - 1] : total.cents, cur)}</strong>
              </span>
            ))}
          <span>
            {t("requestBudget.total")} <strong className="tabular">{moneyExact(total.all, cur)}</strong>
          </span>
        </p>
      )}
    </div>
  );
}
