import type { Source } from "../types";

export default {
  // Registro di audit: unità principale dall'IdP, regole per gli incarichi, conferme dopo uno spostamento.
  "settings.audit.action.idp.member.place": "Primary unit changed by the corporate identity",
  "settings.audit.action.idp.rule.create": "IdP assignment rule created",
  "settings.audit.action.idp.rule.delete": "IdP assignment rule removed",
  "settings.audit.action.idp.rule.grant": "Assignment given by an IdP rule",
  "settings.audit.action.idp.rule.revoke": "Assignment from an IdP rule removed",
  "settings.audit.action.idp.queue.locate": "IdP department placed in a unit",
  "settings.audit.action.assignment.confirm_pending": "Assignment awaiting confirmation after a move",
  "settings.audit.action.assignment.confirm": "Assignment confirmed after a move",
  "settings.audit.action.assignment.lapse": "Assignment lapsed: nobody confirmed it",
} satisfies Source;
