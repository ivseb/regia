import { Link } from "@tanstack/react-router";
import { useT } from "../i18n/react";
import { moduleOn } from "../modules";
import { useMe } from "../shell";
import { TabRail } from "./TabRail";
import { subTabActive, subTabClass } from "./portfolio-ui";

export type FinancePage = "overview" | "areas" | "costs" | "rates" | "settings";

/**
 * Le schede della Finanza: Panoramica, Aree, Costi e Impostazioni (e le tariffe, se si usano le ore). Chi non legge la
 * finanza ha solo la sua area, quindi nessuna scheda.
 */
export function FinanceTabs({ active, request }: { active: FinancePage | null; request?: string }) {
  const t = useT();
  const me = useMe().data;
  const perms = me?.active_tenant?.permissions ?? [];
  if (!perms.includes("*") && !perms.includes("finance.read")) return null;
  const tab = (page: FinancePage, search: { tab?: "costs" | "rates" | "structure"; request?: string }) => (
    <Link
      to="/finance"
      search={search}
      aria-current={active === page ? "page" : undefined}
      activeOptions={subTabActive}
      className={subTabClass(active === page)}
    >
      {page === "rates" ? t("budget.fin.tab.rates") : t(`budgetAreas.tab.${page}`)}
    </Link>
  );
  return (
    <TabRail>
      <nav
        aria-label={t("budgetAreas.tab.label")}
        className="flex items-end gap-x-5 overflow-x-auto border-b border-hair px-4 md:px-7"
      >
        {tab("overview", { tab: undefined })}
        <Link
          to="/budget"
          aria-current={active === "areas" ? "page" : undefined}
          className={subTabClass(active === "areas")}
        >
          {t("budgetAreas.tab.areas")}
        </Link>
        {tab("costs", { tab: "costs", request })}
        {moduleOn(me, "timesheet") && tab("rates", { tab: "rates", request })}
        {tab("settings", { tab: "structure" })}
      </nav>
    </TabRail>
  );
}
