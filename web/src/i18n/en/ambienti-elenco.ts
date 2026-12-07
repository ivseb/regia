import type { Source } from "../types";

export default {
  "ambienti.elenco.palette": "DevSecOps: installations",
  "ambienti.elenco.intro": "Every service in every environment: the running version, the address and whether it can be reached from the Internet. To add one or say it no longer runs, open the application.",
  "ambienti.elenco.conteggio": { one: "{count} installation", other: "{count} installations" },
  "ambienti.elenco.cerca": "Application, service, address or version",
  "ambienti.elenco.tutti_ambienti": "All",
  "ambienti.elenco.tutte_esposizioni": "All",
  "ambienti.elenco.anche_dismesse": "Include retired ones",
  "ambienti.elenco.applicazione": "Application",
  "ambienti.elenco.versione": "Version",
  "ambienti.elenco.dal": "since {day}",
  "ambienti.elenco.fino_al": "retired on {day}",
  "ambienti.elenco.azioni": "Actions",
  "ambienti.elenco.senza_applicazione": "no application",
  "ambienti.elenco.modifica_nome": "Edit {service} in {environment}",
  "ambienti.elenco.vuoto": "No installations yet. They come from the deployments pipelines declare, or are added from an application's “Services and releases” tab.",
  "ambienti.elenco.vuoto_filtri": "No installations match these filters.",
  "ambienti.elenco.troncato": "Showing the first {n}: narrow the list with the filters.",
} satisfies Source;
