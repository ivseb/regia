// Errori dei rilasci pianificati e degli elementi collegati a mano (verifica per compiti, tema
// «Rilasci»; internal/modules/devsecops/plans.go e certification.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.service_unknown": "Servizio sconosciuto: {service}.",
  "errors.validation.devsecops.change_other_request": "Il change {change} è già collegato a un'altra richiesta.",
  "errors.validation.devsecops.plan_duplicate": "C'è già un rilascio pianificato {version} in {environment}.",
  "errors.validation.devsecops.asset_release_duplicate": "{asset} ha già un rilascio con il change {change}: modifica quello.",
  "errors.validation.devsecops.asset_release_empty": "Scegli almeno un'applicazione che esce.",
  "errors.validation.devsecops.asset_version_required": "Indica la versione di {name}, oppure toglila dal rilascio.",
  "errors.validation.devsecops.not_in_asset": "Non fa parte dell'asset: {name}.",
  "errors.validation.devsecops.plan_not_open": "Il rilascio non è più pianificato: è già arrivato dalla pipeline o è stato annullato.",
  "errors.validation.devsecops.window_order": "La finestra deve finire dopo il suo inizio.",
  "errors.validation.devsecops.item_already_linked": "{key} è già stato aggiunto a mano a questo rilascio.",
  "errors.validation.devsecops.cert_no_releases": "Il change {change} non ha ancora nessun rilascio, né dalla pipeline né pianificato: non c'è niente da certificare.",
  "errors.validation.devsecops.asset_release_out": "Una parte del rilascio è già uscita: il change non si cambia più.",
} satisfies Source;
