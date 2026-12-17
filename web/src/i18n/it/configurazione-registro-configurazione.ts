import type { Source } from "../types";

export default {
  // Registro di audit: l'ordine di priorità delle aree toccate (internal/modules/architecture/impacts_ordine.go).
  "configurazione.audit.action.impact.reorder": "Aree toccate messe in ordine di priorità",

  // Registro di audit: aree (filtro del registro) e riquadro «Ultime modifiche qui» delle pagine di configurazione.
  // Le aree sono quelle di internal/platform/audit/area.go.
  "configurazione.audit.areaLabel": "Area",
  "configurazione.audit.areaAll": "Tutte le aree",
  "configurazione.audit.area.processes": "Processi",
  "configurazione.audit.area.reviews": "Valutazioni e questionari",
  "configurazione.audit.area.requirements": "Requisiti",
  "configurazione.audit.area.devsecops": "DevSecOps",
  "configurazione.audit.area.approvals": "Chi approva",
  "configurazione.audit.area.portal": "Catalogo del portale",
  "configurazione.audit.area.governance": "Organi di governance",
  "configurazione.audit.area.risks": "Rischi",
  "configurazione.audit.area.grc": "Conformità, privacy e continuità",
  "configurazione.audit.area.finance": "Finanza",
  "configurazione.audit.area.people": "Persone e accessi",
  "configurazione.audit.area.security": "Sicurezza dell'organizzazione",
  "configurazione.audit.area.architecture": "Architetture",
  "configurazione.audit.area.knowledge": "Conoscenza",
  "configurazione.audit.area.projects": "Progetti e portafoglio",
  "configurazione.audit.area.testing": "Test",
  "configurazione.audit.area.ai": "Intelligenza artificiale",
  "configurazione.audit.area.organization": "Organizzazione, campi e importazioni",
  "configurazione.audit.area.calendars": "Calendari aziendali",
  "configurazione.audit.area.contents": "Elementi, commenti e ore",
  "configurazione.recenti.title": "Ultime modifiche qui",
  "configurazione.recenti.empty": "Nessuna modifica registrata finora.",
  "configurazione.recenti.system": "Sistema",
  "configurazione.recenti.by": "{name}",
  "configurazione.recenti.details": "dettagli",
  "configurazione.recenti.hideDetails": "Nascondi i dettagli",
  "configurazione.recenti.all": "Vedi tutto nel registro",
  "configurazione.recenti.error": "Non riesco a leggere le ultime modifiche.",

  // Etichette nel registro delle attività (AuditLog.tsx, «Ultime modifiche qui») degli avvisi dell'organizzazione.
  "configurazione.audit.action.notification_rule.create": "Regola di avviso creata",
  "configurazione.audit.action.notification_rule.update": "Regola di avviso modificata",
  "configurazione.audit.action.notification_rule.delete": "Regola di avviso cancellata",
} satisfies Source;
