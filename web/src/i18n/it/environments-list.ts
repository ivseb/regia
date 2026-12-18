// DevSecOps, scheda «Installazioni»: l'elenco di tutta l'organizzazione (pages/devsecops/InstallationsList.tsx).
import type { Source } from "../types";

export default {
  "environments.elenco.palette": "DevSecOps: installazioni",
  "environments.elenco.count": { one: "{count} installazione", other: "{count} installazioni" },
  "environments.elenco.cerca": "Applicazione, servizio, indirizzo o versione",
  "environments.elenco.all_environments": "Tutti",
  "environments.elenco.all_exposures": "Tutte",
  "environments.elenco.also_decommissioned": "Anche le dismesse",
  "environments.elenco.applicazione": "Applicazione",
  "environments.elenco.versione": "Versione",
  "environments.elenco.dal": "dal {day}",
  "environments.elenco.until_date": "dismessa il {day}",
  "environments.elenco.azioni": "Azioni",
  "environments.elenco.no_application": "senza applicazione",
  "environments.elenco.edit_name": "Modifica {service} in {environment}",
  "environments.elenco.vuoto":
    "Nessuna installazione finora. Nascono dai deploy dichiarati dalle pipeline, o si aggiungono dalla scheda «Servizi e rilasci» di un'applicazione.",
  "environments.elenco.empty_filters": "Nessuna installazione con questi filtri.",
  "environments.elenco.truncated": "Sono mostrate le prime {n}: restringi con i filtri.",
} satisfies Source;
