import type { DecisionView } from "../../api/gateApi";

/**
 * I parametri di «Pianifica il rilascio» da una decisione del gate. L'ambiente va come lo conoscono i dati
 * («production») e non come si legge a schermo («Produzione»): il piano si aggancia al rilascio per nome.
 */
export const planSearchFromGate = (d: Pick<DecisionView, "application" | "version" | "environment">) => ({
  plan: true,
  application: d.application.id,
  version: d.version,
  environment: d.environment,
});
