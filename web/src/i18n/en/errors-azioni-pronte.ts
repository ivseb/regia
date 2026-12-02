import type { Translation } from "../types";
import type it from "../it/errors-azioni-pronte";

export default {
  "errors.validation.azione.draft_open": "The process has an unpublished draft: publish or discard it, then try again.",
  "errors.validation.azione.no_version": "The process has no published version yet.",
  "errors.validation.azione.template_draft_open": "The questionnaire has an unpublished draft: publish or discard it, then try again.",
  "errors.validation.azione.template_no_version": "The questionnaire has no published version yet.",
  "errors.validation.azione.domanda_scelte": "A multiple-choice question has 2 to 20 possible answers.",
  "errors.validation.azione.domanda_usata": "It cannot be removed: \"{label}\" depends on this question. Change that one first.",
  "errors.validation.azione.domanda_ultima": "This is the last question of the questionnaire: a questionnaire needs at least one.",
  "errors.validation.azione.bozza_non_valida": "The draft cannot be published: fix the problems listed.",
  "errors.validation.azione.phase_unknown": "The phase \"{phase}\" does not exist in the process.",
  "errors.validation.azione.campo_nessun_passaggio": "No step enters the phase \"{phase}\": the check would have no effect. Choose another phase.",
  "errors.validation.azione.indietro_stessa": "The starting phase and the target phase are the same.",
  "errors.validation.azione.indietro_esiste": "The step from \"{from}\" to \"{to}\" already exists.",
  "errors.validation.azione.norma_gia": "The requirement is already marked as applicable to \"{app}\".",
} satisfies Translation<typeof it>;
