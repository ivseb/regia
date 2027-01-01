import { Link } from "@tanstack/react-router";
import type { Budget, Overview } from "../../api/projectsApi";
import { statusLabel, versionLabel } from "../../components/finance-ui";
import { SectionTitle } from "../../components/ui";
import { Trans } from "../../i18n/Trans";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { useMe } from "../../shell";
import { BudgetSheet, nothingToRead, useBudgetSheet } from "../budget/BudgetSheet";
import { WorkFigures } from "../finance/WorkFigures";
import { WorkValue } from "../finance/WorkValue";
import { PlanMoneyLine } from "./PlanMoneyLine";
import { ItemLink } from "./shared";

/**
 * «Budget e costi» del progetto: gli stessi cinque numeri della sua richiesta. Il budget si scrive nella richiesta; un
 * progetto nato senza richiesta ha il suo, e lo scrive qui chi segue la finanza.
 */
export function ProjectBudget({ data, refKey }: { data: Overview; refKey: string }) {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const finance = perms.includes("*") || perms.includes("finance.read");
  const b = data.numbers.budget;
  const budgets = b?.budgets ?? [];
  const requests = data.project.requests;
  const own = finance && (requests.length === 0 || budgets.some((v) => v.element_key === refKey));
  const sheet = useBudgetSheet(refKey, "", own);
  // Niente da leggere e niente da scrivere: che il budget manca, e chi lo prepara, lo dice l'avviso in testa.
  if (!b && (!own || sheet.isPending || (sheet.data && nothingToRead(sheet.data)))) return null;
  return (
    <section
      className="flex min-w-0 flex-col gap-4"
      aria-label={t("projects.passo5.budget.title")}
      data-testid="panoramica-budget"
    >
      <SectionTitle
        aside={
          finance ? (
            <Link
              to="/finance"
              search={{ tab: "costs", request: refKey }}
              className="text-[12.5px] text-accent underline"
            >
              {t("requestBudget.orders")}
            </Link>
          ) : undefined
        }
      >
        {t("projects.passo5.budget.title")}
      </SectionTitle>
      {b && <Figures b={b} />}
      {data.numbers.plan_money && <PlanMoneyLine m={data.numbers.plan_money} currency={b?.currency ?? "EUR"} />}
      {requests.length > 0 && !own && (
        <p className="m-0 flex flex-wrap items-baseline gap-x-1.5 text-[13.5px]">
          {requests.map((r) => (
            <Trans key={r.key} k="requestBudget.inProject" slots={{ request: <ItemLink itemKey={r.key} /> }} />
          ))}
        </p>
      )}
      {budgets.length > 0 && !own && (
        <ul className="m-0 max-w-xl list-none p-0 text-[13px]" aria-label={t("projects.passo5.budget.versions")}>
          {budgets.map((v) => (
            <li key={v.id} className="flex flex-wrap items-baseline gap-x-3 border-b border-hair py-1.5">
              <span>
                {t("projects.passo5.budget.version", {
                  year: v.fiscal_year,
                  version: versionLabel(v.version, v.kind),
                })}
              </span>
              <span>{statusLabel(v.status)}</span>
              <span className="ml-auto tabular">{moneyExact(v.total_cents, b!.currency)}</span>
            </li>
          ))}
        </ul>
      )}
      {own && <BudgetSheet refKey={refKey} project />}
      {b && (
        <WorkValue
          refKey={refKey}
          cur={b.currency}
          used={b.spent_cents + b.committed_cents}
          planned={data.numbers.by_mode.length > 0}
        />
      )}
    </section>
  );
}

function Figures({ b }: { b: Budget }) {
  const t = useT();
  const eur = (v: number) => moneyExact(v, b.currency);
  const approved = b.approved_cents ?? 0;
  return (
    <div className="flex flex-col gap-2">
      <WorkFigures
        currency={b.currency}
        w={{
          estimate_low_cents: b.estimate_low_cents ?? 0,
          estimate_high_cents: b.estimate_high_cents ?? 0,
          approved_cents: approved,
          returned_cents: b.returned_cents ?? 0,
          ordered_cents: b.committed_cents,
          spent_cents: b.spent_cents,
          left_cents: approved - b.committed_cents - b.spent_cents,
        }}
      />
      {b.unlocked_cents != null && (
        <p className="m-0 text-[13px]">
          {t("projects.tranche.overview.unlocked", { amount: eur(b.unlocked_cents) })}
          {b.spent_cents > b.unlocked_cents && (
            <span className="text-flag"> · {t("planMoney.beyondUnlocked", { spent: eur(b.spent_cents) })}</span>
          )}
        </p>
      )}
      {b.pending_cents != null && (
        <p className="m-0 text-[13px]">{t("projects.passo5.budget.pending", { amount: eur(b.pending_cents) })}</p>
      )}
      {b.forecast_cents != null && (
        <p className="m-0 text-[13px]">{t("requestBudget.forecast", { amount: eur(b.forecast_cents) })}</p>
      )}
    </div>
  );
}
