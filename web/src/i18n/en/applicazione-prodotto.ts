// One third-party product, several installations (pages/devsecops/RiunisciProdotto.tsx and SchedaTerzeParti.tsx).
import type { Source } from "../types";

export default {
  "applicazione.prodotto.apri": "Bring other copies of this product here",
  "applicazione.prodotto.spiega":
    "If the same software is installed in several places, one application is enough: the services of the applications you choose move to “{title}”, with their versions, installations and scans.",
  "applicazione.prodotto.scegli": "Applications to bring here",
  "applicazione.prodotto.cerca": "Choose the applications…",
  "applicazione.prodotto.nessuna": "There are no other third-party applications.",
  "applicazione.prodotto.passano": { one: "service {elenco} moves", other: "{count} services move: {elenco}" },
  "applicazione.prodotto.senza_servizi": "has no services",
  "applicazione.prodotto.vex_perse": {
    one: "{count} VEX statement of these applications stops applying: if it concerns the whole product, write it again here.",
    other:
      "{count} VEX statements of these applications stop applying: if they concern the whole product, write them again here.",
  },
  "applicazione.prodotto.vex_estese": {
    one: "{count} VEX statement of “{title}” will also apply to the services that arrive.",
    other: "{count} VEX statements of “{title}” will also apply to the services that arrive.",
  },
  "applicazione.prodotto.ritirate":
    "The applications brought here stay in the catalogue with their history, marked as part of this one. To go back, reassign the service in Configuration → DevSecOps.",
  "applicazione.prodotto.conferma": "Bring into “{title}”",
  "applicazione.prodotto.annulla": "Cancel",
  "applicazione.prodotto.riunita_in": "Now part of",
  "applicazione.prodotto.riunita_spiega": "Its services, versions and vulnerabilities are there.",
  "applicazione.prodotto.riunita_breve": "now part of {title}",
  "applicazione.prodotto.versioni_diverse": "They are not all on the same version: {elenco}.",
  "applicazione.prodotto.versione_su": {
    one: "{version} on {count} installation",
    other: "{version} on {count} installations",
  },
  "applicazione.prodotto.conta_per_servizio": "A vulnerability found in several services counts once for each.",
  "applicazione.prodotto.su": "on {elenco}",
} satisfies Source;
