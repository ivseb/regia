// Viste per ambiente nella pagina delle vulnerabilità: «Numeri di», la vista «Per ambiente»
// (pages/vulnerabilities/PerAmbiente.tsx) e le note sulla riga di una vulnerabilità.
import type { Source } from "../types";

export default {
  "environments.vuln.numeri_di_tutti": "Numeri di: tutti gli ambienti",
  "environments.vuln.numeri_di": "Numeri di: {env}",
  "environments.vuln.numeri_di_prod": "Numeri di: {env} (produzione)",

  "environments.vuln.riga.corretta_in_prod": "non è nella versione in produzione, qui gira",
  "environments.vuln.riga.corretta_altrove": "chiusa in una versione più nuova, ma qui gira ancora",
  "environments.vuln.riga.risolta_qui_gira": "segnata come risolta, qui gira ancora",
  "environments.vuln.riga.non_gira": "non gira in nessun ambiente noto",
} satisfies Source;
