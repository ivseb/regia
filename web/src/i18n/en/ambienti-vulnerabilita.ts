// Per-environment views on the vulnerabilities page: "Figures for", the "By environment" view
// (pages/vulnerabilita/PerAmbiente.tsx) and the notes on a vulnerability row.
import type { Source } from "../types";

export default {
  "ambienti.vuln.numeri_di_tutti": "Figures for: all environments",
  "ambienti.vuln.numeri_di": "Figures for: {env}",
  "ambienti.vuln.numeri_di_prod": "Figures for: {env} (production)",





  "ambienti.vuln.riga.corretta_in_prod": "not in the production version, running here",
  "ambienti.vuln.riga.corretta_altrove": "closed in a newer version, but still running here",
  "ambienti.vuln.riga.risolta_qui_gira": "marked as resolved, still running here",
  "ambienti.vuln.riga.non_gira": "not running in any known environment",
} satisfies Source;
