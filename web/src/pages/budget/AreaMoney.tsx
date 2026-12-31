import type { SheetArea } from "../../api/budgetSheetApi";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import type { AreaRow, AreaView } from "./sheet-model";

/** I soldi dell'area che paga, dal totale assegnato a ciò che resta dopo questa richiesta. */
export function AreaMoney({
  area,
  view,
  cur,
  project,
  year = "",
}: {
  area: SheetArea;
  view: AreaView;
  cur: string;
  project?: boolean;
  /** L'anno del budget, da dire quando il lavoro costa anche in quelli dopo. */
  year?: string;
}) {
  const t = useT();
  const eur = (v: number) => moneyExact(v, cur);
  const fund = area.kind === "fund";
  const label = (r: AreaRow) => {
    if (r.kind === "promised") return t("requestBudget.promised");
    if (r.kind === "taken") return t("requestBudget.taken", { title: r.title ?? "" });
    if (r.kind === "divided") return t("requestBudget.divided");
    if (r.kind === "restricted") return t("requestBudget.takenRestricted");
    return r.count ? t("requestBudget.takenOthers", { count: r.count }) : t("requestBudget.takenMore");
  };
  const short = view.left < 0;
  const row = "flex items-baseline justify-between gap-4 border-b border-hair py-1.5";
  return (
    <dl className="m-0 max-w-xl text-[14px] tabular" aria-label={area.name} data-testid="soldi-area">
      <div className={row}>
        <dt>{t(fund ? "requestBudget.fundGiven" : "requestBudget.given")}</dt>
        <dd className="m-0 whitespace-nowrap">{eur(area.allocated_cents)}</dd>
      </div>
      {view.rows.map((r, i) => (
        <div key={i} className={row}>
          <dt className="min-w-0 break-words">{label(r)}</dt>
          <dd className="m-0 whitespace-nowrap">− {eur(r.cents)}</dd>
        </div>
      ))}
      {view.mine > 0 && (
        <div className={row}>
          <dt>
            {t(project ? "requestBudget.thisProject" : "requestBudget.thisOne")}
            {year && ` ${t("requestBudget.inYear", { year })}`}
          </dt>
          <dd className="m-0 whitespace-nowrap">− {eur(view.mine)}</dd>
        </div>
      )}
      <div className={`flex items-baseline justify-between gap-4 py-2 font-bold ${short ? "text-danger" : ""}`}>
        <dt>{t(short ? "requestBudget.missing" : fund ? "requestBudget.fundLeft" : "requestBudget.left")}</dt>
        <dd className="m-0 whitespace-nowrap" data-testid="resta-area">
          {eur(Math.abs(view.left))}
        </dd>
      </div>
    </dl>
  );
}
