// Traduzione inglese di it/vulnerabilities-tabs.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "vulnerabilities.schede.decisioni_spiega":
    'This is where the choices about vulnerabilities that are not fixed right away live. An exception accepts the risk for a limited time: "we accept the risk until 30 June because the service will be shut down". A triage statement (VEX) says the vulnerability does not affect the service: "it does not affect us, the vulnerable code is never called", and it applies to every identical service.',
  "vulnerabilities.schede.pr_aperta": "PR open",
  "vulnerabilities.schede.pr_aperta_verso": "PR open → {to}",
  "vulnerabilities.schede.pr_title": "An open dependency update on this service closes it: {title}",
  "vulnerabilities.schede.pr_altre": { one: "+{count} more", other: "+{count} more" },
} satisfies Source;
