// Traduzione inglese di it/environments-published.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "environments.pubblicata.column": "Published",
  "environments.pubblicata.column_note": "not installed",
  "environments.pubblicata.column_title":
    "The latest published version, when no deployment says it is running in an environment.",
  "environments.pubblicata.dal": "Published on {day}",
  "environments.pubblicata.breve": "published",
  "environments.pubblicata.not_installed": "not known to be installed",
  "environments.pubblicata.stato": "Published",
  "environments.pubblicata.runs_in": "running in {ambienti}",
  "environments.pubblicata.source":
    "Published on {data}. The release does not name an environment: deployments say where it runs.",
  "environments.pubblicata.note": "Published on {data}.",
  "environments.pubblicata.attivita": "version {version} of {service} published",
  "environments.pubblicata.connector": "{tag} → version {version} published, {date}",
  "environments.pubblicata.field_empty": "none",
  "environments.pubblicata.field_help":
    "Only if publishing a Release means installing it there. Empty: the Release is a published version, and deployments say where it runs.",
} satisfies Source;
