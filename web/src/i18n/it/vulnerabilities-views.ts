// Testi dei gruppi di chiavi «vulnerabilities.detailView.», «vulnerabilities.triageView.», «vulnerabilities.viewHint.».
import type { Source } from "../types";

export default {
  // Cruscotto richiudibile.

  // Dettaglio di una vulnerabilità.
  "vulnerabilities.detailView.azioni": "Azioni su questa vulnerabilità",
  "vulnerabilities.detailView.strato_immagine": "immagine",
  "vulnerabilities.detailView.strato_applicazione": "applicazione",

  // Triage.
  "vulnerabilities.triageView.manca": "Per dichiarare manca: {cosa}.",
  "vulnerabilities.triageView.manca_status": "la risposta",
  "vulnerabilities.triageView.manca_scope": "l'applicazione",
  "vulnerabilities.triageView.manca_justification": "il motivo",
  "vulnerabilities.triageView.manca_note": "«come lo sai»",
  "vulnerabilities.triageView.manca_until": "una data valida",
  "vulnerabilities.triageView.non_puoi":
    "La dichiarazione la scrive chi fa sicurezza, oppure il referente del team per le proprie applicazioni.",

  // Scheda delle eccezioni.
  "vulnerabilities.viewHint.eccezioni_triage": "Eccezioni e triage",
} satisfies Source;
