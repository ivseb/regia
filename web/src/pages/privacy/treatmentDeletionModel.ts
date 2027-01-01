// Che cosa se ne va con un trattamento tolto dal registro.
import type { Treatment } from "../../api/privacyApi.ts";
import { tr } from "../../i18n/core.ts";

export function treatmentLosses(x: Pick<Treatment, "dpia" | "incidents">): string[] {
  return [
    tr("governance.privacy.delete.register"),
    ...(x.dpia ? [tr("governance.privacy.delete.dpia")] : []),
    ...(x.incidents > 0 ? [tr("governance.privacy.delete.incidents", { count: x.incidents })] : []),
  ];
}
