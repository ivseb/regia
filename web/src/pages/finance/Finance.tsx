import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { ApiError, financeApi } from "../../api";
import { useT } from "../../i18n/react";
import { moduleOn } from "../../modules";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote } from "../../components/ui";
import { FinanceTabs, subTabActive, subTabClass } from "../../components/portfolio-ui";
import { BudgetTab } from "./Budgets";
import { CostsTab } from "./Costs";
import { EVTab } from "./EarnedValue";
import { ImportTab } from "./ImportCosts";
import { RatesTab } from "./Rates";
import { StructureTab } from "./Structure";

// Pagina Finanza: le schede, per chi ha finance.read; le modifiche chiedono finance.write (il server verifica).

// Pagina Finanza (docs/development/demand.md §9-10): esercizi, budget e trasferimenti;
// voci di costo con filtri; import CSV in due tempi; tariffe e ore; earned value; struttura.
// Solo per chi ha finance.read; le modifiche chiedono finance.write (il server verifica).
export type FinTab = "budget" | "costs" | "import" | "rates" | "ev" | "structure";

const TABS: FinTab[] = ["budget", "costs", "import", "rates", "ev", "structure"];

export function Finance({ tab, richiesta }: { tab: FinTab; richiesta?: string }) {
  const t = useT();
  const ov = useQuery({ queryKey: ["finance", "overview"], queryFn: financeApi.overview, retry: false });
  // Le tariffe servono solo a dare un costo alle ore: a timesheet spento la scheda non c'è.
  const hoursOn = moduleOn(useMe().data, "timesheet");
  const active = tab === "rates" && !hoursOn ? "budget" : tab;
  const forbidden = ov.error instanceof ApiError && ov.error.status === 403;
  return (
    <>
      <PageHeader path={t("budget.crumb.finance")} title={t("budget.finance.title")} />
      <FinanceTabs
        sub={
          <div role="tablist" aria-label={t("budget.fin.sezione")} className="flex shrink-0 items-end gap-x-5">
            {TABS.filter((k) => k !== "rates" || hoursOn).map((k) => (
              <Link
                key={k}
                to="/finance"
                search={{ tab: k === "budget" ? undefined : k, request: richiesta }}
                role="tab"
                aria-selected={active === k}
                activeOptions={subTabActive}
                className={subTabClass(active === k)}
              >
                {t(`budget.fin.tab.${k}`)}
              </Link>
            ))}
          </div>
        }
      />
      <div className="flex flex-col gap-6 px-4 py-5 md:px-7">
        {forbidden ? <p className="text-muted">{t("budget.fin.forbidden")}</p> : <ErrorNote error={ov.error} />}
        {ov.data && active === "budget" && <BudgetTab ov={ov.data} richiesta={richiesta} />}
        {ov.data && tab === "costs" && <CostsTab ov={ov.data} richiesta={richiesta} />}
        {ov.data && tab === "import" && <ImportTab ov={ov.data} />}
        {ov.data && active === "rates" && <RatesTab ov={ov.data} richiesta={richiesta} />}
        {ov.data && tab === "ev" && <EVTab ov={ov.data} richiesta={richiesta} />}
        {ov.data && tab === "structure" && <StructureTab ov={ov.data} />}
      </div>
    </>
  );
}
