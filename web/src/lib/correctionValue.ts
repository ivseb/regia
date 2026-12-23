// Un valore corretto, come si legge nel dialogo e nella storia.
import { lookup, tr } from "../i18n/core";
import { date, euro } from "../components/ui";
import { periodLabel } from "../pages/demand/quarters";
import type { CorrectionValue } from "./correction";

const EMPTY = () => tr("correction.empty");

export function correctionValue(kind: string, v: CorrectionValue | null | undefined): string {
  const x = v?.value;
  if (v?.label) return v.label;
  if (x == null || x === "" || (Array.isArray(x) && x.length === 0)) return EMPTY();
  switch (kind) {
    case "money": {
      // I dati della richiesta sono in centesimi; un campo aggiunto porta importo e valuta.
      if (typeof x === "number") return euro(x);
      const m = x as { amount?: unknown; currency?: unknown };
      return `${String(m.amount ?? "")} ${String(m.currency ?? "")}`.trim();
    }
    case "date":
      return date(String(x));
    case "bool":
    case "boolean":
      return tr(x ? "correction.yes" : "correction.no");
    case "driver":
      return lookup(`work.elementsections.driver.${String(x)}`) ?? String(x);
    case "days":
      return tr("work.elementsections.personDays", { count: Number(x) });
    case "period": {
      const [from, to] = String(x).split("/");
      return periodLabel(from, to, tr);
    }
    default:
      return Array.isArray(x) ? x.map(String).join(", ") : String(x);
  }
}
