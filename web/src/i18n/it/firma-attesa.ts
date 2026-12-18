// Firma in attesa su un documento in revisione (verifica di usabilità, L9): FirmaInAttesa.tsx, «In attesa di altri» di Da fare.
import type { Source } from "../types";

export default {
  "firma.chiesta": "Revisione chiesta da {name} {when}.",
  "firma.chiestaSenzaNome": "Revisione chiesta {when}.",
  "firma.scala": "Scala a…",
  "firma.escalaChi":
    "Se non risponde, rivolgiti a chi amministra le approvazioni dei documenti: può riassegnare il passo a un'altra persona.",
  "firma.senzaScadenza": "senza scadenza",
  "firma.escalaChiNome":
    "Se non risponde, rivolgiti a {names}, che amministra le approvazioni dei documenti: può riassegnare il passo a un'altra persona.",
  "firma.scalaA": "«Scala a…» sposta il passo di {approver} su una persona che scegli tu.",
  // Da fare: «In attesa di altri».
  "firma.sec.titolo": "In attesa di altri",
  "firma.sec.aiuto":
    "Le firme e le approvazioni che hai chiesto tu e che aspettano qualcuno, con da quando e il pulsante per sollecitare. Non contano tra le cose da fare.",
  "firma.voce.fase": "fase {stage}",
  "firma.voce.chi": "da {who}",
  "firma.voce.nessuno": "nessuno può decidere adesso",
  "firma.voce.apri": "Apri",
} satisfies Source;
