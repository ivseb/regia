// Registro di audit: etichette delle azioni, Governance. Una frase breve al participio, per chi non è tecnico.
// Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
// il test internal/platform/audit/etichette_test.go fallisce se ne manca una.
import type { Source } from "../types";

export default {
  "configurazione.audit.action.governance.body.create": "Organo di governance creato",
  "configurazione.audit.action.governance.body.update": "Organo di governance modificato",
  "configurazione.audit.action.governance.body.merge": "Due organi di governance riuniti",
  "configurazione.audit.action.governance.meeting.create": "Riunione creata",
  "configurazione.audit.action.governance.meeting.update": "Riunione modificata",
  "configurazione.audit.action.governance.meeting.status": "Stato della riunione cambiato",
  "configurazione.audit.action.governance.meeting.attendance": "Presenze della riunione registrate",
  "configurazione.audit.action.governance.meeting.decision": "Decisione della riunione registrata",
  "configurazione.audit.action.governance.meeting.item_add": "Punto aggiunto alla riunione",
  "configurazione.audit.action.governance.meeting.item_remove": "Punto tolto dalla riunione",
  "configurazione.audit.action.governance.minutes.draft": "Verbale redatto",
  "configurazione.audit.action.governance.minutes.approve": "Verbale approvato",
  "configurazione.audit.action.portfolio.minutes.generate": "Verbale del portafoglio generato",
  "configurazione.audit.action.portfolio.rank": "Graduatoria del portafoglio aggiornata",
  "configurazione.audit.action.portfolio.scenario.save": "Scenario del portafoglio salvato",
  "configurazione.audit.action.portfolio.scenario.delete": "Scenario del portafoglio eliminato",
  "configurazione.audit.action.portfolio.settings": "Impostazioni del portafoglio modificate",
  "configurazione.audit.action.governance.meeting.compose": "Ordine del giorno composto da Regia",
  "configurazione.audit.action.change_model.create": "Modello di change standard creato",
  "configurazione.audit.action.change_model.update": "Modello di change standard modificato",
  "configurazione.audit.action.change_model.revoke_proposed": "Revoca del modello di change proposta",
  "configurazione.audit.action.change_model.revoke_dismissed": "Proposta di revoca del modello respinta",
  "configurazione.audit.action.change_model.revoked": "Modello di change standard revocato",
} satisfies Source;
