// Firma in attesa su un documento in revisione: WaitingSignature.tsx, «In attesa di altri» di Da fare.
import type { Source } from "../types";

export default {
  "signature.chiesta": "Revisione chiesta da {name} {when}.",
  "signature.chiestaSenzaNome": "Revisione chiesta {when}.",
  "signature.scala": "Scala a…",
  "signature.escalaChi":
    "Se non risponde, rivolgiti a chi amministra le approvazioni dei documenti: può riassegnare il passo a un'altra persona.",
  "signature.senzaScadenza": "senza scadenza",
  "signature.escalaChiNome":
    "Se non risponde, rivolgiti a {names}, che amministra le approvazioni dei documenti: può riassegnare il passo a un'altra persona.",
  "signature.scalaA": "«Scala a…» sposta il passo di {approver} su una persona che scegli tu.",
  // Da fare: «In attesa di altri».
  "signature.sec.titolo": "In attesa di altri",
  "signature.sec.aiuto":
    "Le firme e le approvazioni che hai chiesto tu e che aspettano qualcuno, con da quando e il pulsante per sollecitare. Non contano tra le cose da fare.",
  "signature.voce.fase": "fase {stage}",
  "signature.voce.chi": "da {who}",
  "signature.voce.nessuno": "nessuno può decidere adesso",
  "signature.voce.apri": "Apri",
} satisfies Source;
