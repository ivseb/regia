// «Chi approva», cancelli di fase: la scelta di non chiedere nessuna firma.
import type { Source } from "../types";

export default {
  "whoApproves.approva.automatic.legend": "Che cosa apre il cancello",
  "whoApproves.approva.automatic.sign": "La firma di chi scegli qui sotto",
  "whoApproves.approva.automatic.none":
    "Nessuna firma: il cancello si apre da solo quando i documenti richiesti fino a quella fase sono approvati",
  "whoApproves.approva.automatic.noDocuments":
    "Una fase senza documenti richiesti si apre quando il suo lavoro è concluso.",
  "whoApproves.approva.automatic.short": "Nessuna firma: si apre da solo",
  "whoApproves.approva.cambia.signatureDropped":
    "«{soglia}»: non serve più nessuna firma (prima {prima}). Il cancello si apre da solo quando i documenti richiesti sono approvati. Nei progetti in corso, quelli già pronti si aprono poco dopo.",
  "whoApproves.approva.cambia.signatureRequired":
    "«{soglia}»: il cancello non si apre più da solo, serve la firma: {dopo}. Quelli già aperti restano aperti.",
} satisfies Source;
