// Registro di audit: etichette delle azioni dell'ondata 2 (dossier, piano documentale, ritorno alla richiesta).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.budget.return_unused": "Budget non impegnato restituito",
  "configurazione.audit.action.demand.return": "Richiesta riportata al business",
  "configurazione.audit.action.demand.return.decide": "Decisione del business sul ritorno",
  "configurazione.audit.action.demand.settings": "Impostazioni del demand modificate",
  "configurazione.audit.action.pianodoc.complete": "Documento del piano completato",
  "configurazione.audit.action.pianodoc.config": "Piano documentale modificato",
  "configurazione.audit.action.pianodoc.recalc": "Piano documentale ricalcolato",
  "configurazione.audit.action.pianodoc.required": "Documento richiesto dal piano",
  "configurazione.audit.action.process.variant": "Variante di processo cambiata",
  "configurazione.audit.action.project.close_return": "Progetto chiuso con restituzione del budget",
  "configurazione.audit.action.projects.plan_template": "Modello di piano modificato",
  "configurazione.audit.action.review.revisit": "Valutazione da rivedere",
  "configurazione.audit.action.review.revisit_clear": "Valutazione confermata dopo il cambio di un dato",
  "configurazione.audit.action.pianodoc.remind": "Autore di un documento del piano sollecitato",
} satisfies Source;
