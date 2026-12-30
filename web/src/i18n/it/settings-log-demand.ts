import type { Source } from "../types";

export default {
  // Registro di audit: etichette delle azioni, Approvazioni. Una frase breve al participio, per chi non è tecnico.
  // Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
  // il test internal/platform/audit/labels_test.go fallisce se ne manca una.
  "settings.audit.action.approval.open": "Approvazione aperta",
  "settings.audit.action.approval.policy.update": "Politica di approvazione modificata",
  "settings.audit.action.approval.together": "Richiesta approvata insieme al budget",
  "settings.audit.action.risk.norme.update": "Norme dell'organizzazione modificate",
  "settings.audit.action.budget.approved_amount": "Importo approvato indicato prima della decisione",
  "settings.audit.action.budget.reduce": "Budget ridotto all'importo approvato",

  // Registro di audit: etichette delle azioni (dossier, piano documentale, ritorno alla richiesta).
  "settings.audit.action.budget.return_unused": "Soldi non usati restituiti alle aree",
  "settings.audit.action.demand.return": "Richiesta riportata al business",
  "settings.audit.action.demand.return.decide": "Decisione del business sul ritorno",
  "settings.audit.action.demand.drivers": "Motivazioni delle richieste modificate",
  "settings.audit.action.demand.settings": "Impostazioni del demand modificate",
  "settings.audit.action.docplan.complete": "Documento del piano completato",
  "settings.audit.action.docplan.config": "Piano documentale modificato",
  "settings.audit.action.docplan.recalc": "Piano documentale ricalcolato",
  "settings.audit.action.docplan.required": "Documento richiesto dal piano",
  "settings.audit.action.process.variant": "Variante di processo cambiata",
  "settings.audit.action.project.close_return": "Progetto chiuso con restituzione del budget",
  "settings.audit.action.projects.plan_template": "Modello di piano modificato",
  "settings.audit.action.review.revisit": "Valutazione da rivedere",
  "settings.audit.action.review.revisit_clear": "Valutazione confermata dopo il cambio di un dato",
  "settings.audit.action.docplan.remind": "Autore di un documento del piano sollecitato",

  // Registro di audit: chiarimenti al richiedente.
  "settings.audit.action.demand.clarify_ask": "Chiarimento chiesto al richiedente",
  "settings.audit.action.demand.clarify_answer": "Chiarimento risposto dal richiedente",
  "settings.audit.action.portal.return_answer": "Risposta del richiedente al rimando in bozza",

  // Registro di audit: etichette delle azioni, Portale. Una frase breve al participio, per chi non è tecnico.
  // Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
  // il test internal/platform/audit/labels_test.go fallisce se ne manca una.
  "settings.audit.action.portal.entry.create": "Voce del portale creata",
  "settings.audit.action.portal.edit": "Richiesta modificata dal portale",
  "settings.audit.action.portal.entry.update": "Voce del portale modificata",
  "settings.audit.action.portal.entry.publish": "Voce del portale pubblicata",
  "settings.audit.action.portal.entry.discard": "Bozza della voce del portale scartata",
  "settings.audit.action.portal.entry.reorder": "Ordine delle voci del portale cambiato",
  "settings.audit.action.portal.settings.update": "Impostazioni del portale modificate",
  "settings.audit.action.portal.submit": "Richiesta inviata dal portale",
  "settings.audit.action.portal.support": "Richiesta di aiuto dal portale",
  "settings.audit.action.report.settings.update": "Impostazioni dei rapporti modificate",

  // Registro di audit: etichette delle azioni, Requisiti. Una frase breve al participio, per chi non è tecnico.
  // Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
  // il test internal/platform/audit/labels_test.go fallisce se ne manca una.
  "settings.audit.action.requirement.create": "Requisito creato",
  "settings.audit.action.requirement.update": "Requisito modificato",
  "settings.audit.action.requirement.baseline": "Base di riferimento del requisito fissata",
  "settings.audit.action.requirement.ready": "Requisito dichiarato pronto",
  "settings.audit.action.requirement.verify": "Requisito verificato",
  "settings.audit.action.requirement_catalog.draft": "Bozza del catalogo dei requisiti salvata",
  "settings.audit.action.requirement_catalog.discard": "Bozza del catalogo dei requisiti scartata",
  "settings.audit.action.requirement_catalog.publish": "Catalogo dei requisiti pubblicato",
  "settings.audit.action.requirement_config.import": "Configurazione dei requisiti importata",
  "settings.audit.action.requirement_settings.update": "Impostazioni dei requisiti modificate",
  "settings.audit.action.exception.create": "Deroga richiesta",
  "settings.audit.action.exception.update": "Deroga modificata",
  "settings.audit.action.exception_policy.update": "Politica delle deroghe modificata",

  // Registro di audit: «Non mi serve più» e «Proponi al comitato».
  "settings.audit.action.demand.close_ask": "Chiusura della richiesta chiesta dal richiedente",
  "settings.audit.action.demand.nudge": "Sollecito di chi segue la richiesta, mandato dal richiedente",
  "settings.audit.action.demand.close_answer": "Richiesta di chiusura decisa",
  "settings.audit.action.governance.proposal.create": "Richiesta proposta a un organo",
  "settings.audit.action.governance.proposal.add": "Proposta messa all'ordine del giorno",
  "settings.audit.action.governance.proposal.decline": "Proposta all'organo non accolta",
  "settings.audit.action.governance.proposal.withdraw": "Proposta all'organo ritirata",

  // Registro di audit: triage delle vulnerabilità (dichiarazioni VEX, internal/modules/devsecops/vulns/vulnvex.go).
  "settings.audit.action.devsecops.vex_create": "Triage di una vulnerabilità dichiarato",
  "settings.audit.action.devsecops.vex_revoke": "Triage di una vulnerabilità ritirato",

  // Registro di audit: etichette delle azioni, Valutazioni e questionari. Una frase breve al participio, per chi non è tecnico.
  // Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
  // il test internal/platform/audit/labels_test.go fallisce se ne manca una.
  "settings.audit.action.review.open": "Valutazione aperta",
  "settings.audit.action.review.decide": "Valutazione decisa",
  "settings.audit.action.review.not_needed": "Valutazione non più necessaria (cambio di variante)",
  "settings.audit.action.review_config.import": "Configurazione delle valutazioni importata",
  "settings.audit.action.review_team.create": "Team valutatore creato",
  "settings.audit.action.review_team.update": "Team valutatore modificato",
  "settings.audit.action.review_type.create": "Tipo di valutazione creato",
  "settings.audit.action.advice_area.update": "Chi dà un parere modificato",
  "settings.audit.action.review_type.update": "Tipo di valutazione modificato",
  "settings.audit.action.questionnaire.draft": "Bozza del questionario salvata",
  "settings.audit.action.questionnaire.discard": "Bozza del questionario scartata",
  "settings.audit.action.questionnaire.publish": "Questionario pubblicato",
  "settings.audit.action.scorecard.draft": "Bozza della scheda di valutazione salvata",
  "settings.audit.action.scorecard.discard": "Bozza della scheda di valutazione scartata",
  "settings.audit.action.scorecard.publish": "Scheda di valutazione pubblicata",
  "settings.audit.action.scorecard.score": "Punteggio assegnato",
  "settings.audit.action.demand.cited_app_link": "Applicazione citata collegata al catalogo",
  "settings.audit.action.demand.cited_app_drop": "Applicazione citata tolta dalla richiesta",
  "settings.audit.action.demand.question_ask": "Domanda aperta aggiunta alla richiesta",
  "settings.audit.action.demand.question_change": "Domanda aperta cambiata",
  "settings.audit.action.demand.question_answer": "Risposta a una domanda aperta",
  "settings.audit.action.demand.question_drop": "Domanda aperta tolta",
  "settings.audit.action.demand.estimate_verify": "Stima della richiesta verificata",
  "settings.audit.action.demand.estimate_unverify": "Verifica della stima tolta",
  "settings.audit.action.demand.estimate_propose": "Proposta un'altra stima",
  "settings.audit.action.demand.estimate_accept": "Stima proposta usata",
  "settings.audit.action.demand.estimate_decline": "Stima proposta non usata",
  "settings.audit.action.demand.estimate_withdraw": "Proposta di stima ritirata",
} satisfies Source;
