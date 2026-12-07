// Tabs of the Vulnerabilities page (pages/Vulnerabilities.tsx): five fixed tabs, "Campaigns" only
// when there is at least one, "Operations" reached from a link; and the mark on the list rows when a
// dependency bot pull request closes the vulnerability.
import type { Source } from "../types";

export default {
  "vulnerabilita.schede.decisioni_spiega": "This is where the choices about vulnerabilities that are not fixed right away live. An exception accepts the risk for a limited time: \"we accept the risk until 30 June because the service will be shut down\". A triage statement (VEX) says the vulnerability does not affect the service: \"it does not affect us, the vulnerable code is never called\", and it applies to every identical service.",
  "vulnerabilita.schede.pr_aperta": "PR open",
  "vulnerabilita.schede.pr_aperta_verso": "PR open → {to}",
  "vulnerabilita.schede.pr_title": "An open dependency update on this service closes it: {title}",
  "vulnerabilita.schede.pr_altre": { one: "+{count} more", other: "+{count} more" },
} satisfies Source;
