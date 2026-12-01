// Errori del collegamento delle app con OAuth (internal/api/oauth.go).
import type { Source } from "../types";

export default {
  "errors.oauth.request_not_found": "Richiesta di collegamento inesistente o scaduta: ricomincia dall'app.",
  "errors.oauth.disabled": "Il collegamento delle app con OAuth è spento in questa istanza.",
  "errors.oauth.tenant_unavailable": "In questa organizzazione il collegamento delle app non è disponibile.",
  "errors.oauth.csrf": "Modulo del consenso non valido: ricarica la pagina.",
  "errors.oauth.too_many_grants": "Hai già 50 app collegate: scollegane qualcuna dal profilo.",
  "errors.oauth.grant_not_found": "App collegata inesistente o già scollegata.",
  "errors.oauth.invalid_request": "Richiesta di collegamento non valida: ricomincia dall'app.",
  "errors.oauth.client_not_found": "App inesistente o già revocata.",
} satisfies Source;
