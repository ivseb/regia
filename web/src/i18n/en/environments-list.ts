// Traduzione inglese di it/environments-list.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "environments.elenco.palette": "DevSecOps: installations",
  "environments.elenco.count": { one: "{count} installation", other: "{count} installations" },
  "environments.elenco.cerca": "Application, service, address or version",
  "environments.elenco.all_environments": "All",
  "environments.elenco.all_exposures": "All",
  "environments.elenco.also_decommissioned": "Include retired ones",
  "environments.elenco.applicazione": "Application",
  "environments.elenco.versione": "Version",
  "environments.elenco.dal": "since {day}",
  "environments.elenco.until_date": "retired on {day}",
  "environments.elenco.azioni": "Actions",
  "environments.elenco.no_application": "no application",
  "environments.elenco.edit_name": "Edit {service} in {environment}",
  "environments.elenco.vuoto":
    "No installations yet. They come from the deployments pipelines declare, or are added from an application's “Services and releases” tab.",
  "environments.elenco.empty_filters": "No installations match these filters.",
  "environments.elenco.truncated": "Showing the first {n}: narrow the list with the filters.",
} satisfies Source;
