import type { CampaignResult } from "../api/reportApi";
import { useT } from "../i18n/react";
import { moneyExact } from "../lib/money";

/** Che cosa ha avuto la richiesta dalla campagna, a campagna chiusa: prima gli importi sono proposte che cambiano. */
export function CampaignDecision({ r }: { r: CampaignResult }) {
  const t = useT();
  const less = r.won && r.amount_cents < r.asked_cents;
  return (
    <p
      role="note"
      data-testid="esito-campagna"
      className={`m-0 max-w-3xl border-l-[3px] bg-sel/40 px-3 py-2 ${r.won ? "border-ok" : "border-flag"}`}
    >
      <span className="font-semibold">
        {r.won
          ? t(less ? "summary.race.wonLess" : "summary.race.won", {
              campaign: r.campaign,
              amount: moneyExact(r.amount_cents),
              asked: moneyExact(r.asked_cents),
            })
          : t("summary.race.leftOut", { campaign: r.campaign })}
      </span>{" "}
      {r.won && r.later_cents > 0 && <span>{t("summary.race.later", { later: moneyExact(r.later_cents) })} </span>}
      {r.won && (r.waits || r.approved) && <span>{t(r.waits ? "summary.race.waits" : "summary.race.approved")} </span>}
      {r.note && <span>{t(r.won ? "summary.race.wonNote" : "summary.race.leftOutNote", { note: r.note })}</span>}
    </p>
  );
}
