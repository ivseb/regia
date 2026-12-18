// Traduzione inglese di it/environments-vulnerabilities.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "environments.vuln.numeri_di_tutti": "Figures for: all environments",
  "environments.vuln.numeri_di": "Figures for: {env}",
  "environments.vuln.numeri_di_prod": "Figures for: {env} (production)",

  "environments.vuln.riga.corretta_in_prod": "not in the production version, running here",
  "environments.vuln.riga.corretta_altrove": "closed in a newer version, but still running here",
  "environments.vuln.riga.risolta_qui_gira": "marked as resolved, still running here",
  "environments.vuln.riga.non_gira": "not running in any known environment",
} satisfies Source;
