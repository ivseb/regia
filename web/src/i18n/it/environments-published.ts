// Versioni pubblicate: rilasci senza un ambiente. Pubblicata non vuol dire installata: dove gira
// lo dicono i deploy (matrice, elenco dei rilasci, schede).
import type { Source } from "../types";

export default {
  "environments.pubblicata.column": "Pubblicata",
  "environments.pubblicata.column_note": "non installata",
  "environments.pubblicata.column_title":
    "L'ultima versione pubblicata, quando nessun deploy dice che gira in un ambiente.",
  "environments.pubblicata.dal": "Pubblicata il {day}",
  "environments.pubblicata.breve": "pubblicata",
  "environments.pubblicata.not_installed": "non risulta installata",
  "environments.pubblicata.stato": "Pubblicato",
  "environments.pubblicata.runs_in": "gira in {ambienti}",
  "environments.pubblicata.source":
    "Pubblicata il {data}. Il rilascio non dice in quale ambiente: dove gira lo dicono i deploy.",
  "environments.pubblicata.note": "Pubblicata il {data}.",
  "environments.pubblicata.attivita": "pubblicata la versione {version} di {service}",
  "environments.pubblicata.connector": "{tag} → versione {version} pubblicata, {date}",
  "environments.pubblicata.field_empty": "nessuno",
  "environments.pubblicata.field_help":
    "Solo se pubblicare una Release vuol dire installarla lì. Vuoto: la Release è una versione pubblicata, e dove gira lo dicono i deploy.",
} satisfies Source;
