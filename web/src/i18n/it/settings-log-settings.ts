import type { Source } from "../types";

export default {
  // Registro di audit: l'ordine di priorità delle aree toccate (internal/modules/architecture/impacts_order.go).
  "settings.audit.action.impact.reorder": "Aree toccate messe in ordine di priorità",

  // Registro di audit: aree (filtro del registro) e riquadro «Ultime modifiche qui» delle pagine di configurazione.
  // Le aree sono quelle di internal/platform/audit/area.go.
  "settings.audit.areaLabel": "Area",
  "settings.audit.areaAll": "Tutte le aree",
  "settings.audit.area.processes": "Processi",
  "settings.audit.area.reviews": "Valutazioni e questionari",
  "settings.audit.area.requirements": "Requisiti",
  "settings.audit.area.devsecops": "DevSecOps",
  "settings.audit.area.approvals": "Chi approva",
  "settings.audit.area.portal": "Catalogo del portale",
  "settings.audit.area.governance": "Organi di governance",
  "settings.audit.area.risks": "Rischi",
  "settings.audit.area.grc": "Conformità, privacy e continuità",
  "settings.audit.area.finance": "Finanza",
  "settings.audit.area.people": "Persone e accessi",
  "settings.audit.area.security": "Sicurezza dell'organizzazione",
  "settings.audit.area.architecture": "Architetture",
  "settings.audit.area.knowledge": "Conoscenza",
  "settings.audit.area.projects": "Progetti e portafoglio",
  "settings.audit.area.testing": "Test",
  "settings.audit.area.ai": "Intelligenza artificiale",
  "settings.audit.area.organization": "Organizzazione, campi e importazioni",
  "settings.audit.area.calendars": "Calendari aziendali",
  "settings.audit.area.contents": "Elementi, commenti e ore",
  "settings.recenti.title": "Ultime modifiche qui",
  "settings.recenti.empty": "Nessuna modifica registrata finora.",
  "settings.recenti.system": "Sistema",
  "settings.recenti.by": "{name}",
  "settings.recenti.details": "dettagli",
  "settings.recenti.hideDetails": "Nascondi i dettagli",
  "settings.recenti.all": "Vedi tutto nel registro",
  "settings.recenti.error": "Non riesco a leggere le ultime modifiche.",

  // Etichette nel registro delle attività (AuditLog.tsx, «Ultime modifiche qui») degli avvisi dell'organizzazione.
  "settings.audit.action.notification_rule.create": "Regola di avviso creata",
  "settings.audit.action.notification_rule.update": "Regola di avviso modificata",
  "settings.audit.action.notification_rule.delete": "Regola di avviso cancellata",
} satisfies Source;
