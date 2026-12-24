// Errori dell'accesso d'emergenza, dei ruoli con scadenza obbligatoria e del perimetro di sola lettura.
import type { Source } from "../types";

export default {
  "errors.validation.emergency.disabled": "L'accesso d'emergenza non è attivo in questa organizzazione.",
  "errors.validation.emergency.reason": "Scrivi il motivo (al massimo 1000 caratteri).",
  "errors.validation.emergency.hours": "Scegli da 1 a {max} ore.",
  "errors.validation.emergency.target": "Indica un'unità oppure un oggetto esistente.",
  "errors.validation.emergency.role": "Questo ruolo non dà l'accesso d'emergenza, oppure non lo hai.",
  "errors.validation.emergency.role_scope": "Il ruolo non si dà su questo tipo di bersaglio.",
  "errors.validation.emergency.role_admin":
    "Un ruolo con permessi d'amministrazione o di configurazione non può dare l'accesso d'emergenza.",
  "errors.validation.emergency.already_active": "Hai già un accesso d'emergenza attivo qui.",
  "errors.validation.emergency.outcome": "Scegli l'esito: giustificato o non giustificato.",
  "errors.validation.emergency.note": "Scrivi la nota del riesame (al massimo 2000 caratteri).",
  "errors.validation.emergency.reviewed": "Il riesame è già chiuso.",
  "errors.validation.emergency.scope": "Elenco non valido.",
  "errors.validation.role.organization_scope": "Scegli un ruolo assegnabile su tutta l’organizzazione.",
  "errors.validation.role.expiry_required": "Questo ruolo si assegna solo con una scadenza.",
  "errors.validation.role.expiry_too_long": "La scadenza supera il limite di questo ruolo.",
  "errors.perimeter.read_only": "Il tuo accesso è di sola lettura.",
} satisfies Source;
