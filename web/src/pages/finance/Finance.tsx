import { useQuery } from "@tanstack/react-query";
import { ApiError, financeApi } from "../../api";
import { FinanceTabs, type FinancePage } from "../../components/FinanceTabs";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moduleOn } from "../../modules";
import { PageHeader, useMe } from "../../shell";
import { BudgetTab } from "./Budgets";
import { CostsTab } from "./Costs";
import { EVTab } from "./EarnedValue";
import { OverviewTab } from "./Overview";
import { RatesTab } from "./Rates";
import { StructureTab } from "./Structure";

// La Finanza: Panoramica, Costi e Impostazioni; «Aree» è la pagina /budget. Con una richiesta nell'indirizzo la prima
// scheda apre i suoi budget. Solo per chi ha finance.read; le modifiche chiedono finance.write (il server verifica).
export type FinTab = "budget" | "costs" | "rates" | "ev" | "structure";

const PAGES: Record<FinTab, FinancePage | null> = {
  budget: "overview",
  costs: "costs",
  rates: "rates",
  ev: null,
  structure: "settings",
};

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
      <FinanceTabs active={PAGES[active]} request={richiesta} />
      <div className="flex flex-col gap-6 px-4 py-5 md:px-7">
        {forbidden ? <p className="text-muted">{t("budget.fin.forbidden")}</p> : <ErrorNote error={ov.error} />}
        {ov.data && active === "budget" && !richiesta && <OverviewTab ov={ov.data} />}
        {ov.data && active === "budget" && richiesta && <BudgetTab ov={ov.data} richiesta={richiesta} />}
        {ov.data && active === "costs" && <CostsTab ov={ov.data} richiesta={richiesta} />}
        {ov.data && active === "rates" && <RatesTab ov={ov.data} richiesta={richiesta} />}
        {ov.data && active === "ev" && <EVTab ov={ov.data} richiesta={richiesta} />}
        {ov.data && active === "structure" && <StructureTab ov={ov.data} />}
      </div>
    </>
  );
}
