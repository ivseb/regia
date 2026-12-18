// «Chi approva»: scadenza della decisione e ruoli che le richieste aperte non hanno.
import type { Source } from "../types";

export default {
  "whoApproves.approva.scadenza.label": "Da decidere entro (giorni lavorativi)",
  "whoApproves.approva.scadenza.aiuto":
    "Vuoto o 0: nessuna scadenza. Passata la scadenza ricevono un avviso chi decide, chi ha chiesto e i responsabili di questo iter.",
  "whoApproves.approva.scadenza.giorni": {
    one: "Da decidere entro {count} giorno lavorativo.",
    other: "Da decidere entro {count} giorni lavorativi.",
  },
  "whoApproves.approva.scadenza.nessuna": "Nessuna scadenza per la decisione.",
  "whoApproves.approva.cambia.scadenza":
    "La scadenza della decisione passa da {prima} a {dopo} giorni lavorativi (0 = nessuna).",
  "whoApproves.approva.cambia.scadenzaTolta": "La decisione non avrà più una scadenza.",
  "whoApproves.approva.cambia.ruoloMancante": {
    one: "Attenzione: {count} {cosa} in corso non ha «{role}». Chiedendo l'approvazione si fermerebbe finché qualcuno non lo assegna.",
    other:
      "Attenzione: {count} {cosa} in corso non hanno «{role}». Chiedendo l'approvazione si fermerebbero finché qualcuno non lo assegna.",
  },
} satisfies Source;
