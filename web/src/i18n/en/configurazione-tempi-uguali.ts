// Vulnerability fix times: "same for every criticality" (see it/configurazione-tempi-uguali.ts).
import type { Translation } from "../types";
import type it from "../it/configurazione-tempi-uguali";

export default {
  "configurazione.vuln.sameForAll": "Same days for every criticality, severity {severity}",
  "configurazione.vuln.sameForAllPlaceholder": "—",
  "configurazione.vuln.sameForAllLabel": "Same for all",
} satisfies Translation<typeof it>;
