import type { Budget } from "../../api";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";

/** L'ultima firma ha approvato meno di quanto presentato: di quanto, e perché. */
export function ReducedNote({ budget: b }: { budget: Budget }) {
  const t = useT();
  if (b.presented_cents == null || b.status === "draft") return null;
  return (
    <p className="m-0 text-[13px]" data-testid="budget-ridotto">
      <span className="font-semibold">
        {t("budget.importo.reduced", {
          presented: moneyExact(b.presented_cents),
          approved: moneyExact(b.total_cents + b.later_cents),
        })}
      </span>
      {b.reduction_reason && <span className="text-muted"> — {b.reduction_reason}</span>}
    </p>
  );
}
