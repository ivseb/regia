// Traduzione inglese di it/environments-list.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "environments.elenco.palette": "DevSecOps: installations",
  "environments.elenco.conteggio": { one: "{count} installation", other: "{count} installations" },
  "environments.elenco.cerca": "Application, service, address or version",
  "environments.elenco.tutti_ambienti": "All",
  "environments.elenco.tutte_esposizioni": "All",
  "environments.elenco.anche_dismesse": "Include retired ones",
  "environments.elenco.applicazione": "Application",
  "environments.elenco.versione": "Version",
  "environments.elenco.dal": "since {day}",
  "environments.elenco.fino_al": "retired on {day}",
  "environments.elenco.azioni": "Actions",
  "environments.elenco.senza_applicazione": "no application",
  "environments.elenco.modifica_nome": "Edit {service} in {environment}",
  "environments.elenco.vuoto":
    "No installations yet. They come from the deployments pipelines declare, or are added from an application's “Services and releases” tab.",
  "environments.elenco.vuoto_filtri": "No installations match these filters.",
  "environments.elenco.troncato": "Showing the first {n}: narrow the list with the filters.",
} satisfies Source;
