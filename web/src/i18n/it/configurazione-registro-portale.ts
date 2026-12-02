// Registro di audit: etichette delle azioni, Portale. Una frase breve al participio, per chi non è tecnico.
// Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
// il test internal/platform/audit/etichette_test.go fallisce se ne manca una.
import type { Source } from "../types";

export default {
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
} satisfies Source;
