// Etichette nel registro delle attività (AuditLog.tsx) di separazione dei compiti e ricalcolo dei firmatari.
import type { Source } from "../types";

export default {
  "settings.audit.action.approval.step.recompute_signers": "Chi firma un passo ricalcolato",
  "settings.audit.action.approval.step.climbed": "Passo salito di livello perché lì nessuno poteva firmare",
  "settings.audit.action.role.separation_mode": "Regola sui ruoli incompatibili cambiata",
  "settings.audit.action.role.opener_may_sign": "Regola su chi apre una richiesta e la approva cambiata",
  "settings.audit.action.role.incompatibility": "Ruoli incompatibili aggiornati",
} satisfies Source;
