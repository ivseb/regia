// Errori delle firme «tutti o uno», del gruppo come approvatore e del ruolo mancante sul documento (K1 e K9, 10/12/2026).
import type { Source } from "../types";

export default {
  "errors.validation.approval.already_signed": "Hai già firmato questo passo: mancano le firme delle altre persone.",
  "errors.validation.approval.group_gone": "Il gruppo che deve approvare non c'è più: cambia chi approva in «Chi approva».",
  "errors.validation.approval.group_empty": "Il gruppo «{group}» non ha membri attivi: aggiungili in «Persone e gruppi» o cambia chi approva in «Chi approva».",
  "errors.validation.approval.role_missing_control": "{type} {key}: manca «{role}». Sceglilo in «Altro → Documento controllato» prima di chiedere l'approvazione.",
  "errors.validation.approval.role_unassignable": "{type} {key}: il passo chiede «{role}», che su un documento non si assegna. Chi gestisce le approvazioni può cambiare il passo in «Chi approva», per esempio scegliendo un gruppo.",
  "errors.validation.chi_approva.group_unknown": "Soglia {rule}, passo {step}: il gruppo scelto non esiste.",
  "errors.validation.chi_approva.step_mode": "Soglia {rule}, passo {step}: scegli se devono firmare tutti o ne basta uno.",
} satisfies Source;
