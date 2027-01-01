import type { EstimateBasis } from "../api/estimateBasis";
import { useT } from "../i18n/react";
import { moneyExact } from "../lib/money";

function range(e: EstimateBasis): string {
  const { estimate_low_cents: low, estimate_high_cents: high } = e;
  if (low == null || high == null || low === high) return moneyExact(high ?? low);
  return `${moneyExact(low)} – ${moneyExact(high)}`;
}

/** «Stima 92.000 € – 120.000 € · mai verificata». Senza una stima non c'è niente da dire. */
export function EstimateLine({ e }: { e: EstimateBasis }) {
  const t = useT();
  if (e.estimate_low_cents == null && e.estimate_high_cents == null) return null;
  const check = e.estimate_check && t(`estimateBasis.${e.estimate_check}`, { who: e.verified_by ?? "" });
  return (
    <span data-testid="stima-importo">
      {t("estimateBasis.range", { range: range(e) })}
      {check && " · "}
      {check && <span className={e.estimate_check === "verified" ? "" : "text-flag"}>{check}</span>}
    </span>
  );
}

/** Un importo sotto il minimo può essere giusto, se il lavoro è stato ridotto: si dice il fatto e che cosa guardare. */
export function BelowMinimum({ e }: { e: EstimateBasis }) {
  const t = useT();
  return (
    <span className="text-flag" data-testid="sotto-la-minima">
      {t(e.estimate_low_cents == null ? "estimateBasis.belowSingle" : "estimateBasis.below")}
    </span>
  );
}
