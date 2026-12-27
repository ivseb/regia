import type { RequestSheet } from "../../api/budgetSheetApi";
import { fmtMonth } from "../../components/finance-ui";
import { MoneyInput } from "../../components/MoneyInput";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { linesTotal, newLine, type LineText } from "./sheet-model";

/** Quanto costa e per che cosa: una riga per voce, e il totale quando le voci sono più di una. */
export function BudgetLinesForm({
  lines,
  onLines,
  categories,
  cur,
}: {
  lines: LineText[];
  onLines: (lines: LineText[]) => void;
  categories: RequestSheet["categories"];
  cur: string;
}) {
  const t = useT();
  const many = lines.length > 1;
  const set = (i: number, p: Partial<LineText>) => onLines(lines.map((l, j) => (j === i ? { ...l, ...p } : l)));
  return (
    <div className="flex flex-col gap-3">
      <ul className="m-0 flex list-none flex-col gap-3 p-0">
        {lines.map((l, i) => (
          <li key={l.id ?? `new-${i}`} className="flex flex-wrap items-start gap-3">
            <label className="flex w-36 flex-col gap-1">
              <span className="text-[13px] font-semibold">{t("requestBudget.cost")}</span>
              <MoneyInput
                aria-label={many ? t("requestBudget.costN", { n: i + 1 }) : t("requestBudget.cost")}
                value={l.amount}
                onValue={(amount) => set(i, { amount })}
              />
            </label>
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
          onClick={() => onLines([...lines, newLine(categories)])}
        >
          {t("requestBudget.addLine")}
        </button>
        {many && (
          <span className="text-[14px]">
            {t("requestBudget.total")} <strong className="tabular">{moneyExact(linesTotal(lines).cents, cur)}</strong>
          </span>
        )}
      </p>
    </div>
  );
}
