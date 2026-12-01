// Notifiche normative: modelli precompilati (DORA, NIS2, notifiche volontarie) e notifiche
// volontarie dell'incidente. Le chiavi iniziano con «notifiche.»: vedi GLOSSARIO.md.
import type { Source } from "../types";

export default {
  // Modelli delle notifiche
  "notifiche.prefill": "Precompila dal modello",
  "notifiche.prefill_busy": "Preparo la bozza…",
  "notifiche.prefilled": {
    one: "Bozza preparata dal modello «{name}»: manca {count} campo da scrivere.",
    other: "Bozza preparata dal modello «{name}»: mancano {count} campi da scrivere.",
  },
  "notifiche.recipient": "Destinatario: {recipient}.",
  "notifiche.check": "Controlla i campi «da verificare» e i riferimenti prima dell'invio: Regia non invia la notifica.",

  // Notifiche volontarie
  "notifiche.voluntary.title": "Notifiche volontarie",
  "notifiche.voluntary.intro":
    "Senza scadenza: si preparano quando una minaccia o un incidente può servire all'autorità o al CSIRT, anche se non scatta l'obbligo.",
  "notifiche.voluntary.dora_volontaria": "DORA · minaccia informatica significativa (art. 19, par. 2)",
  "notifiche.voluntary.nis2_volontaria": "NIS2 · notifica volontaria (art. 30)",
  "notifiche.voluntary.create": "Prepara la notifica volontaria",
  "notifiche.voluntary.mandatory": "L'incidente va già notificato per obbligo secondo questo regime.",
  "notifiche.voluntary.regime_inactive": "Il regime DORA non è attivo: lo schema DORA è spento nella configurazione.",
  "notifiche.voluntary.exists": "Già creata: la trovi qui sopra.",
  "notifiche.voluntary.badge": "volontaria · senza scadenza",
} satisfies Source;
