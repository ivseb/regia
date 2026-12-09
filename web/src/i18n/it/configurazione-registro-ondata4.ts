// Registro di audit, ondata 4: accettazione firmata, classi di deroga, rinnovi e piani di rimedio, ratifica in seduta.
import type { Source } from "../types";

export default {
  "configurazione.audit.action.testing.acceptance.request": "Firma dell'accettazione chiesta",
  "configurazione.audit.action.testing.acceptance.signed": "Accettazione firmata",
  "configurazione.audit.action.testing.acceptance.rejected": "Accettazione rifiutata",
  "configurazione.audit.action.testing.acceptance.withdrawn": "Richiesta di accettazione ritirata",
  "configurazione.audit.action.testing.acceptance.decayed": "Accettazione decaduta per una nuova esecuzione",
  "configurazione.audit.action.waiver_class.create": "Classe di deroga creata",
  "configurazione.audit.action.waiver_class.update": "Classe di deroga modificata",
  "configurazione.audit.action.devsecops.vuln_exception_renewed": "Eccezione sulle vulnerabilità rinnovata",
  "configurazione.audit.action.devsecops.vuln_plan_step": "Tappa del piano di rimedio fatta",
  "configurazione.audit.action.governance.ratification.ratificata": "Decisione fuori seduta ratificata",
  "configurazione.audit.action.governance.ratification.non_ratificata": "Decisione fuori seduta non ratificata",
} satisfies Source;
