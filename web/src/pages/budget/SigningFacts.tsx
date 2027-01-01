import type { Budget, BudgetDecided } from "../../api";
import type { SigningBasis, Objection } from "../../api/signingBasis";
import { BelowMinimum, EstimateLine } from "../../components/EstimateLine";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { DecidedNote } from "./DecidedNote";

function Dissent({ o }: { o: Objection }) {
  const t = useT();
  const low = o.low_cents == null || o.low_cents === o.high_cents ? "" : `${moneyExact(o.low_cents)} – `;
  const p = { who: o.by, amount: `${low}${moneyExact(o.high_cents)}` };
  return (
    <div className="border-l-2 border-flag pl-3 [overflow-wrap:anywhere]" data-testid="firma-non-basta">
      <p className="m-0 font-semibold">{t(o.same ? "budgetDecision.notEnough" : "budgetDecision.otherEstimate", p)}</p>
      <p className="m-0">«{o.reason}»</p>
      {o.declined && (
        <p className="m-0 text-muted">
          {t("budgetDecision.declined", { who: o.declined_by ?? "", reason: o.declined })}
        </p>
      )}
    </div>
  );
}

/** Ciò che chi firma un budget deve avere davanti senza aprire niente: se basta al lavoro, e se chi paga li ha. */
export function SigningFacts({
  basis: b,
  budget,
  previous,
  decided,
}: {
  basis: SigningBasis;
  budget: Budget;
  previous: Budget | null;
  decided: BudgetDecided | null;
}) {
  const t = useT();
  const before = previous?.status === "approved" ? previous.total_cents + previous.later_cents : null;
  const more = before == null ? 0 : b.amount_cents - before;
  const missing = b.payer ? b.payer.need_cents - b.payer.free_cents : 0;
  return (
    <div className="flex flex-col gap-1 text-[13.5px]" data-testid="firma-fatti">
      {before != null && (
        <p className="m-0">
          {t("budgetDecision.fromTo", { before: moneyExact(before), after: moneyExact(b.amount_cents) })}{" "}
          {more > 0 && <strong>{t("budgetDecision.more", { amount: moneyExact(more) })}</strong>}
        </p>
      )}
      {before != null && budget.note && (
        <p className="m-0 [overflow-wrap:anywhere]">{t("budgetDecision.why", { note: budget.note })}</p>
      )}
      {b.spent_cents || b.ordered_cents ? (
        <p className="m-0">
          {t(b.ordered_cents ? "budgetDecision.spentOrdered" : "budgetDecision.spent", {
            spent: moneyExact(b.spent_cents ?? 0),
            ordered: moneyExact(b.ordered_cents ?? 0),
          })}
        </p>
      ) : null}
      {decided && <DecidedNote decided={decided} cents={b.amount_cents} />}
      {b.estimate && (
        <p className="m-0">
          <EstimateLine e={b.estimate} />
        </p>
      )}
      {b.estimate?.below_min && (
        <p className="m-0 font-semibold">
          <BelowMinimum e={b.estimate} />
        </p>
      )}
      {b.objection && <Dissent o={b.objection} />}
      {b.payer && (
        <p className={`m-0 font-semibold ${missing > 0 ? "text-danger" : "text-ok"}`} data-testid="firma-chi-paga">
          {missing > 0
            ? t("budgetDecision.payerShort", { payer: b.payer.name, amount: moneyExact(missing) })
            : t("budgetDecision.payerHas", {
                payer: b.payer.name,
                free: moneyExact(b.payer.free_cents),
                need: moneyExact(b.payer.need_cents),
              })}{" "}
          {missing <= 0 && b.payer.pending_cents > b.payer.free_cents - b.payer.need_cents && (
            <span className="font-normal text-flag">
              {t("budgetDecision.payerCrowded", { amount: moneyExact(b.payer.pending_cents) })}
            </span>
          )}
        </p>
      )}
    </div>
  );
}
