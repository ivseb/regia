// Registro di audit: campagna di demand per esercizio (internal/modules/demand/campaign*.go).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.demand.campaign.create": "Campagna di demand creata",
  "configurazione.audit.action.demand.campaign.update": "Campagna di demand modificata",
  "configurazione.audit.action.demand.campaign.open": "Campagna di demand aperta",
  "configurazione.audit.action.demand.campaign.close": "Campagna di demand chiusa",
  "configurazione.audit.action.demand.campaign.invite": "Invito alla campagna di demand",
  "configurazione.audit.action.demand.campaign.deadline": "Scadenza della campagna di demand",
  "configurazione.audit.action.demand.campaign.baseline": "Baseline del portafoglio scritta",
} satisfies Source;
