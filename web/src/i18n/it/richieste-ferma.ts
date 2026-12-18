// La richiesta ferma dopo l'ingresso in portafoglio: la riga in testata e la scelta dell'organizzazione.
import type { Source } from "../types";

export default {
  "richieste.ferma.line":
    "La richiesta è in portafoglio: si cambia solo il budget. Per cambiare il perimetro serve una change request del progetto.",
  "richieste.ferma.setting.title": "Dopo l'ingresso in portafoglio",
  "richieste.ferma.setting.check": "Dopo l'ingresso in portafoglio la richiesta non si modifica più, tranne il budget",
  "richieste.ferma.setting.help":
    "Titolo, descrizione, campi, dati della domanda e aree toccate restano come sono stati approvati; il perimetro lo cambia una change request del progetto. Commenti, allegati, osservatori e ruoli restano liberi. Chi amministra l'organizzazione può sempre modificare, e la storia lo segna.",
  "richieste.ferma.setting.saved": "Salvato",
} satisfies Source;
