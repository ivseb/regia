// «Dati della domanda» modificabili dopo la creazione (verifica di usabilità, G5 e G7): DatiDomanda.tsx.
import type { Source } from "../types";

export default {
  "datiDomanda.edit": "Modifica i dati",
  "datiDomanda.mandatory": "Obbligo normativo",
  "datiDomanda.mandatoryLong": "È un obbligo normativo (la richiesta va in testa alla graduatoria)",
  "datiDomanda.deadline": "Scadenza normativa",
  "datiDomanda.period": "Periodo previsto",
  "datiDomanda.periodTitle": "Stima di massima nel tempo",
  "datiDomanda.periodFrom": "Dal trimestre",
  "datiDomanda.periodTo": "Al trimestre",
  "datiDomanda.periodFromPlan": "Le date vengono dal piano degli impatti: si spostano da lì.",
  "datiDomanda.quarter": "T{n} {year}",
  "datiDomanda.periodSameYear": "T{from} – T{to} {year}",
  "datiDomanda.periodRange": "{from} – {to}",
  "datiDomanda.approved": "Importo approvato",
  "datiDomanda.yes": "sì",
  "datiDomanda.no": "no",
  "datiDomanda.clearHint": "Per togliere una data o una stima svuota il campo. Gli importi sono in migliaia di euro.",
  "datiDomanda.lockedTitle": "Bloccati in «{phase}»",
  "datiDomanda.lockedUntil": "Si modifica fino a «{until}»",
  "datiDomanda.over": "La nuova stima supera l'approvato ({approved}) di {amount}: serve una nuova approvazione.",
  "datiDomanda.reason": "Perché cambi i dati (facoltativo, resta nella storia)",
  "datiDomanda.reasonRequired":
    "Perché cambi i dati (obbligatorio: cambia l'obbligo normativo o la stima di una richiesta approvata)",
  "datiDomanda.history": "ha modificato i dati della domanda, motivo «{reason}»",
  "datiDomanda.historyOver":
    "ha portato la stima a {estimate}, oltre l'approvato di {excess}: serve una nuova approvazione. Motivo «{reason}»",
} satisfies Source;
