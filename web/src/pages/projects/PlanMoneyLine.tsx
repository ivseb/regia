import { planOver, type PlanMoney, type ReleaseCheck } from "../../api/planMoney";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";

/** «Il piano costa 95.000 €, ne hai 90.000»: una riga, in qualunque fase. Se mancano stime lo dice. */
export function PlanMoneyLine({ m, currency }: { m: PlanMoney; currency: string }) {
  const t = useT();
  return (
    <p className="m-0 text-[14px]" data-testid="costo-del-piano">
      <span className={planOver(m) > 0 ? "font-semibold text-flag" : ""}>
        {t("planMoney.line", {
          cost: moneyExact(m.cost_cents, currency),
          approved: moneyExact(m.approved_cents, currency),
        })}
      </span>
      {m.missing_estimates > 0 && <> {t("planMoney.missing", { count: m.missing_estimates })}</>}
    </p>
  );
}

/** Prima di sbloccare: il piano accanto ai soldi, e se il progetto non è ancora partito. */
export function BeforeRelease({ check, currency }: { check?: ReleaseCheck; currency: string }) {
  const t = useT();
  if (!check?.plan && !check?.not_started) return null;
  return (
    <div className="flex flex-col gap-1" data-testid="prima-di-sbloccare">
      {check.plan && <PlanMoneyLine m={check.plan} currency={currency} />}
      {check.not_started && <p className="m-0 text-[14px]">{t("planMoney.notStarted")}</p>}
    </div>
  );
}
