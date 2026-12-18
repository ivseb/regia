// Il lavoro dello sviluppatore nella pagina di una story: «Ho finito», «Registra ore», criteri di accettazione.
import type { Source } from "../types";

export default {
  "work.vista.finished": "Ho finito: {label}",
  "work.vista.whoReviews": "La rivede: {who}",
  "work.vista.whoReviewsWhoCan": "La rivede chi ha il permesso di chiuderla o rimandarla indietro.",
  "work.vista.altro": "Altro",
  "work.vista.otherLabel": "Altro: altre azioni sul lavoro",
  "work.vista.inviata": "Passata a «{phase}». La rivede: {who}.",
  "work.vista.sentNone": "Passata a «{phase}». La rivede chi può chiuderla o rimandarla indietro.",
  "work.vista.hoursTitle": "Ore sul lavoro",
  "work.vista.recordHours": "Registra ore",
  "work.vista.hoursCancel": "Annulla",
  "work.vista.hoursSaved": "Ore registrate.",
  "work.vista.hoursTotal": "Ore registrate: {time}",
  "work.vista.hoursNone": "Nessuna ora registrata",
  "work.vista.inviteCriteria":
    "Nessun criterio scritto. Scrivi come si capisce che la story è finita: clicca qui sotto.",
  "work.vista.emptyCriteria": "Nessun criterio scritto.",
} satisfies Source;
