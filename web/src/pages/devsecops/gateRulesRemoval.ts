import type { GatePolicy } from "../../api/gateApi.ts";

/**
 * Che cosa vale in un ambiente dopo aver tolto le sue regole: quelle comuni (ambiente «*»), se ci sono e non sono
 * spente, altrimenti niente e il gate lascia passare. Togliendo le comuni restano scoperti gli ambienti senza regole proprie.
 */
export function afterRemovingRules(
  env: string,
  policies: Pick<GatePolicy, "environment" | "mode">[],
): "common" | "open" | "othersOpen" {
  if (env === "*") return "othersOpen";
  return policies.some((p) => p.environment === "*" && p.mode !== "off") ? "common" : "open";
}
