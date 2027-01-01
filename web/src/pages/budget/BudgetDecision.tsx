import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { budgetOfStep } from "../../api/budgetDecisionApi";
import { moneyAskApi, moneyAskKeys } from "../../api/moneyAskApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { AskInDecision } from "./AskInDecision";
import { BudgetInDecision } from "./BudgetInDecision";

type Props = {
  stepId?: string;
  historical?: boolean;
  defaultOpen?: boolean;
  children?: ReactNode;
};

/** Per gli altri tipi di decisione i comandi non dipendono dalla lettura di un budget. */
export function BudgetDecision({ stepId, ...props }: Props) {
  return stepId ? <BudgetStep key={stepId} stepId={stepId} {...props} /> : props.children;
}

// La stessa firma può cambiare il piano. Solo una risposta riuscita con ask nullo esclude la variazione.
function BudgetStep({ stepId, historical, defaultOpen, children }: Props & { stepId: string }) {
  const t = useT();
  const budget = useQuery({
    queryKey: ["approval-budget", stepId],
    queryFn: () => budgetOfStep(stepId),
    staleTime: 30_000,
  });
  const context = useQuery({
    queryKey: moneyAskKeys.step(stepId),
    queryFn: () => moneyAskApi.ofStep(stepId),
    enabled: !historical,
  });
  const error = budget.error ?? (!historical ? context.error : null);
  if (error) {
    const retry = () => {
      if (budget.error) void budget.refetch();
      if (!historical && context.error) void context.refetch();
    };
    return (
      <div role="alert">
        <ErrorNote error={error} />
        <button
          type="button"
          className="btn touch-44"
          disabled={budget.isFetching || context.isFetching}
          onClick={retry}
        >
          {t("moneyAsk.sign.retry")}
        </button>
      </div>
    );
  }
  if (!budget.data || (!historical && !context.data)) return <Loading className="text-muted" />;
  return (
    <>
      {!historical && context.data && <AskInDecision {...context.data} />}
      <BudgetInDecision stepId={stepId} review={budget.data} defaultOpen={defaultOpen} />
      {children}
    </>
  );
}
