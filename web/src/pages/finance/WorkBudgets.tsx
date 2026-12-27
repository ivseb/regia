import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { financeApi, type BudgetKind, type FinOverview, type WorkMoney } from "../../api";
import { useT } from "../../i18n/react";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import { BudgetDetail } from "./BudgetDetail";
import { NewBudget } from "./NewBudget";
import { OutcomeTag, Status, useInvalidate, type WithOutcome } from "./finance-parts";

/** I budget chiesti per un lavoro in un esercizio: si apre quello che interessa, o se ne chiede uno nuovo. */
export function WorkBudgets({ ov, yearId, w }: { ov: FinOverview; yearId: string; w: WorkMoney }) {
  const t = useT();
  const invalidate = useInvalidate();
  const [selected, setSelected] = useState("");
  const [unsent, setUnsent] = useState<unknown>();
  const list = useQuery({
    queryKey: ["finance", "budgets", yearId, w.budget_key],
    queryFn: () => financeApi.budgets({ fiscal_year: yearId, element: w.budget_key, all: true }),
  });
  const items = list.data?.items ?? [];
  const pending = items.find((b) => b.status === "draft" || b.status === "submitted");
  const approved = items.find((b) => b.status === "approved" && b.kind !== "forecast");
  const more = useSingleSubmission({
    mutationFn: (kind: BudgetKind) => financeApi.createBudget({ element: w.budget_key, fiscal_year_id: yearId, kind }),
    onSuccess: (b) => {
      invalidate();
      setSelected(b.id);
    },
  });
  if (list.error) return <ErrorNote error={list.error} />;
  if (!list.data) return null;
  return (
    <div className="flex flex-col gap-3">
      {items.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0" aria-label={t("money.budgets")}>
          {items.map((b) => (
            <li
              key={b.id}
              className="flex flex-wrap items-baseline gap-x-4 gap-y-1 border-b border-hair py-1.5 text-[13px]"
            >
              <button
                type="button"
                className="text-accent underline max-md:min-h-11"
                aria-expanded={selected === b.id}
                onClick={() => {
                  setSelected(selected === b.id ? "" : b.id);
                  setUnsent(undefined);
                }}
              >
                {t(b.kind === "forecast" ? "money.forecastLines" : "money.budgetLines", { n: b.version })}
              </button>
              <strong className="tabular">{moneyExact(b.effective_cents, ov.settings.base_currency)}</strong>
              <span>
                <Status s={b.status} />
                <OutcomeTag b={b as WithOutcome} />
              </span>
            </li>
          ))}
        </ul>
      )}
      {selected && (
        <BudgetDetail
          key={selected}
          id={selected}
          ov={ov}
          unsent={unsent}
          onClose={() => setSelected("")}
          onSelect={setSelected}
        />
      )}
      {ov.can_write && approved && !pending && !selected && (
        <button
          type="button"
          className={`btn self-start ${w.left_cents < 0 ? "btn-primary" : ""}`}
          disabled={more.isPending}
          onClick={() => more.mutate("revised")}
        >
          {t("money.askMore")}
        </button>
      )}
      {ov.can_write && !approved && !pending && (
        <NewBudget
          key={w.budget_key}
          ov={ov}
          fyID={yearId}
          richiesta={w.budget_key}
          onCreated={(id, error) => {
            setSelected(id);
            setUnsent(error);
          }}
        />
      )}
      <ErrorNote error={more.error} />
    </div>
  );
}
