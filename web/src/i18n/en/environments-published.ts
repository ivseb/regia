// Traduzione inglese di it/environments-published.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "environments.pubblicata.colonna": "Published",
  "environments.pubblicata.colonna_nota": "not installed",
  "environments.pubblicata.colonna_title":
    "The latest published version, when no deployment says it is running in an environment.",
  "environments.pubblicata.dal": "Published on {day}",
  "environments.pubblicata.breve": "published",
  "environments.pubblicata.non_installata": "not known to be installed",
  "environments.pubblicata.stato": "Published",
  "environments.pubblicata.gira_in": "running in {ambienti}",
  "environments.pubblicata.provenienza":
    "Published on {data}. The release does not name an environment: deployments say where it runs.",
  "environments.pubblicata.note": "Published on {data}.",
  "environments.pubblicata.attivita": "version {version} of {service} published",
  "environments.pubblicata.connettore": "{tag} → version {version} published, {date}",
  "environments.pubblicata.campo_vuoto": "none",
  "environments.pubblicata.campo_aiuto":
    "Only if publishing a Release means installing it there. Empty: the Release is a published version, and deployments say where it runs.",
} satisfies Source;
