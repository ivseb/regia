import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { campagnaApi } from "../../api/campagnaApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { useStateName } from "../../lib/stateLabels";

/** Ciò che si approva con una campagna: le richieste dentro con i loro soldi, e che cosa succede con un sì. */
export function CampaignToDecide({ stepId, links = true }: { stepId: string; links?: boolean }) {
  const t = useT();
  const stateName = useStateName();
  const q = useQuery({ queryKey: ["campaign-step", stepId], queryFn: () => campagnaApi.ofStep(stepId) });
  if (q.isLoading) return <Loading />;
  if (q.error) return <ErrorNote error={q.error} />;
  const r = q.data!;
  const later = r.requests.some((x) => x.later_cents > 0);
  return (
    <div className="flex max-w-3xl flex-col gap-2 text-[13.5px]" data-testid="decisione-campagna">
      <p className="m-0">
        {t(r.later_cents > 0 ? "campaign.approval.sumLater" : "campaign.approval.sum", {
          count: r.requests.length,
          amount: moneyExact(r.amount_cents),
          year: r.fiscal_year,
          later: moneyExact(r.later_cents),
        })}
        {r.budget_cents != null &&
          ` ${t(r.fund ? "campaign.approval.ofFund" : "campaign.approval.ofYear", { budget: moneyExact(r.budget_cents), fund: r.fund })}`}
        {r.left_out > 0 &&
          ` ${t("campaign.approval.out", { count: r.left_out, amount: moneyExact(r.left_out_cents) })}`}
      </p>
      <table className="w-full border-collapse">
        <thead>
          <tr className="border-b border-hair text-left text-[12.5px] text-muted">
            <th className="py-1.5 pr-3 font-medium">{t("campaign.approval.colRequest")}</th>
            <th className="py-1.5 text-right font-medium">{r.fiscal_year}</th>
            {later && <th className="py-1.5 pl-3 text-right font-medium">{t("campaign.approval.colLater")}</th>}
          </tr>
        </thead>
        <tbody>
          {r.requests.map((x) => (
            <tr key={x.element_id} className="border-b border-hair align-top">
              <td className="py-1.5 pr-3 [overflow-wrap:anywhere]">
                {x.restricted ? (
                  t("campaign.approval.restricted")
                ) : links ? (
                  <Link to="/e/$key" params={{ key: x.key }} className="text-accent">
                    {x.key} · {x.title}
                  </Link>
                ) : (
                  `${x.key} · ${x.title}`
                )}
                {x.note && (
                  <span className="block text-[12.5px] text-muted">
                    {t("requestBudget.decidedLeft", { note: x.note })}
                  </span>
                )}
              </td>
              <td className="py-1.5 text-right whitespace-nowrap tabular">{moneyExact(x.amount_cents)}</td>
              {later && (
                <td className="py-1.5 pl-3 text-right whitespace-nowrap tabular">
                  {x.later_cents > 0 ? moneyExact(x.later_cents) : "–"}
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
      <p className="m-0 font-semibold">
        {t(r.move_to ? "campaign.approval.yesMove" : "campaign.approval.yes", { phase: stateName(r.move_to) })}
      </p>
    </div>
  );
}
