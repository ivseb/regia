import type { Source } from "../types";

export default {
  // Registro di audit: unità principale dall'IdP, regole per gli incarichi, conferme dopo uno spostamento.
  "settings.audit.action.idp.member.place": "Unità principale cambiata dall'identità aziendale",
  "settings.audit.action.idp.rule.create": "Regola dell'IdP per gli incarichi creata",
  "settings.audit.action.idp.rule.delete": "Regola dell'IdP per gli incarichi tolta",
  "settings.audit.action.idp.rule.grant": "Incarico dato da una regola dell'IdP",
  "settings.audit.action.idp.rule.revoke": "Incarico da regola dell'IdP tolto",
  "settings.audit.action.idp.queue.locate": "Reparto dell'IdP collocato in un'unità",
  "settings.audit.action.assignment.confirm_pending": "Incarico in attesa di conferma dopo uno spostamento",
  "settings.audit.action.assignment.confirm": "Incarico confermato dopo uno spostamento",
  "settings.audit.action.assignment.lapse": "Incarico decaduto: nessuno l'ha confermato",
} satisfies Source;
