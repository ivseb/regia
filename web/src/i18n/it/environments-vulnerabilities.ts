// Viste per ambiente nella pagina delle vulnerabilità: «Numeri di», la vista «Per ambiente»
// (pages/vulnerabilities/PerAmbiente.tsx) e le note sulla riga di una vulnerabilità.
import type { Source } from "../types";

export default {
  "environments.vuln.numbers_of_all": "Numeri di: tutti gli ambienti",
  "environments.vuln.numbers_of": "Numeri di: {env}",
  "environments.vuln.numbers_of_prod": "Numeri di: {env} (produzione)",

  "environments.vuln.riga.fixed_in_prod": "non è nella versione in produzione, qui gira",
  "environments.vuln.riga.fixed_elsewhere": "chiusa in una versione più nuova, ma qui gira ancora",
  "environments.vuln.riga.resolved_runs_here": "segnata come risolta, qui gira ancora",
  "environments.vuln.riga.does_not_run": "non gira in nessun ambiente noto",
} satisfies Source;
