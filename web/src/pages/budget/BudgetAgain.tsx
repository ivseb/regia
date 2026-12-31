import type { ApprovalRequestMore } from "../../api/approvalsApi";
import { RemedyButton } from "../../components/Remedy";
import { useT } from "../../i18n/react";
import { useBudgetSheet } from "./BudgetSheet";

/**
 * Dopo un ritiro o un no, il budget è di nuovo una bozza: chi lo può scrivere trova qui la strada per continuare. Non compare
 * se nel frattempo il budget è stato rimandato o approvato.
 */
export function BudgetAgain({ request, elementKey }: { request: ApprovalRequestMore; elementKey: string }) {
  const t = useT();
  const closed = request.subject === "budget" && request.status !== "pending" && request.status !== "approved";
  const { data: sheet } = useBudgetSheet(elementKey, "", closed);
  const budget = sheet?.budget;
  if (!closed || !sheet?.can_edit || budget?.status !== "draft" || budget.approval_request_id !== request.id)
    return null;
  return (
    <div
      role="status"
      className="flex flex-wrap items-center gap-x-4 gap-y-2 border-l-[3px] border-accent bg-sel/40 px-3 py-2"
      data-testid="budget-da-correggere"
    >
      <span className="min-w-0 flex-1 basis-60">{t("requestBudget.again")}</span>
      <RemedyButton
        remedy={{ kind: "budget", label: t("requestBudget.fix") }}
        elementKey={elementKey}
        className="btn btn-primary touch-44"
      />
    </div>
  );
}
