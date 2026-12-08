// Viste per ambiente nella pagina delle vulnerabilità: «Numeri di», la vista «Per ambiente»
// (pages/vulnerabilita/PerAmbiente.tsx) e le note sulla riga di una vulnerabilità.
import type { Source } from "../types";

export default {
  "ambienti.vuln.numeri_di_tutti": "Numeri di: tutti gli ambienti",
  "ambienti.vuln.numeri_di": "Numeri di: {env}",
  "ambienti.vuln.numeri_di_prod": "Numeri di: {env} (produzione)",





  "ambienti.vuln.riga.corretta_in_prod": "non è nella versione in produzione, qui gira",
  "ambienti.vuln.riga.corretta_altrove": "chiusa in una versione più nuova, ma qui gira ancora",
  "ambienti.vuln.riga.risolta_qui_gira": "segnata come risolta, qui gira ancora",
  "ambienti.vuln.riga.non_gira": "non gira in nessun ambiente noto",
} satisfies Source;
