// Traduzione inglese di it/application-product.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "application.prodotto.open": "Bring other copies of this product here",
  "application.prodotto.spiega":
    "If the same software is installed in several places, one application is enough: the services of the applications you choose move to “{title}”, with their versions, installations and scans.",
  "application.prodotto.choose": "Applications to bring here",
  "application.prodotto.cerca": "Choose the applications…",
  "application.prodotto.nessuna": "There are no other third-party applications.",
  "application.prodotto.passano": { one: "service {elenco} moves", other: "{count} services move: {elenco}" },
  "application.prodotto.no_services": "has no services",
  "application.prodotto.vex_perse": {
    one: "{count} VEX statement of these applications stops applying: if it concerns the whole product, write it again here.",
    other:
      "{count} VEX statements of these applications stop applying: if they concern the whole product, write them again here.",
  },
  "application.prodotto.extended_vex": {
    one: "{count} VEX statement of “{title}” will also apply to the services that arrive.",
    other: "{count} VEX statements of “{title}” will also apply to the services that arrive.",
  },
  "application.prodotto.withdrawn_many":
    "The applications brought here stay in the catalogue with their history, marked as part of this one. To go back, reassign the service in Configuration → DevSecOps.",
  "application.prodotto.conferma": "Bring into “{title}”",
  "application.prodotto.annulla": "Cancel",
  "application.prodotto.convened_in": "Now part of",
  "application.prodotto.convened_explain": "Its services, versions and vulnerabilities are there.",
  "application.prodotto.convened_short": "now part of {title}",
  "application.prodotto.different_versions": "They are not all on the same version: {elenco}.",
  "application.prodotto.version_on": {
    one: "{version} on {count} installation",
    other: "{version} on {count} installations",
  },
  "application.prodotto.count_per_service": "A vulnerability found in several services counts once for each.",
  "application.prodotto.su": "on {elenco}",
} satisfies Source;
