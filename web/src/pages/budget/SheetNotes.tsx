import { Link } from "@tanstack/react-router";
import type { RequestSheet } from "../../api/budgetSheetApi";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";

function useFinance() {
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  return perms.includes("*") || perms.includes("finance.write");
}

/** Senza un esercizio aperto non c'è un anno a cui dare i soldi: chi segue la finanza lo crea da qui. */
export function NoYearNote() {
  const t = useT();
  const finance = useFinance();
  return (
    <p className="m-0 flex flex-wrap items-center gap-3 text-[13.5px]">
      {t("requestBudget.noYear")}
      {finance && (
        <Link to="/finance" search={{ tab: "structure" }} className="text-accent underline">
          {t("requestBudget.createYear")}
        </Link>
      )}
    </p>
  );
}

/** Perché non si sa quale area paga, e dove si rimedia. */
export function NoAreaNote({ sheet, project }: { sheet: RequestSheet; project?: boolean }) {
  const t = useT();
  const finance = useFinance();
  if (sheet.no_area === "no_unit")
    return <p className="m-0 text-[13.5px]">{t(project ? "requestBudget.noUnitProject" : "requestBudget.noUnit")}</p>;
  if (sheet.no_area !== "no_node") return null;
  return (
    <p className="m-0 flex flex-wrap items-center gap-x-3 gap-y-1 text-[13.5px]">
      {t("requestBudget.noNode", { year: sheet.fiscal_year })}
      {finance && (
        <Link to="/budget" className="text-accent underline">
          {t("requestBudget.assign")}
        </Link>
      )}
    </p>
  );
}
