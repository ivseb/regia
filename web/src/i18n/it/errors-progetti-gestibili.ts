// Errori delle schede dei progetti gestibili: richiesta tolta, deliverable modificato, epic collegata, autore del documento.
import type { Source } from "../types";

export default {
  "errors.validation.projects.request_origin_started": "La richiesta {request} ha dato origine al progetto e {count} work package nati dai suoi impatti sono già avviati: non si toglie.",
  "errors.validation.projects.item_has_proofs": "Ci sono SAL o deliverable già consegnati: non si elimina, si annulla dalla testata.",
  "errors.validation.projects.deliverable_edit_status": "Si modifica solo un deliverable ancora da consegnare.",
  "errors.validation.work.epic_already_here": "L'epic {epic} è già di questo work package.",
  "errors.validation.work.epic_other_wp": "L'epic {epic} è già del work package {work_package}: si stacca da lì prima.",
  "errors.validation.work.epic_has_parent": "L'epic {epic} dipende già da {parent}.",
  "errors.validation.work.epic_detach_impact": "L'epic {epic} nasce dall'impatto della richiesta: non si stacca.",
  "errors.validation.work.epic_confidential": "Un elemento riservato non si collega: chiedi all'amministratore.",
  "errors.validation.pianodoc.author_one": "Scegli una persona oppure un gruppo.",
  "errors.validation.pianodoc.author_status": "L'autore si cambia finché il documento non è approvato.",
  "errors.validation.pianodoc.author_inactive": "Questa persona non è attiva: scegline un'altra.",
  "errors.validation.pianodoc.author_group": "Il gruppo indicato non esiste.",
} satisfies Source;
