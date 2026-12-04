// Tabs of the Vulnerabilities page (pages/Vulnerabilities.tsx): five fixed tabs, "Campaigns" only
// when there is at least one, "Operations" reached from a link; and the mark on the list rows when a
// dependency bot pull request closes the vulnerability.
import type { Source } from "../types";

export default {
  "vulnerabilita.schede.vulnerabilita": "Vulnerabilities",
  "vulnerabilita.schede.cve": "By CVE",
  "vulnerabilita.schede.ambienti": "By environment",
  "vulnerabilita.schede.correzioni": "Fixes in progress",
  "vulnerabilita.schede.decisioni": "Decisions",
  "vulnerabilita.schede.campagne": "Campaigns",
  "vulnerabilita.schede.tutte_operazioni": "All operations",
  "vulnerabilita.schede.vai_elenco": "Go to the list, below the dashboard ↓",
  "vulnerabilita.schede.operazioni_titolo": "Operations",
  "vulnerabilita.schede.torna": "← back to vulnerabilities",
  "vulnerabilita.schede.sezione": "Section",
  "vulnerabilita.schede.sez_correzioni": "Fixes",
  "vulnerabilita.schede.sez_aggiornamenti": "Bot updates",
  "vulnerabilita.schede.correzioni_spiega": "Two ways to close a vulnerability. Fixes are opened by whoever handles it, and Regia judges the outcome. Updates are the pull requests that dependency bots, such as Renovate, open on their own: they only need to be checked and merged.",
  "vulnerabilita.schede.decisioni_spiega": "This is where the choices about vulnerabilities that are not fixed right away live. An exception accepts the risk for a limited time: \"we accept the risk until 30 June because the service will be shut down\". A triage statement (VEX) says the vulnerability does not affect the service: \"it does not affect us, the vulnerable code is never called\", and it applies to every identical service.",
  "vulnerabilita.schede.pr_aperta": "PR open",
  "vulnerabilita.schede.pr_aperta_verso": "PR open → {to}",
  "vulnerabilita.schede.pr_title": "An open dependency update on this service closes it: {title}",
  "vulnerabilita.schede.pr_altre": { one: "+{count} more", other: "+{count} more" },
} satisfies Source;
