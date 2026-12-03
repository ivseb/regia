// Errori dei rilasci pianificati e degli elementi collegati a mano (verifica per compiti, tema
// «Rilasci»; internal/modules/devsecops/plans.go e certification.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.service_unknown": "Servizio sconosciuto: {service}.",
  "errors.validation.devsecops.change_other_request": "Il change {change} è già collegato a un'altra richiesta.",
  "errors.validation.devsecops.plan_duplicate": "C'è già un rilascio pianificato {version} in {environment}.",
  "errors.validation.devsecops.plan_not_open": "Il rilascio non è più pianificato: è già arrivato dalla pipeline o è stato annullato.",
  "errors.validation.devsecops.item_already_linked": "{key} è già stato aggiunto a mano a questo rilascio.",
  "errors.validation.devsecops.cert_no_releases": "Il change {change} non ha ancora nessun rilascio, né dalla pipeline né pianificato: non c'è niente da certificare.",
} satisfies Source;
