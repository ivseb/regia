// DevSecOps, scheda «Installazioni»: l'elenco di tutta l'organizzazione (pages/devsecops/InstallationsList.tsx).
import type { Source } from "../types";

export default {
  "environments.elenco.palette": "DevSecOps: installazioni",
  "environments.elenco.conteggio": { one: "{count} installazione", other: "{count} installazioni" },
  "environments.elenco.cerca": "Applicazione, servizio, indirizzo o versione",
  "environments.elenco.tutti_ambienti": "Tutti",
  "environments.elenco.tutte_esposizioni": "Tutte",
  "environments.elenco.anche_dismesse": "Anche le dismesse",
  "environments.elenco.applicazione": "Applicazione",
  "environments.elenco.versione": "Versione",
  "environments.elenco.dal": "dal {day}",
  "environments.elenco.fino_al": "dismessa il {day}",
  "environments.elenco.azioni": "Azioni",
  "environments.elenco.senza_applicazione": "senza applicazione",
  "environments.elenco.modifica_nome": "Modifica {service} in {environment}",
  "environments.elenco.vuoto":
    "Nessuna installazione finora. Nascono dai deploy dichiarati dalle pipeline, o si aggiungono dalla scheda «Servizi e rilasci» di un'applicazione.",
  "environments.elenco.vuoto_filtri": "Nessuna installazione con questi filtri.",
  "environments.elenco.troncato": "Sono mostrate le prime {n}: restringi con i filtri.",
} satisfies Source;
