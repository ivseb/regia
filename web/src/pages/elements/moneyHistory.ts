import type { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";

/** Le righe della storia sui soldi chiesti in più; null se l'evento è un altro. */
export function moneyHistory(
  t: ReturnType<typeof useT>,
  field: string | null,
  added: Record<string, unknown> | null,
): string | null {
  const cents = (k: string) => Number(added?.[k]) || 0;
  switch (field) {
    case "days_planned":
      return t("moneyAsk.history.days");
    case "baseline_budget":
      return t("moneyAsk.history.baseline", {
        number: Number(added?.number) || 0,
      });
    case "money_ask": {
      const less = cents("delta_cents") < 0;
      const status = String(added?.status ?? "");
      const amount = moneyExact(Math.abs(status === "approved" ? cents("granted_cents") : cents("delta_cents")));
      if (status === "approved")
        return t(less ? "moneyAsk.history.approvedLess" : "moneyAsk.history.approved", { amount });
      if (status === "rejected") return t("moneyAsk.history.rejected", { amount });
      return t("moneyAsk.history.withdrawn", { amount });
    }
    default:
      return null;
  }
}
