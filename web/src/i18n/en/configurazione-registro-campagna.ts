import type { Translation } from "../types";
import type it from "../it/configurazione-registro-campagna";

export default {
  "configurazione.audit.action.demand.campaign.create": "Demand campaign created",
  "configurazione.audit.action.demand.campaign.update": "Demand campaign changed",
  "configurazione.audit.action.demand.campaign.open": "Demand campaign opened",
  "configurazione.audit.action.demand.campaign.close": "Demand campaign closed",
  "configurazione.audit.action.demand.campaign.invite": "Invitation to the demand campaign",
  "configurazione.audit.action.demand.campaign.deadline": "Demand campaign deadline",
  "configurazione.audit.action.demand.campaign.baseline": "Portfolio baseline taken",
} satisfies Translation<typeof it>;
