import type { Source } from "../types";

export default {
  "auth.setup.admin":
    "Il primo account amministra l’istanza e questa organizzazione. Dopo la creazione accedi per continuare.",
  "auth.setup.code": "Codice di primo avvio",
  "auth.setup.confirm": "Conferma password",
  "auth.setup.currency": "Valuta di base (ISO)",
  "auth.setup.intro":
    "Inserisci il codice monouso dal file keys/setup.code nella cartella dati del server. Vale un’ora. Per rinnovarlo riavvia Regia.",
  "auth.setup.language": "Lingua dell’organizzazione",
  "auth.setup.mismatch": "Le password non coincidono.",
  "auth.setup.name": "Organizzazione",
  "auth.setup.password": "Password iniziale (almeno 12 caratteri)",
  "auth.setup.slug": "Identificativo definitivo",
  "auth.setup.sso":
    "Usa l’email verificata dell’accesso aziendale. La password locale resta soggetta alle regole dell’istanza.",
  "auth.setup.submit": "Crea e vai all’accesso",
  "auth.setup.title": "Crea la prima organizzazione",
} satisfies Source;
