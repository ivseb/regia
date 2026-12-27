import type { FinTotals } from "../../api";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";

/** Approvato, ordinato e speso per categoria di costo; serve solo quando le categorie sono più di una. */
export function MoneyByCategory({ rows, cur }: { rows: FinTotals["by_category"]; cur: string }) {
  const t = useT();
  if (rows.length < 2) return null;
  const head = "border-b-2 border-rule px-2 py-1 text-right font-semibold";
  return (
    <details>
      <summary className="cursor-pointer text-[13px]">{t("budget.reqfin.byCategory", { count: rows.length })}</summary>
      <div className="mt-1.5 overflow-x-auto">
        <table className="w-full max-w-xl border-collapse text-[13px] tabular">
          <thead>
            <tr>
              <th scope="col" className="border-b-2 border-rule py-1 pr-2 text-left font-semibold">
                {t("budget.reqfin.category")}
              </th>
              <th scope="col" className={head}>
                {t("money.word.approved")}
              </th>
              <th scope="col" className={`${head} hidden sm:table-cell`}>
                {t("money.word.ordered")}
              </th>
              <th scope="col" className={head}>
                {t("money.word.spent")}
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((c) => (
              <tr key={c.cost_category_id} className="border-b border-hair">
                <td className="py-1 pr-2">{c.category}</td>
                <td className="px-2 py-1 text-right">{moneyExact(c.budget_cents, cur)}</td>
                <td className="hidden px-2 py-1 text-right sm:table-cell">{moneyExact(c.committed_cents, cur)}</td>
                <td
                  className={`px-2 py-1 text-right ${c.actual_cents > c.budget_cents ? "font-semibold text-danger" : ""}`}
                >
                  {moneyExact(c.actual_cents, cur)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </details>
  );
}
