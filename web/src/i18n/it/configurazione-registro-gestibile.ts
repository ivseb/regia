// Registro di audit: comandi per cambiare ciò che si vede (conformità gestibile, C8-C20).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.architecture.asset.kind": "Tipo di un asset logico cambiato",
  "configurazione.audit.action.devsecops.campaign_update": "Campagna di correzione modificata",
  "configurazione.audit.action.devsecops.recipe_delete": "Ricetta di correzione tolta",
  "configurazione.audit.action.regulatory_notification.correct": "Invio di una notifica normativa corretto",
  "configurazione.audit.action.regulatory_notification.reopen": "Notifica normativa rimessa da fare",
  "configurazione.audit.action.problem.work_link": "Lavoro collegato a un problema",
  "configurazione.audit.action.problem.work_unlink": "Collegamento a un lavoro tolto",
  "configurazione.audit.action.grc.evidence.update": "Evidenza corretta",
  "configurazione.audit.action.grc.audit.engagement.update": "Incarico di audit modificato",
  "configurazione.audit.action.grc.audit.request.update": "Richiesta di audit modificata",
  "configurazione.audit.action.grc.audit.finding.update": "Rilievo di audit modificato",
} satisfies Source;
