import type { Source } from "../types";

export default {
  "ambienti.pubblicata.colonna": "Published",
  "ambienti.pubblicata.colonna_nota": "not installed",
  "ambienti.pubblicata.colonna_title":
    "The latest published version, when no deployment says it is running in an environment.",
  "ambienti.pubblicata.dal": "Published on {day}",
  "ambienti.pubblicata.breve": "published",
  "ambienti.pubblicata.non_installata": "not known to be installed",
  "ambienti.pubblicata.stato": "Published",
  "ambienti.pubblicata.gira_in": "running in {ambienti}",
  "ambienti.pubblicata.provenienza":
    "Published on {data}. The release does not name an environment: deployments say where it runs.",
  "ambienti.pubblicata.note": "Published on {data}.",
  "ambienti.pubblicata.attivita": "version {version} of {service} published",
  "ambienti.pubblicata.connettore": "{tag} → version {version} published, {date}",
  "ambienti.pubblicata.campo_vuoto": "none",
  "ambienti.pubblicata.campo_aiuto":
    "Only if publishing a Release means installing it there. Empty: the Release is a published version, and deployments say where it runs.",
} satisfies Source;
