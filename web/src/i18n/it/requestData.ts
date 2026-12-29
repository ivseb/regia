// «Dati della domanda» modificabili dopo la creazione: DemandData.tsx.
import type { Source } from "../types";

export default {
  "requestData.edit": "Modifica i dati",
  "requestData.mandatory": "Obbligo normativo",
  "requestData.mandatoryLong": "È un obbligo normativo (la richiesta va in testa alla graduatoria)",
  "requestData.deadline": "Scadenza normativa",
  "requestData.period": "Periodo previsto",
  "requestData.periodTitle": "Stima di massima nel tempo",
  "requestData.periodFrom": "Dal trimestre",
  "requestData.periodTo": "Al trimestre",
  "requestData.periodFromPlan": "Le date vengono dal piano degli impatti: si spostano da lì.",
  "requestData.quarter": "T{n} {year}",
  "requestData.periodSameYear": "T{from} – T{to} {year}",
  "requestData.periodRange": "{from} – {to}",
  "requestData.approved": "Importo approvato",
  "requestData.yes": "sì",
  "requestData.no": "no",
  "requestData.clearHint":
    "Per togliere una data o una stima svuota il campo. Gli importi sono in euro: «200mila» vale 200.000.",
  "requestData.lockedTitle": "Bloccati in «{phase}»",
  "requestData.lockedUntil": "Si modifica fino a «{until}»",
  "requestData.over": "La nuova stima supera l'approvato ({approved}) di {amount}: serve una nuova approvazione.",
  "requestData.reason": "Perché cambi i dati (facoltativo, resta nella storia)",
  "requestData.reasonRequired":
    "Perché cambi i dati (obbligatorio: cambia l'obbligo normativo o la stima di una richiesta approvata)",
  "requestData.history": "ha modificato i dati della domanda, motivo «{reason}»",
  "requestData.historyOver":
    "ha portato la stima a {estimate}, oltre l'approvato di {excess}: serve una nuova approvazione. Motivo «{reason}»",
} satisfies Source;
