// Etichette del registro di audit per gli indicatori e il semaforo di qualità (ondata 5, C15).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.report.indicator.create": "Indicatore creato",
  "configurazione.audit.action.report.indicator.update": "Indicatore modificato",
  "configurazione.audit.action.report.indicator.delete": "Indicatore eliminato",
  "configurazione.audit.action.report.indicator.starter": "Pacchetto di partenza degli indicatori aggiunto",
  "configurazione.audit.action.report.indicator.compute": "Indicatore ricalcolato",
  "configurazione.audit.action.report.indicator.quality": "Soglia del semaforo di qualità cambiata",
} satisfies Source;
