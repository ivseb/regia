import { api, financeApi, type FinOverview, type FinOverviewBudget } from "../../api";
import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { today } from "./finance-parts";

/** Da dove parte il percorso guidato di una richiesta: esercizio, bozza già aperta, esercizi con un budget. */
export type BudgetGuide = { fiscalYearId: string | undefined; openBudgetId: string | null; hasBudgetIn: string[] };

export function useBudgetGuide(ov: FinOverview, richiesta?: string): BudgetGuide | null {
  const mine = useQuery({
    queryKey: ["finance", "budgets", "element", richiesta ?? ""],
    queryFn: () => financeApi.budgets({ element: richiesta, all: true }),
    enabled: !!richiesta,
  });
  const el = useQuery({
    queryKey: ["element", richiesta ?? ""],
    queryFn: () => api.element(richiesta!),
    enabled: !!richiesta,
    retry: false,
  });
  return useMemo(() => {
    if (!richiesta || !mine.data || el.isPending) return null;
    const items = mine.data.items;
    const open = items.find((b) => b.status === "draft" || b.status === "submitted");
    const periodId = el.data?.demand?.budget_period_id;
    const periodFY = periodId
      ? (ov as FinOverviewBudget).periods?.find((p) => p.id === periodId)?.fiscal_year_id
      : undefined;
    const usable = (id?: string) =>
      id && ov.fiscal_years.some((f) => f.id === id && f.status !== "closed") ? id : undefined;
    const today_ = today();
    const current = ov.fiscal_years.find(
      (f) => f.start_date <= today_ && f.end_date >= today_ && f.status !== "closed",
    )?.id;
    return {
      fiscalYearId: open?.fiscal_year_id ?? usable(periodFY) ?? usable(items[0]?.fiscal_year_id) ?? current,
      openBudgetId: open?.id ?? null,
      hasBudgetIn: [...new Set(items.map((b) => b.fiscal_year_id))],
    };
  }, [richiesta, mine.data, el.isPending, el.data, ov]);
}
