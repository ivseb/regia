import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, financeApi, type ElementDetail, type FinTotals } from "../../api";
import type { ApprovalRequestMore } from "../../api/approvalsApi";
import type { RequestSheet } from "../../api/budgetSheetApi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { BudgetChiDecide } from "../budget/BudgetChiDecide";
import { BudgetSheet, nothingToRead, useBudgetSheet } from "../budget/BudgetSheet";
import { MoneyByCategory } from "./MoneyByCategory";
import { WorkFigures } from "./WorkFigures";
import { WorkValue } from "./WorkValue";

/**
 * «Budget e costi» della richiesta: i cinque numeri del lavoro, uguali a quelli del suo progetto, e il budget, che si scrive
 * qui. Gli importi sono aggregati e li legge chi vede la richiesta; fatture, persone e tariffe restano nella Finanza.
 */
export function RequestFinance({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const key = detail.element.key || detail.element.id;
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["finance", "totals", key], queryFn: () => financeApi.totals(key) });
  const sheet = useBudgetSheet(key, "");
  if (q.error) return <ErrorNote error={q.error} />;
  if (!q.data) return null;
  const d = q.data;
  const pending = (detail.approvals as ApprovalRequestMore[]).filter(
    (r) => r.status === "pending" && r.subject === "budget",
  );
  // Il periodo di competenza della richiesta segue l'anno del suo budget: lo leggono i controlli delle fasi e il portafoglio.
  const alignPeriod = (sheet: RequestSheet) => {
    const period =
      sheet.areas.find((a) => a.id === sheet.area_id)?.period_id ??
      sheet.years.find((y) => y.id === sheet.fiscal_year_id)?.period_id;
    if (!period || !detail.can_write || detail.demand?.budget_period_id === period) return;
    api.updateDemand(detail.element.id, { budget_period_id: period }).then(
      () => qc.invalidateQueries({ queryKey: ["element", key] }),
      () => undefined, // un dato fermo in questa fase non toglie valore al budget appena salvato
    );
  };
  const empty = !hasFigures(d) && pending.length === 0 && d.by_category.length === 0 && !d.ev_enabled;
  if (empty && (sheet.isPending || (sheet.data && nothingToRead(sheet.data)))) return null;
  return (
    <section className="flex flex-col gap-4" aria-label={t("requestBudget.title")}>
      <SectionTitle
        aside={
          d.can_see_details ? (
            <span className="flex flex-wrap gap-x-3 text-[12.5px]">
              {d.budgets.length > 0 && (
                <Link to="/finance" search={{ request: key }} className="text-accent underline">
                  {t("requestBudget.versions")}
                </Link>
              )}
              <Link to="/finance" search={{ tab: "costs", request: key }} className="text-accent underline">
                {t("requestBudget.orders")}
              </Link>
            </span>
          ) : undefined
        }
      >
        {t("requestBudget.title")}
      </SectionTitle>
      <TotalFigures d={d} />
      {pending.map((r) => (
        <BudgetChiDecide
          key={r.id}
          elementKey={key}
          requestId={r.id}
          onDone={() => void qc.invalidateQueries({ queryKey: ["finance"] })}
        />
      ))}
      <BudgetSheet refKey={key} unit={detail.demand?.requesting_unit} onSaved={alignPeriod} />
      <MoneyByCategory rows={d.by_category} cur={d.currency} />
      {/* Si accende nel progetto: qui c'è solo per una richiesta che lo segue già. */}
      {d.ev_enabled && <WorkValue refKey={key} cur={d.currency} used={d.actual_cents + d.committed_cents} />}
    </section>
  );
}

function hasFigures(d: FinTotals): boolean {
  return !!(d.estimate_low_cents || d.estimate_high_cents || d.approved_cents || d.actual_cents || d.committed_cents);
}

/** I cinque numeri, solo quando almeno uno dice qualcosa. */
function TotalFigures({ d }: { d: FinTotals }) {
  const t = useT();
  const approved = d.approved_cents ?? 0;
  if (!hasFigures(d)) return null;
  return (
    <div className="flex flex-col gap-2">
      <WorkFigures
        currency={d.currency}
        w={{
          estimate_low_cents: d.estimate_low_cents ?? 0,
          estimate_high_cents: d.estimate_high_cents ?? 0,
          approved_cents: approved,
          returned_cents: d.returned_cents,
          ordered_cents: d.committed_cents,
          spent_cents: d.actual_cents,
          left_cents: approved - d.committed_cents - d.actual_cents,
        }}
      />
      {d.forecast_cents != null && (
        <p className={`m-0 text-[13px] ${approved && d.forecast_cents > approved ? "font-semibold text-danger" : ""}`}>
          {t("requestBudget.forecast", { amount: moneyExact(d.forecast_cents, d.currency) })}
        </p>
      )}
    </div>
  );
}
