import type { OpenDecision } from "../../api";
import { useT } from "../../i18n/react";
import { mny } from "./budget-ui";

/** Le decisioni sui soldi del periodo che la chiusura lascerebbe a metà, con chi le aspetta e quanto valgono. */
export function OpenDecisions({ items, cur }: { items: OpenDecision[]; cur: string }) {
  const t = useT();
  if (items.length === 0) return null;
  return (
    <div className="flex flex-col gap-1 border-l-4 border-flag pl-3" data-testid="chiusura-da-decidere">
      <p className="m-0 font-semibold">{t("budget.close.open.title")}</p>
      <ul className="m-0 flex list-disc flex-col gap-0.5 pl-5 text-[13px]">
        {items.map((d, i) => (
          <li key={i}>
            {t(`budget.close.open.${d.kind}`, {
              work: d.work,
              place: d.place,
              towards: d.towards,
              amount: mny(d.amount_cents, cur),
            })}
          </li>
        ))}
      </ul>
      <p className="m-0 max-w-[75ch] text-[12.5px] text-muted">{t("budget.close.open.help")}</p>
    </div>
  );
}
