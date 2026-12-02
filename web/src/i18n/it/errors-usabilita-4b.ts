// Messaggi della quarta ondata di usabilità (4B): rischi segnalati, passaggio di consegne,
// eliminazione degli elementi e archiviazione dei team.
import type { Source } from "../types";

export default {
  "errors.validation.risk.report_fields": "Chi segnala un rischio indica titolo, descrizione, categoria, valutazione inerente e cosa è esposto: titolare, residuo e trattamento li decide il risk manager.",
  "errors.validation.risk.report_controls": "I controlli che mitigano il rischio li collega il risk manager.",
  "errors.validation.handover.to": "Scegli un'altra persona attiva a cui passare le consegne.",
  "errors.validation.element.delete_type": "{type} non si elimina da qui: chiudilo con il suo processo.",
  "errors.validation.element.delete_history": "{key} ha una storia: non si elimina, chiudilo con il suo processo.",
  "errors.validation.team.archive_apps": { one: "Il team possiede {count} applicazione: passala prima a un altro team.", other: "Il team possiede {count} applicazioni: passale prima a un altro team." },
} satisfies Source;
