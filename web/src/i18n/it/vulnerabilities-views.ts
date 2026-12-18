// Testi dei gruppi di chiavi «vulnerabilities.detailView.», «vulnerabilities.triageView.», «vulnerabilities.viewHint.».
import type { Source } from "../types";

export default {
  // Cruscotto richiudibile.

  // Dettaglio di una vulnerabilità.
  "vulnerabilities.detailView.azioni": "Azioni su questa vulnerabilità",
  "vulnerabilities.detailView.image_layer": "immagine",
  "vulnerabilities.detailView.application_layer": "applicazione",

  // Triage.
  "vulnerabilities.triageView.manca": "Per dichiarare manca: {cosa}.",
  "vulnerabilities.triageView.missing_status": "la risposta",
  "vulnerabilities.triageView.missing_scope": "l'applicazione",
  "vulnerabilities.triageView.missing_justification": "il motivo",
  "vulnerabilities.triageView.missing_note": "«come lo sai»",
  "vulnerabilities.triageView.missing_until": "una data valida",
  "vulnerabilities.triageView.you_cannot":
    "La dichiarazione la scrive chi fa sicurezza, oppure il referente del team per le proprie applicazioni.",

  // Scheda delle eccezioni.
  "vulnerabilities.viewHint.exceptions_triage": "Eccezioni e triage",
} satisfies Source;
