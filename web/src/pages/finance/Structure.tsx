import type { FinOverview } from "../../api";
import { SectionTitle } from "../../components/ui";
import { LatestChanges } from "../../configHub/LatestChanges";
import { useT } from "../../i18n/react";
import { BudgetSettingsForm } from "../budget/BudgetSettingsForm";
import { WhoApproves } from "../whoApproves/WhoApproves";
import { AlertSettings } from "./AlertSettings";
import { CostCategories } from "./CostCategories";
import { ExchangeRates } from "./ExchangeRates";
import { FiscalYears } from "./FiscalYears";
import { FundingSources } from "./FundingSources";

/** «Impostazioni» della Finanza, da ciò che serve per cominciare a ciò che molti non toccano mai. */
export function StructureTab({ ov }: { ov: FinOverview }) {
  const t = useT();
  const w = ov.can_write;
  return (
    <>
      <FiscalYears ov={ov} />
      <section
        className="flex min-w-0 flex-col gap-3"
        aria-label={t("whoApproves.approva.tab")}
        data-testid="chi-approva-budget"
      >
        <SectionTitle>{t("whoApproves.approva.tab")}</SectionTitle>
        <p className="m-0 max-w-3xl text-[13px] text-muted">{t("whoApproves.approva.nota.budget")}</p>
        <WhoApproves stage="@budget" />
        <WhoApproves stage="@budget_transfer" />
      </section>
      <BudgetSettingsForm canWrite={w} />
      <AlertSettings ov={ov} />
      <CostCategories items={ov.categories} canWrite={w} />
      <ExchangeRates base={ov.settings.base_currency} canWrite={w} />
      <FundingSources items={ov.funding_sources} canWrite={w} />
      <LatestChanges area="finance" enabled={w} />
    </>
  );
}
