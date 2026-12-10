import type { Translation } from "../types";
import type it from "../it/configurazione-registro-governance";

export default {
  "configurazione.audit.action.governance.body.create": "Governance body created",
  "configurazione.audit.action.governance.body.merge": "Two governance bodies merged",
  "configurazione.audit.action.governance.body.update": "Governance body changed",
  "configurazione.audit.action.governance.meeting.create": "Meeting created",
  "configurazione.audit.action.governance.meeting.update": "Meeting changed",
  "configurazione.audit.action.governance.meeting.status": "Meeting status changed",
  "configurazione.audit.action.governance.meeting.attendance": "Meeting attendance recorded",
  "configurazione.audit.action.governance.meeting.decision": "Meeting decision recorded",
  "configurazione.audit.action.governance.meeting.item_add": "Item added to the meeting",
  "configurazione.audit.action.governance.meeting.item_remove": "Item removed from the meeting",
  "configurazione.audit.action.governance.minutes.draft": "Minutes drafted",
  "configurazione.audit.action.governance.minutes.approve": "Minutes approved",
  "configurazione.audit.action.portfolio.minutes.generate": "Portfolio minutes generated",
  "configurazione.audit.action.portfolio.rank": "Portfolio ranking updated",
  "configurazione.audit.action.portfolio.scenario.save": "Portfolio scenario saved",
  "configurazione.audit.action.portfolio.scenario.delete": "Portfolio scenario deleted",
  "configurazione.audit.action.portfolio.settings": "Portfolio settings changed",
  "configurazione.audit.action.governance.meeting.compose": "Agenda composed by Regia",
  "configurazione.audit.action.change_model.create": "Standard change model created",
  "configurazione.audit.action.change_model.update": "Standard change model changed",
  "configurazione.audit.action.change_model.revoke_proposed": "Change model revocation proposed",
  "configurazione.audit.action.change_model.revoke_dismissed": "Change model revocation dismissed",
  "configurazione.audit.action.change_model.revoked": "Standard change model revoked",
} satisfies Translation<typeof it>;
