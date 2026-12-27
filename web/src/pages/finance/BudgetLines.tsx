import { MoneyInput } from "../../components/MoneyInput";
import type { FinOverview } from "../../api";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { parseAmount } from "../../lib/money";
import { money } from "../../components/finance-ui";
import { Field } from "./finance-parts";
import type { EditLine } from "./budget-lines";

/** Righe del budget: categoria, mese (vuoto = intero esercizio), fonte, importo. */
export function LinesEditor({
  ov,
  lines,
  setLines,
}: {
  ov: FinOverview;
  lines: EditLine[];
  setLines: (l: EditLine[]) => void;
}) {
  const t = useT();
  const cats = ov.categories.filter((c) => c.active);
  const set = (i: number, patch: Partial<EditLine>) =>
    setLines(lines.map((l, j) => (j === i ? { ...l, ...patch } : l)));
  const total = lines.reduce((s, l) => s + (parseAmount(l.amount) ?? 0), 0);
  return (
    <div className="flex flex-col gap-2">
      {lines.map((l, i) => (
        <div
          key={i}
          className="grid grid-cols-2 gap-2 border-b border-hair pb-2 sm:grid-cols-[minmax(0,2fr)_9rem_minmax(0,1.3fr)_8rem_auto] sm:items-end"
        >
          <Field label={t("budget.fin.categoria")}>
            <Select
              className="field"
              value={l.cost_category_id}
              onChange={(e) => set(i, { cost_category_id: e.target.value })}
            >
              {cats.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name} · {c.nature.toUpperCase()}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t("budget.fin.mese")}>
            <input
              className="field"
              type="month"
              value={l.period}
              onChange={(e) => set(i, { period: e.target.value })}
            />
          </Field>
          <Field label={t("budget.fin.fonte")}>
            <Select
              className="field"
              value={l.funding_source_id}
              onChange={(e) => set(i, { funding_source_id: e.target.value })}
            >
              <option value="">—</option>
              {ov.funding_sources
                .filter((f) => f.active || f.id === l.funding_source_id)
                .map((f) => (
                  <option key={f.id} value={f.id}>
                    {f.active ? f.name : t("budget.fin.sourceOff", { name: f.name })}
                  </option>
                ))}
            </Select>
          </Field>
          <Field label={t("budget.fin.amountLabel", { currency: ov.settings.base_currency })}>
            <MoneyInput required value={l.amount} onValue={(text) => set(i, { amount: text })} />
          </Field>
          <button
            type="button"
            className="btn btn-danger justify-center"
            aria-label={t("budget.fin.removeLineN", { n: i + 1 })}
            onClick={() => setLines(lines.filter((_, j) => j !== i))}
          >
            {t("budget.fin.remove")}
          </button>
        </div>
      ))}
      <div className="flex items-center justify-between gap-3">
        <button
          type="button"
          className="text-[12.5px] text-accent underline"
          onClick={() =>
            setLines([
              ...lines,
              { cost_category_id: cats[0]?.id ?? "", funding_source_id: "", period: "", amount: "", note: "" },
            ])
          }
        >
          {t("budget.fin.addLine")}
        </button>
        <span className="text-[12.5px]">
          {t("budget.fin.totale")}{" "}
          <span className="font-mono font-semibold tabular">{money(total, ov.settings.base_currency, true)}</span>
        </span>
      </div>
    </div>
  );
}
