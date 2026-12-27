import type { ClosureLine } from "../../api";
import { useT } from "../../i18n/react";
import { mny } from "./budget-ui";
import { closingColumns, closingRows } from "./closing-model";

/** Che cosa succede ai soldi di ogni area: solo le aree che ne hanno e solo le colonne che dicono qualcosa. */
export function ClosingLines({ lines, cur }: { lines: ClosureLine[]; cur: string }) {
  const t = useT();
  const rows = closingRows(lines);
  const columns = closingColumns(rows);
  const amount = (v: number) => (v ? mny(v, cur) : "—");
  const right = "px-2 py-1 text-right";
  if (rows.length === 0) return null;
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse text-[12.5px] tabular">
        <caption className="sr-only">{t("budget.close.caption")}</caption>
        <thead>
          <tr className="label text-left">
            <th scope="col" className="border-b-2 border-rule py-1 pr-2">
              {t("budget.col.node")}
            </th>
            <th scope="col" className={`hidden border-b-2 border-rule md:table-cell ${right}`}>
              {t("budget.col.allocated")}
            </th>
            <th scope="col" className={`hidden border-b-2 border-rule md:table-cell ${right}`}>
              {t("budget.col.committed")}
            </th>
            {columns.map((c) => (
              <th key={c} scope="col" className={`border-b-2 border-rule ${right}`}>
                {t(`budget.close.${c}`)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((l) => (
            <tr key={l.allocation_id} className="border-b border-hair align-top">
              <th
                scope="row"
                className="py-1 pr-2 text-left font-normal"
                style={{ paddingLeft: `${Math.min(l.depth, 6) * 14}px` }}
              >
                {l.kind === "root" ? t("budget.close.root") : l.label}
                {l.policy_source === "node" && (
                  <span className="block text-[11.5px] text-muted">
                    {t(`budget.policy.${l.policy}`)}, {t("budget.close.nodePolicy")}
                  </span>
                )}
                {l.open_orders_cents > 0 && (
                  <span className="block text-[11.5px] text-flag">
                    {t("budget.close.openOrders", { amount: mny(l.open_orders_cents, cur) })}
                  </span>
                )}
                {l.over_cents > 0 && (
                  <span className="block text-[11.5px] text-flag">
                    {t("budget.close.over", { amount: mny(l.over_cents, cur) })}
                  </span>
                )}
              </th>
              <td className={`hidden md:table-cell ${right}`}>{mny(l.allocated_cents, cur)}</td>
              <td className={`hidden md:table-cell ${right}`}>{amount(l.committed_cents)}</td>
              {columns.map((c) => (
                <td key={c} className={right}>
                  {amount(l[`${c}_cents`])}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
