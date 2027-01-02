import { Link } from "@tanstack/react-router";
import type { BudgetDecided } from "../../api";
import { Trans } from "../../i18n/Trans";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { beyondDecision } from "./sheet-model";

/** Quanto ha deciso la campagna dell'anno, e se il budget chiede di più: lo legge chi lo scrive e chi lo firma. */
export function DecidedNote({
  decided: d,
  cents,
  cur,
  writing,
}: {
  decided: BudgetDecided;
  /** Quanto chiede il budget in tutto, anni dopo compresi. */
  cents: number;
  cur?: string;
  writing?: boolean;
}) {
  const t = useT();
  const beyond = beyondDecision(d, cents);
  return (
    <div className="max-w-2xl border-l-2 border-accent pl-3 text-[13.5px]" data-testid="budget-decided">
      <p className="m-0">
        <Trans
          k={
            !d.inside
              ? "requestBudget.decidedOut"
              : d.later_cents > 0
                ? "requestBudget.decidedLater"
                : "requestBudget.decided"
          }
          params={{ later: moneyExact(d.later_cents, cur) }}
          slots={{
            amount: <strong className="tabular">{moneyExact(d.amount_cents, cur)}</strong>,
            campaign: (
              <Link to="/campaigns/$id" params={{ id: d.campaign_id }} className="text-accent underline">
                {d.campaign}
              </Link>
            ),
          }}
        />
        {d.inside &&
          d.asked_cents > d.amount_cents &&
          ` ${t("requestBudget.decidedAsked", { asked: moneyExact(d.asked_cents, cur) })}`}
        {d.note && ` ${t(d.inside ? "requestBudget.decidedLeft" : "requestBudget.decidedWhy", { note: d.note })}`}
      </p>
      {d.approved && d.inside && beyond <= 0 && writing && <p className="m-0">{t("requestBudget.decidedSigned")}</p>}
      {beyond > 0 && (
        <p className="m-0 font-semibold text-flag" aria-live="polite">
          {t("requestBudget.beyondDecided", { amount: moneyExact(beyond, cur) })}
          {writing && ` ${t("requestBudget.beyondSeen")}`}
        </p>
      )}
    </div>
  );
}
