// Traduzione inglese di it/environments-promotion.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "environments.promozione.titolo": "What the promotion brings",
  "environments.promozione.aside": "between environments with different versions",
  "environments.promozione.sostituisce": "{nuova} replaces {vecchia}",
  "environments.promozione.prima_volta": "{nuova} arrives for the first time",
  "environments.promozione.non_si_puo_dire": "Can't tell: one of the two versions has not been scanned.",
  "environments.promozione.esito_critiche": {
    one: "Warning: brings {count} critical",
    other: "Warning: brings {count} critical",
  },
  "environments.promozione.esito_kev": "Warning: brings vulnerabilities used in attacks worldwide",
  "environments.promozione.esito_meglio": "Better: removes vulnerabilities and brings none",
  "environments.promozione.esito_misto": "Removes and brings vulnerabilities: see the details",
  "environments.promozione.esito_porta": "Brings new vulnerabilities, none critical",
  "environments.promozione.esito_uguale": "No difference in vulnerabilities",
  "environments.promozione.toglie": "removes {elenco}",
  "environments.promozione.porta": "brings {elenco}",
  "environments.promozione.sev_critical": { one: "{count} critical", other: "{count} critical" },
  "environments.promozione.sev_high": { one: "{count} high", other: "{count} high" },
  "environments.promozione.sev_medium": { one: "{count} medium", other: "{count} medium" },
  "environments.promozione.sev_low": { one: "{count} low", other: "{count} low" },
  "environments.promozione.sev_altre": { one: "{count} without severity", other: "{count} without severity" },
  "environments.promozione.di_cui_kev": {
    one: "{count} used in attacks worldwide",
    other: "{count} used in attacks worldwide",
  },
  "environments.promozione.componenti": {
    zero: "no component changes",
    one: "{count} component changes",
    other: "{count} components change",
  },
  "environments.promozione.senza_sbom": "components: one of the two versions has no SBOM",
  "environments.promozione.dettaglio": "See the details",
  "environments.promozione.cve_tolte": "Vulnerabilities it removes",
  "environments.promozione.cve_portate": "Vulnerabilities it brings",
  "environments.promozione.corretta_in": "fixed in {version}",
  "environments.promozione.kev": "used in attacks worldwide",
  "environments.promozione.kev_title":
    "In CISA's KEV catalog: someone has already used it in real attacks. It does not mean it happened to you.",
  "environments.promozione.aggiunti": "Components added",
  "environments.promozione.tolti": "Components removed",
  "environments.promozione.cambiati": "Components updated",
  "environments.promozione.troncato": "Only the first {n} entries of each list are shown.",
} satisfies Source;
