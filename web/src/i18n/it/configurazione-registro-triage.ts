// Registro di audit: triage delle vulnerabilità (dichiarazioni VEX, internal/modules/devsecops/vulnvex.go).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.devsecops.vex_create": "Triage di una vulnerabilità dichiarato",
  "configurazione.audit.action.devsecops.vex_revoke": "Triage di una vulnerabilità ritirato",
} satisfies Source;
