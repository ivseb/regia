// Registro di audit: etichette delle azioni, Requisiti. Una frase breve al participio, per chi non è tecnico.
// Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
// il test internal/platform/audit/etichette_test.go fallisce se ne manca una.
import type { Source } from "../types";

export default {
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
} satisfies Source;
