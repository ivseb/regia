// Testi dei gruppi di chiavi «privacy.page.», «privacy.breach.».
import type { Source } from "../types";

export default {
  // Privacy: violazioni e incidenti da valutare
  "privacy.page.daValutare": "Da valutare ({n})",
  "privacy.page.daValutareAiuto":
    "Incidenti che toccano un'applicazione con dati personali o un trattamento, che nessuno ha ancora valutato. Non c'è nessun conto alla rovescia finché non decidi che è una violazione.",
  "privacy.page.daValutareLista": "Incidenti da valutare",
  "privacy.page.altri": "Altri incidenti",
  "privacy.page.eViolazione": "È una violazione",
  "privacy.page.nonEViolazione": "Non è una violazione",
  "privacy.page.homeDaValutare": "Incidenti da valutare",
  "privacy.page.valutaOra": "Valuta gli incidenti",
  "privacy.page.incidenteTitolo": "Incidente su dati personali, da valutare",
  "privacy.page.incidenteDaValutare":
    "Il DPO deve ancora decidere se è una violazione di dati personali. Finché non lo decide non c'è nessuna scadenza.",
  "privacy.page.status.to_assess": "Da valutare",
  "privacy.page.status.none": "Non è una violazione",
  "privacy.page.notifToAssess": "<f>Incidente su dati personali</f>: da valutare se è una violazione",

  // Vista DPO: segnalare una violazione.
  "privacy.breach.segnala": "Segnala una violazione",
  "privacy.breach.aiuto":
    "Si apre un incidente già segnato come violazione di dati personali: il termine di 72 ore parte dalla rilevazione.",
  "privacy.breach.nota": "Dati personali coinvolti",
  "privacy.breach.notaEsempio": "Es. indirizzi email e numeri di telefono di circa 2.000 clienti",
  "privacy.breach.registra": "Registra la violazione",
  "privacy.breach.fatto": "Violazione registrata sull'incidente {key}.",
  "privacy.breach.chiApre":
    "Una violazione si registra su un incidente, e gli incidenti li apre l'incident manager: {who}. Scrivigli cosa è successo e quando l'avete scoperto: appena lo apre la violazione compare qui.",
  "privacy.breach.chiApreNessuno":
    "Una violazione si registra su un incidente, ma nessuno ha il ruolo di incident manager: chiedi all'amministratore di assegnarlo.",
} satisfies Source;
