import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { campagnaApi } from "../../api/campagnaApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { closingGaps } from "./closing-model";

/** Prima di chiudere: che cosa è rimasto a metà, con i nomi e che cosa comporta. Avvisa, non ferma. */
export function ClosingGaps({ campaign }: { campaign: string }) {
  const t = useT();
  const q = useQuery({ queryKey: ["campagne", campaign, "censimento"], queryFn: () => campagnaApi.census(campaign) });
  if (q.isLoading) return <Loading />;
  if (q.error) return <ErrorNote error={q.error} />;
  const gaps = closingGaps(q.data?.items ?? []);
  return (
    <section aria-label={t("campaign.close.before")} className="flex flex-col gap-3" data-testid="prima-di-chiudere">
      <h3 className="m-0 text-[14px] font-bold">{t("campaign.close.before")}</h3>
      {gaps.length === 0 && <p className="m-0 text-[13.5px] text-ok">{t("campaign.close.complete")}</p>}
      {gaps.map((g) => (
        <div key={g.kind} className="flex flex-col gap-1 border-l-2 border-flag pl-3 text-[13.5px]" data-gap={g.kind}>
          <p className="m-0">
            <strong>{t(`campaign.close.gap.${g.kind}`, { count: g.items.length })}</strong>{" "}
            {t(`campaign.close.gapHelp.${g.kind}`)}
          </p>
          <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
            {g.items.map((i) => (
              <li key={i.id} className="flex items-baseline justify-between gap-3">
                <Link to="/e/$key" params={{ key: i.key }} className="min-w-0 break-words text-accent">
                  {i.key} · {i.title}
                </Link>
                {i.amount_cents > 0 && (
                  <span className="whitespace-nowrap tabular">
                    {g.kind === "belowMin"
                      ? t("campaign.close.minimum", {
                          amount: moneyExact(i.amount_cents + i.later_cents),
                          minimum: moneyExact(i.estimate_low_cents ?? i.estimate_high_cents),
                        })
                      : moneyExact(i.amount_cents)}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </div>
      ))}
    </section>
  );
}
