// Notifiche normative: modelli precompilati (DORA, NIS2, notifiche volontarie) e notifiche
// volontarie dell'incidente. Le chiavi iniziano con «notifications.»: vedi GLOSSARIO.md.
import type { Source } from "../types";

export default {
  // Modelli delle notifiche
  "notifications.prefill": "Precompila dal modello",
  "notifications.prefill_busy": "Preparo la bozza…",
  "notifications.prefilled": {
    one: "Bozza preparata dal modello «{name}»: manca {count} campo da scrivere.",
    other: "Bozza preparata dal modello «{name}»: mancano {count} campi da scrivere.",
  },
  "notifications.recipient": "Destinatario: {recipient}.",
  "notifications.check":
    "Controlla i campi «da verificare» e i riferimenti prima dell'invio: Regia non invia la notifica.",

  // Notifiche volontarie
  "notifications.voluntary.title": "Notifiche volontarie",
  "notifications.voluntary.intro":
    "Senza scadenza: si preparano quando una minaccia o un incidente può servire all'autorità o al CSIRT, anche se non scatta l'obbligo.",
  "notifications.voluntary.dora_volontaria": "DORA · minaccia informatica significativa (art. 19, par. 2)",
  "notifications.voluntary.nis2_volontaria": "NIS2 · notifica volontaria (art. 30)",
  "notifications.voluntary.create": "Prepara la notifica volontaria",
  "notifications.voluntary.mandatory": "L'incidente va già notificato per obbligo secondo questo regime.",
  "notifications.voluntary.regime_inactive":
    "Il regime DORA non è attivo: lo schema DORA è spento nella configurazione.",
  "notifications.voluntary.exists": "Già creata: la trovi qui sopra.",
  "notifications.voluntary.badge": "volontaria · senza scadenza",
} satisfies Source;
