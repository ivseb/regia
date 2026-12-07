// DevSecOps, scheda «Installazioni»: l'elenco di tutta l'organizzazione (pages/devsecops/ElencoInstallazioni.tsx).
import type { Source } from "../types";

export default {
  "ambienti.elenco.palette": "DevSecOps: installazioni",
  "ambienti.elenco.intro": "Ogni servizio in ogni ambiente: la versione che gira, l'indirizzo e se è raggiungibile da Internet. Per aggiungerne una o dire che non gira più, apri l'applicazione.",
  "ambienti.elenco.conteggio": { one: "{count} installazione", other: "{count} installazioni" },
  "ambienti.elenco.cerca": "Applicazione, servizio, indirizzo o versione",
  "ambienti.elenco.tutti_ambienti": "Tutti",
  "ambienti.elenco.tutte_esposizioni": "Tutte",
  "ambienti.elenco.anche_dismesse": "Anche le dismesse",
  "ambienti.elenco.applicazione": "Applicazione",
  "ambienti.elenco.versione": "Versione",
  "ambienti.elenco.dal": "dal {day}",
  "ambienti.elenco.fino_al": "dismessa il {day}",
  "ambienti.elenco.azioni": "Azioni",
  "ambienti.elenco.senza_applicazione": "senza applicazione",
  "ambienti.elenco.modifica_nome": "Modifica {service} in {environment}",
  "ambienti.elenco.vuoto": "Nessuna installazione finora. Nascono dai deploy dichiarati dalle pipeline, o si aggiungono dalla scheda «Servizi e rilasci» di un'applicazione.",
  "ambienti.elenco.vuoto_filtri": "Nessuna installazione con questi filtri.",
  "ambienti.elenco.troncato": "Sono mostrate le prime {n}: restringi con i filtri.",
} satisfies Source;
