// Traduzione inglese di it/environments-vulnerabilities.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "environments.vuln.numbers_of_all": "Figures for: all environments",
  "environments.vuln.numbers_of": "Figures for: {env}",
  "environments.vuln.numbers_of_prod": "Figures for: {env} (production)",

  "environments.vuln.riga.fixed_in_prod": "not in the production version, running here",
  "environments.vuln.riga.fixed_elsewhere": "closed in a newer version, but still running here",
  "environments.vuln.riga.resolved_runs_here": "marked as resolved, still running here",
  "environments.vuln.riga.does_not_run": "not running in any known environment",
} satisfies Source;
