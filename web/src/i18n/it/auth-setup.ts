import type { Source } from "../types";

export default {
  "auth.setup.title": "Crea la prima organizzazione",
  "auth.setup.intro": "Inserisci il codice monouso dal file keys/setup.code nella cartella dati del server. Vale un’ora. Per rinnovarlo riavvia Regia.",
  "auth.setup.code": "Codice di primo avvio",
  "auth.setup.name": "Organizzazione",
  "auth.setup.slug": "Identificativo definitivo",
  "auth.setup.language": "Lingua dell’organizzazione",
  "auth.setup.currency": "Valuta di base (ISO)",
  "auth.setup.admin": "Il primo account amministra l’istanza e questa organizzazione. Dopo la creazione accedi per continuare.",
  "auth.setup.sso": "Usa l’email verificata dell’accesso aziendale. La password locale resta soggetta alle regole dell’istanza.",
  "auth.setup.password": "Password iniziale (almeno 12 caratteri)",
  "auth.setup.confirm": "Conferma password",
  "auth.setup.mismatch": "Le password non coincidono.",
  "auth.setup.submit": "Crea e vai all’accesso",
  "errors.auth.setup_denied": "Codice errato, scaduto o istanza già configurata. Ricarica la pagina per verificare.",
  "errors.auth.setup_fields": "Controlla i dati inseriti. Usa una password di almeno 12 caratteri e fino a 256 byte."
} satisfies Source;
