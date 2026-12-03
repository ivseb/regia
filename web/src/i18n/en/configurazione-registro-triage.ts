// Audit log: vulnerability triage (VEX statements, internal/modules/devsecops/vulnvex.go).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.devsecops.vex_create": "Vulnerability triage declared",
  "configurazione.audit.action.devsecops.vex_revoke": "Vulnerability triage withdrawn",
} satisfies Source;
