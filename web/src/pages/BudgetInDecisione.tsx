// Le righe del budget per chi lo decide (verifica di usabilità, G6; internal/api/approvazioni_budget.go):
// lo sponsor non ha il permesso della finanza, ma vede le voci della versione in decisione e cosa cambia
// rispetto alla precedente.
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { call, type Budget } from "../api";
import { ErrorNote, Loading } from "../ui";
import { moneyExact } from "../money";
import { useT } from "../i18n/react";
import { versionLabel } from "./finance-ui";

type BudgetReview = {
  budget: Budget;
  previous: Budget | null;
  changes: { category: string; before_cents: number; after_cents: number }[];
};

const budgetOfStep = (stepId: string) => call<BudgetReview>("GET", `/approvals/steps/${encodeURIComponent(stepId)}/budget`);

export function BudgetInDecisione({ stepId, defaultOpen = false }: { stepId: string; defaultOpen?: boolean }) {
  const t = useT();
  const [open, setOpen] = useState(defaultOpen);
  const q = useQuery({ queryKey: ["approval-budget", stepId], queryFn: () => budgetOfStep(stepId), enabled: open, staleTime: 30_000 });
  return (
    <div className="flex flex-col gap-2" data-testid="budget-in-decisione">
      <button type="button" className="self-start text-[12.5px] font-semibold text-accent underline" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? t("budgetDecisione.hide") : t("budgetDecisione.show")}
      </button>
      {open && q.isPending && <Loading className="text-muted" />}
      {open && q.error && <ErrorNote error={q.error} />}
      {open && q.data && (
        <div className="flex flex-col gap-2 text-[13px]">
          <table className="w-full border-collapse">
            <caption className="sr-only">{t("budgetDecisione.caption", { version: versionLabel(q.data.budget.version, q.data.budget.kind) })}</caption>
            <thead>
              <tr className="text-left text-[12px] text-muted">
                <th className="border-b border-hair py-1 font-normal">{t("budgetDecisione.category")}</th>
                <th className="hidden border-b border-hair py-1 font-normal sm:table-cell">{t("budgetDecisione.period")}</th>
                <th className="border-b border-hair py-1 text-right font-normal">{t("budgetDecisione.amount")}</th>
              </tr>
            </thead>
            <tbody>
              {(q.data.budget.lines ?? []).map((l) => (
                <tr key={l.id}>
                  <td className="border-b border-hair py-1">{l.category}{l.org_unit ? <span className="text-muted"> · {l.org_unit}</span> : null}</td>
                  <td className="hidden border-b border-hair py-1 text-muted sm:table-cell">{l.period ? l.period.slice(0, 7) : "—"}</td>
                  <td className="border-b border-hair py-1 text-right tabular">{moneyExact(l.amount_cents)}</td>
                </tr>
              ))}
              <tr>
                <td className="py-1 font-semibold">{t("budgetDecisione.total")}</td>
                <td className="hidden sm:table-cell" />
                <td className="py-1 text-right font-semibold tabular">{moneyExact(q.data.budget.total_cents)}</td>
              </tr>
            </tbody>
          </table>
          {q.data.previous ? (
            <div className="flex flex-col gap-1">
              <span className="font-semibold">
                {t("budgetDecisione.vsPrevious", { version: versionLabel(q.data.previous.version, q.data.previous.kind), before: moneyExact(q.data.previous.total_cents), after: moneyExact(q.data.budget.total_cents) })}
              </span>
              {q.data.changes.length === 0 ? (
                <span className="text-muted">{t("budgetDecisione.noChanges")}</span>
              ) : (
                <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
                  {q.data.changes.map((c) => (
                    <li key={c.category}>
                      {t("budgetDecisione.change", { category: c.category, before: moneyExact(c.before_cents), after: moneyExact(c.after_cents) })}
                    </li>
                  ))}
                </ul>
              )}
            </div>
          ) : (
            <span className="text-muted">{t("budgetDecisione.first")}</span>
          )}
          {q.data.budget.note && <p className="m-0 text-muted">{t("budgetDecisione.note", { note: q.data.budget.note })}</p>}
        </div>
      )}
    </div>
  );
}
