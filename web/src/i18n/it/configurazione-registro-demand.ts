import type { Source } from "../types";

export default {
  // Registro di audit: etichette delle azioni, Approvazioni. Una frase breve al participio, per chi non è tecnico.
  // Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
  // il test internal/platform/audit/etichette_test.go fallisce se ne manca una.
  "configurazione.audit.action.approval.open": "Approvazione aperta",
  "configurazione.audit.action.approval.policy.update": "Politica di approvazione modificata",
  "configurazione.audit.action.approval.together": "Richiesta approvata insieme al budget",
  "configurazione.audit.action.risk.norme.update": "Norme dell'organizzazione modificate",
  "configurazione.audit.action.budget.approved_amount": "Importo approvato indicato prima della decisione",
  "configurazione.audit.action.budget.reduce": "Budget ridotto all'importo approvato",

  // Registro di audit: etichette delle azioni dell'ondata 2 (dossier, piano documentale, ritorno alla richiesta).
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

  // Registro di audit: chiarimenti al richiedente (C11, C12, C13).
  "configurazione.audit.action.demand.clarify_ask": "Chiarimento chiesto al richiedente",
  "configurazione.audit.action.demand.clarify_answer": "Chiarimento risposto dal richiedente",
  "configurazione.audit.action.portal.return_answer": "Risposta del richiedente al rimando in bozza",

  // Registro di audit: etichette delle azioni, Portale. Una frase breve al participio, per chi non è tecnico.
  // Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
  // il test internal/platform/audit/etichette_test.go fallisce se ne manca una.
  "configurazione.audit.action.portal.entry.create": "Voce del portale creata",
  "configurazione.audit.action.portal.edit": "Richiesta modificata dal portale",
  "configurazione.audit.action.portal.entry.update": "Voce del portale modificata",
  "configurazione.audit.action.portal.entry.publish": "Voce del portale pubblicata",
  "configurazione.audit.action.portal.entry.discard": "Bozza della voce del portale scartata",
  "configurazione.audit.action.portal.entry.reorder": "Ordine delle voci del portale cambiato",
  "configurazione.audit.action.portal.settings.update": "Impostazioni del portale modificate",
  "configurazione.audit.action.portal.submit": "Richiesta inviata dal portale",
  "configurazione.audit.action.portal.support": "Richiesta di aiuto dal portale",
  "configurazione.audit.action.report.settings.update": "Impostazioni dei rapporti modificate",

  // Registro di audit: etichette delle azioni, Requisiti. Una frase breve al participio, per chi non è tecnico.
  // Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
  // il test internal/platform/audit/etichette_test.go fallisce se ne manca una.
  "configurazione.audit.action.requirement.create": "Requisito creato",
  "configurazione.audit.action.requirement.update": "Requisito modificato",
  "configurazione.audit.action.requirement.baseline": "Base di riferimento del requisito fissata",
  "configurazione.audit.action.requirement.ready": "Requisito dichiarato pronto",
  "configurazione.audit.action.requirement.verify": "Requisito verificato",
  "configurazione.audit.action.requirement_catalog.draft": "Bozza del catalogo dei requisiti salvata",
  "configurazione.audit.action.requirement_catalog.discard": "Bozza del catalogo dei requisiti scartata",
  "configurazione.audit.action.requirement_catalog.publish": "Catalogo dei requisiti pubblicato",
  "configurazione.audit.action.requirement_config.import": "Configurazione dei requisiti importata",
  "configurazione.audit.action.requirement_settings.update": "Impostazioni dei requisiti modificate",
  "configurazione.audit.action.exception.create": "Deroga richiesta",
  "configurazione.audit.action.exception.update": "Deroga modificata",
  "configurazione.audit.action.exception_policy.update": "Politica delle deroghe modificata",

  // Registro di audit: «Non mi serve più» (C16) e «Proponi al comitato» (C33).
  "configurazione.audit.action.demand.close_ask": "Chiusura della richiesta chiesta dal richiedente",
  "configurazione.audit.action.demand.nudge": "Sollecito di chi segue la richiesta, mandato dal richiedente",
  "configurazione.audit.action.demand.close_answer": "Richiesta di chiusura decisa",
  "configurazione.audit.action.governance.proposal.create": "Richiesta proposta a un organo",
  "configurazione.audit.action.governance.proposal.add": "Proposta messa all'ordine del giorno",
  "configurazione.audit.action.governance.proposal.decline": "Proposta all'organo non accolta",
  "configurazione.audit.action.governance.proposal.withdraw": "Proposta all'organo ritirata",

  // Registro di audit: triage delle vulnerabilità (dichiarazioni VEX, internal/modules/devsecops/vulnvex.go).
  "configurazione.audit.action.devsecops.vex_create": "Triage di una vulnerabilità dichiarato",
  "configurazione.audit.action.devsecops.vex_revoke": "Triage di una vulnerabilità ritirato",

  // Registro di audit: etichette delle azioni, Valutazioni e questionari. Una frase breve al participio, per chi non è tecnico.
  // Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
  // il test internal/platform/audit/etichette_test.go fallisce se ne manca una.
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
