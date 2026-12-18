// Versioni pubblicate: rilasci senza un ambiente. Pubblicata non vuol dire installata: dove gira
// lo dicono i deploy (matrice, elenco dei rilasci, schede).
import type { Source } from "../types";

export default {
  "environments.pubblicata.colonna": "Pubblicata",
  "environments.pubblicata.colonna_nota": "non installata",
  "environments.pubblicata.colonna_title":
    "L'ultima versione pubblicata, quando nessun deploy dice che gira in un ambiente.",
  "environments.pubblicata.dal": "Pubblicata il {day}",
  "environments.pubblicata.breve": "pubblicata",
  "environments.pubblicata.non_installata": "non risulta installata",
  "environments.pubblicata.stato": "Pubblicato",
  "environments.pubblicata.gira_in": "gira in {ambienti}",
  "environments.pubblicata.provenienza":
    "Pubblicata il {data}. Il rilascio non dice in quale ambiente: dove gira lo dicono i deploy.",
  "environments.pubblicata.note": "Pubblicata il {data}.",
  "environments.pubblicata.attivita": "pubblicata la versione {version} di {service}",
  "environments.pubblicata.connettore": "{tag} → versione {version} pubblicata, {date}",
  "environments.pubblicata.campo_vuoto": "nessuno",
  "environments.pubblicata.campo_aiuto":
    "Solo se pubblicare una Release vuol dire installarla lì. Vuoto: la Release è una versione pubblicata, e dove gira lo dicono i deploy.",
} satisfies Source;
