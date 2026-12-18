// Versioni pubblicate: rilasci senza un ambiente. Pubblicata non vuol dire installata: dove gira
// lo dicono i deploy (matrice, elenco dei rilasci, schede).
import type { Source } from "../types";

export default {
  "ambienti.pubblicata.colonna": "Pubblicata",
  "ambienti.pubblicata.colonna_nota": "non installata",
  "ambienti.pubblicata.colonna_title":
    "L'ultima versione pubblicata, quando nessun deploy dice che gira in un ambiente.",
  "ambienti.pubblicata.dal": "Pubblicata il {day}",
  "ambienti.pubblicata.breve": "pubblicata",
  "ambienti.pubblicata.non_installata": "non risulta installata",
  "ambienti.pubblicata.stato": "Pubblicato",
  "ambienti.pubblicata.gira_in": "gira in {ambienti}",
  "ambienti.pubblicata.provenienza":
    "Pubblicata il {data}. Il rilascio non dice in quale ambiente: dove gira lo dicono i deploy.",
  "ambienti.pubblicata.note": "Pubblicata il {data}.",
  "ambienti.pubblicata.attivita": "pubblicata la versione {version} di {service}",
  "ambienti.pubblicata.connettore": "{tag} → versione {version} pubblicata, {date}",
  "ambienti.pubblicata.campo_vuoto": "nessuno",
  "ambienti.pubblicata.campo_aiuto":
    "Solo se pubblicare una Release vuol dire installarla lì. Vuoto: la Release è una versione pubblicata, e dove gira lo dicono i deploy.",
} satisfies Source;
