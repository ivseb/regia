// Traduzione inglese di it/environments-promotion.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "environments.promotion.titolo": "What the promotion brings",
  "environments.promotion.aside": "between environments with different versions",
  "environments.promotion.replaces": "{nuova} replaces {vecchia}",
  "environments.promotion.prima_volta": "{nuova} arrives for the first time",
  "environments.promotion.cannot_say": "Can't tell: one of the two versions has not been scanned.",
  "environments.promotion.outcome_criticals": {
    one: "Warning: brings {count} critical",
    other: "Warning: brings {count} critical",
  },
  "environments.promotion.outcome_kev": "Warning: brings vulnerabilities used in attacks worldwide",
  "environments.promotion.outcome_better": "Better: removes vulnerabilities and brings none",
  "environments.promotion.outcome_mixed": "Removes and brings vulnerabilities: see the details",
  "environments.promotion.outcome_leads": "Brings new vulnerabilities, none critical",
  "environments.promotion.outcome_same": "No difference in vulnerabilities",
  "environments.promotion.toglie": "removes {elenco}",
  "environments.promotion.porta": "brings {elenco}",
  "environments.promotion.sev_critical": { one: "{count} critical", other: "{count} critical" },
  "environments.promotion.sev_high": { one: "{count} high", other: "{count} high" },
  "environments.promotion.sev_medium": { one: "{count} medium", other: "{count} medium" },
  "environments.promotion.sev_low": { one: "{count} low", other: "{count} low" },
  "environments.promotion.sev_altre": { one: "{count} without severity", other: "{count} without severity" },
  "environments.promotion.of_which_kev": {
    one: "{count} used in attacks worldwide",
    other: "{count} used in attacks worldwide",
  },
  "environments.promotion.componenti": {
    zero: "no component changes",
    one: "{count} component changes",
    other: "{count} components change",
  },
  "environments.promotion.no_sbom": "components: one of the two versions has no SBOM",
  "environments.promotion.dettaglio": "See the details",
  "environments.promotion.cve_removed": "Vulnerabilities it removes",
  "environments.promotion.cve_brought": "Vulnerabilities it brings",
  "environments.promotion.fixed_in": "fixed in {version}",
  "environments.promotion.kev": "used in attacks worldwide",
  "environments.promotion.kev_title":
    "In CISA's KEV catalog: someone has already used it in real attacks. It does not mean it happened to you.",
  "environments.promotion.added_pl": "Components added",
  "environments.promotion.removed": "Components removed",
  "environments.promotion.changed_pl": "Components updated",
  "environments.promotion.truncated": "Only the first {n} entries of each list are shown.",
} satisfies Source;
