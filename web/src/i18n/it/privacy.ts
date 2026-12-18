// Testi dei gruppi di chiavi «privacy.page.», «privacy.breach.».
import type { Source } from "../types";

export default {
  // Privacy: violazioni e incidenti da valutare
  "privacy.page.toAssess": "Da valutare ({n})",
  "privacy.page.toAssessHelp":
    "Incidenti che toccano un'applicazione con dati personali o un trattamento, che nessuno ha ancora valutato. Non c'è nessun conto alla rovescia finché non decidi che è una violazione.",
  "privacy.page.toAssessList": "Incidenti da valutare",
  "privacy.page.others_m": "Altri incidenti",
  "privacy.page.andViolation": "È una violazione",
  "privacy.page.isNotViolation": "Non è una violazione",
  "privacy.page.homeToAssess": "Incidenti da valutare",
  "privacy.page.valutaOra": "Valuta gli incidenti",
  "privacy.page.incidentTitle": "Incidente su dati personali, da valutare",
  "privacy.page.incidentToAssess":
    "Il DPO deve ancora decidere se è una violazione di dati personali. Finché non lo decide non c'è nessuna scadenza.",
  "privacy.page.status.to_assess": "Da valutare",
  "privacy.page.status.none": "Non è una violazione",
  "privacy.page.notifToAssess": "<f>Incidente su dati personali</f>: da valutare se è una violazione",

  // Vista DPO: segnalare una violazione.
  "privacy.breach.report": "Segnala una violazione",
  "privacy.breach.aiuto":
    "Si apre un incidente già segnato come violazione di dati personali: il termine di 72 ore parte dalla rilevazione.",
  "privacy.breach.nota": "Dati personali coinvolti",
  "privacy.breach.noteExample": "Es. indirizzi email e numeri di telefono di circa 2.000 clienti",
  "privacy.breach.registra": "Registra la violazione",
  "privacy.breach.fatto": "Violazione registrata sull'incidente {key}.",
  "privacy.breach.whoOpens":
    "Una violazione si registra su un incidente, e gli incidenti li apre l'incident manager: {who}. Scrivigli cosa è successo e quando l'avete scoperto: appena lo apre la violazione compare qui.",
  "privacy.breach.whoOpensNobody":
    "Una violazione si registra su un incidente, ma nessuno ha il ruolo di incident manager: chiedi all'amministratore di assegnarlo.",
} satisfies Source;
