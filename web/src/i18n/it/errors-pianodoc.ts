// Errori del piano documentale e dei modelli di piano (internal/modules/pianodoc, internal/modules/projects/modelli_piano.go).
import type { Source } from "../types";

export default {
  "errors.validation.pianodoc.format": "Il file non è un piano documentale di Regia.",
  "errors.validation.pianodoc.too_many": "Troppi documenti nel piano.",
  "errors.validation.pianodoc.space": "Lo spazio dei documenti non esiste.",
  "errors.validation.pianodoc.condition": "La condizione non è valida: scrivi «campo: valore».",
  "errors.validation.projects.template_when": "La condizione di una fase non è valida.",
  "errors.validation.pianodoc.role": "Il ruolo indicato non esiste tra i ruoli del progetto.",
  "errors.validation.pianodoc.group": "Il gruppo indicato non esiste.",
  "errors.validation.pianodoc.template": "Il modello di pagina indicato non esiste.",
  "errors.validation.pianodoc.key_format": "La chiave ha lettere minuscole, cifre e trattini bassi, iniziando con una lettera.",
  "errors.validation.pianodoc.complete_controlled": "Il documento ha un approvatore: lo chiude l'approvazione, non l'autore.",
  "errors.validation.pianodoc.complete_status": "Il documento non si può segnare completo in questo stato.",
  "errors.validation.pianodoc.complete_no_version": "Salva almeno una versione della pagina prima di segnarla completa.",
  "errors.validation.pianodoc.author_no_review": "Il documento non ha approvatori: non va in revisione, si segna completato.",
  "errors.validation.pianodoc.author_not_draft": "Il documento si manda in revisione dalla bozza.",
  "errors.validation.pianodoc.author_blocked": "Non si può ancora mandare in revisione: {reasons}.",
  "errors.validation.pianodoc.author_no_version": "Scrivi e salva almeno una versione del testo prima di mandarlo in revisione.",
  "errors.validation.projects.gate_docs_missing": "La fase «{phase}» ha ancora {count} documenti da completare: {documents}.",
  "errors.validation.projects.template_key": "La chiave del modello ha lettere minuscole, cifre e trattini bassi, iniziando con una lettera.",
  "errors.validation.projects.template_system": "I modelli di sistema non si cambiano.",
  "errors.validation.projects.deliverable_internal": "Questo è un documento interno del piano: si segue dalla sua pagina.",
  "errors.validation.pianodoc.remind_status": "Si sollecita solo un documento ancora da scrivere o da completare.",
  "errors.validation.pianodoc.remind_no_author": "Il documento non ha un autore da sollecitare: indicalo nelle persone del progetto.",
} satisfies Source;
