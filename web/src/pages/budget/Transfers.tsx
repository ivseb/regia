import { Fragment } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { budgetApi, type BudgetPeriod } from "../../api";
import { useT } from "../../i18n/react";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { OpenApproval, DecideTransfer } from "./BudgetChiDecide";
import { mny } from "./budget-ui";

/** Gli spostamenti di budget del periodo, con chi li deve ancora decidere. */
export function Transfers({ period, cur }: { period: BudgetPeriod; cur: string }) {
  const t = useT();
  const q = useQuery({ queryKey: ["budget", "transfers", period.id], queryFn: () => budgetApi.transfers(period.id) });
  const items = q.data?.items ?? [];
  const qc = useQueryClient();
  if (items.length === 0 && !q.error) return null;
  // La decisione muove gli importi dell'albero e toglie la voce da «Da fare».
  const refresh = () => {
    for (const k of [["budget"], ["inbox"], ["todo"], ["todo-count"]]) qc.invalidateQueries({ queryKey: k });
  };
  return (
    <section className="flex flex-col gap-2" aria-label={t("budget.transfers.title")}>
      <SectionTitle>{t("budget.transfers.title")}</SectionTitle>
      <ErrorNote error={q.error} />
      <div className="relative overflow-x-auto">
        <table className="w-full border-collapse text-[12.5px] tabular">
          <thead>
            <tr className="label text-left">
              <th scope="col" className="border-b-2 border-rule py-1 pr-2">
                {t("budget.transfers.from")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-2 py-1">
                {t("budget.transfers.to")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-2 py-1 text-right">
                {t("budget.transfers.amount")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-2 py-1">
                {t("budget.transfers.status")}
              </th>
              <th scope="col" className="hidden border-b-2 border-rule px-2 py-1 md:table-cell">
                {t("budget.transfers.reason")}
              </th>
            </tr>
          </thead>
          <tbody>
            {items.map((x) => (
              <Fragment key={x.id}>
                <tr className={x.approval ? "" : "border-b border-hair"}>
                  <td className="py-1 pr-2">{x.from || t("budgetAreas.moves.other")}</td>
                  <td className="px-2 py-1">{x.to || t("budgetAreas.moves.other")}</td>
                  <td className="px-2 py-1 text-right font-mono">{mny(x.amount_cents, cur)}</td>
                  <td
                    className={`px-2 py-1 ${x.status === "pending" ? "text-accent" : x.status === "rejected" || x.status === "cancelled" ? "text-muted" : ""}`}
                  >
                    {x.status === "approved" && x.approval_kind === "none"
                      ? t("budgetAreas.moves.done")
                      : t(`budget.transfers.st.${x.status}`)}
                    {x.status === "pending" && !x.approval && x.approval_kind !== "none" && (
                      <span className="block text-[11px] text-muted">
                        {t(`budget.transfers.by.${x.approval_kind}`)}
                      </span>
                    )}
                    {x.status === "pending" && x.approval_element && <OpenApproval elementKey={x.approval_element} />}
                  </td>
                  <td className="hidden px-2 py-1 text-muted md:table-cell">{x.reason}</td>
                </tr>
                {x.approval && (
                  <tr className="border-b border-hair">
                    <td colSpan={5} className="pt-1 pb-3">
                      {x.reason && <p className="m-0 mb-1.5 text-muted md:hidden">{x.reason}</p>}
                      <DecideTransfer approval={x.approval} onDone={refresh} />
                    </td>
                  </tr>
                )}
              </Fragment>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
