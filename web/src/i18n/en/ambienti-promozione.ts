// DevSecOps per-environment views: "What the promotion brings" in the application page
// (pages/devsecops/Promozione.tsx).
import type { Source } from "../types";

export default {
  "ambienti.promozione.titolo": "What the promotion brings",
  "ambienti.promozione.aside": "between environments with different versions",
  "ambienti.promozione.sostituisce": "{nuova} replaces {vecchia}",
  "ambienti.promozione.prima_volta": "{nuova} arrives for the first time",
  "ambienti.promozione.non_si_puo_dire": "Can't tell: one of the two versions has not been scanned.",
  "ambienti.promozione.esito_critiche": {
    one: "Warning: brings {count} critical",
    other: "Warning: brings {count} critical",
  },
  "ambienti.promozione.esito_kev": "Warning: brings vulnerabilities used in attacks worldwide",
  "ambienti.promozione.esito_meglio": "Better: removes vulnerabilities and brings none",
  "ambienti.promozione.esito_misto": "Removes and brings vulnerabilities: see the details",
  "ambienti.promozione.esito_porta": "Brings new vulnerabilities, none critical",
  "ambienti.promozione.esito_uguale": "No difference in vulnerabilities",
  "ambienti.promozione.toglie": "removes {elenco}",
  "ambienti.promozione.porta": "brings {elenco}",
  "ambienti.promozione.sev_critical": { one: "{count} critical", other: "{count} critical" },
  "ambienti.promozione.sev_high": { one: "{count} high", other: "{count} high" },
  "ambienti.promozione.sev_medium": { one: "{count} medium", other: "{count} medium" },
  "ambienti.promozione.sev_low": { one: "{count} low", other: "{count} low" },
  "ambienti.promozione.sev_altre": { one: "{count} without severity", other: "{count} without severity" },
  "ambienti.promozione.di_cui_kev": {
    one: "{count} used in attacks worldwide",
    other: "{count} used in attacks worldwide",
  },
  "ambienti.promozione.componenti": {
    zero: "no component changes",
    one: "{count} component changes",
    other: "{count} components change",
  },
  "ambienti.promozione.senza_sbom": "components: one of the two versions has no SBOM",
  "ambienti.promozione.dettaglio": "See the details",
  "ambienti.promozione.cve_tolte": "Vulnerabilities it removes",
  "ambienti.promozione.cve_portate": "Vulnerabilities it brings",
  "ambienti.promozione.corretta_in": "fixed in {version}",
  "ambienti.promozione.kev": "used in attacks worldwide",
  "ambienti.promozione.kev_title":
    "In CISA's KEV catalog: someone has already used it in real attacks. It does not mean it happened to you.",
  "ambienti.promozione.aggiunti": "Components added",
  "ambienti.promozione.tolti": "Components removed",
  "ambienti.promozione.cambiati": "Components updated",
  "ambienti.promozione.troncato": "Only the first {n} entries of each list are shown.",
} satisfies Source;
