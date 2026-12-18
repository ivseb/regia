// «Chi approva»: scadenza della decisione e ruoli che le richieste aperte non hanno (verifica di usabilità, G4 e G8).
import type { Source } from "../types";

export default {
  "chi.approva.scadenza.label": "Da decidere entro (giorni lavorativi)",
  "chi.approva.scadenza.aiuto":
    "Vuoto o 0: nessuna scadenza. Passata la scadenza ricevono un avviso chi decide, chi ha chiesto e i responsabili di questo iter.",
  "chi.approva.scadenza.giorni": {
    one: "Da decidere entro {count} giorno lavorativo.",
    other: "Da decidere entro {count} giorni lavorativi.",
  },
  "chi.approva.scadenza.nessuna": "Nessuna scadenza per la decisione.",
  "chi.approva.cambia.scadenza":
    "La scadenza della decisione passa da {prima} a {dopo} giorni lavorativi (0 = nessuna).",
  "chi.approva.cambia.scadenzaTolta": "La decisione non avrà più una scadenza.",
  "chi.approva.cambia.ruoloMancante": {
    one: "Attenzione: {count} {cosa} in corso non ha «{role}». Chiedendo l'approvazione si fermerebbe finché qualcuno non lo assegna.",
    other:
      "Attenzione: {count} {cosa} in corso non hanno «{role}». Chiedendo l'approvazione si fermerebbero finché qualcuno non lo assegna.",
  },
} satisfies Source;
