import { Link } from "@tanstack/react-router";
import type { BudgetWaiting } from "../../api";
import { Trans } from "../../i18n/Trans";

/** Perché il budget non va ancora in approvazione: al posto del pulsante, prima che qualcuno lo prema. */
export function WaitingNote({ waiting }: { waiting: BudgetWaiting }) {
  return (
    <p className="m-0 max-w-2xl border-l-2 border-accent pl-3 text-[13.5px]" data-testid="budget-waits">
      <Trans
        k="requestBudget.waits"
        slots={{
          campaign: (
            <Link to="/campaigns/$id" params={{ id: waiting.campaign_id }} className="text-accent underline">
              {waiting.campaign}
            </Link>
          ),
        }}
      />
    </p>
  );
}
