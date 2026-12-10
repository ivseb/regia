// Registro di audit: etichette delle azioni, Valutazioni e questionari. Una frase breve al participio, per chi non è tecnico.
// Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
// il test internal/platform/audit/etichette_test.go fallisce se ne manca una.
import type { Source } from "../types";

export default {
  "configurazione.audit.action.review.open": "Valutazione aperta",
  "configurazione.audit.action.review.decide": "Valutazione decisa",
  "configurazione.audit.action.review.not_needed": "Valutazione non più necessaria (cambio di variante)",
  "configurazione.audit.action.review_config.import": "Configurazione delle valutazioni importata",
  "configurazione.audit.action.review_team.create": "Team valutatore creato",
  "configurazione.audit.action.review_team.update": "Team valutatore modificato",
  "configurazione.audit.action.review_type.create": "Tipo di valutazione creato",
  "configurazione.audit.action.review_type.update": "Tipo di valutazione modificato",
  "configurazione.audit.action.questionnaire.draft": "Bozza del questionario salvata",
  "configurazione.audit.action.questionnaire.discard": "Bozza del questionario scartata",
  "configurazione.audit.action.questionnaire.publish": "Questionario pubblicato",
  "configurazione.audit.action.scorecard.draft": "Bozza della scheda di valutazione salvata",
  "configurazione.audit.action.scorecard.discard": "Bozza della scheda di valutazione scartata",
  "configurazione.audit.action.scorecard.publish": "Scheda di valutazione pubblicata",
  "configurazione.audit.action.scorecard.score": "Punteggio assegnato",
} satisfies Source;
