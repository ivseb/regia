// Messaggi di «Chi approva» (politiche di approvazione, configurazione delegata).
import type { Source } from "../types";

export default {
  "errors.validation.chi_approva.independent": "Per la verifica indipendente scegli un passo del piano con una firma tra persone, gruppi o incarichi.",
  "errors.approval.policy_changed": "Qualcun altro ha modificato chi approva mentre lavoravi: ricarica la pagina e rifai la modifica.",
  "errors.validation.chi_approva.rules_count": "Servono da 1 a {max} soglie.",
  "errors.validation.chi_approva.no_thresholds": "Qui non si usano soglie: un solo elenco di passi vale sempre.",
  "errors.validation.chi_approva.threshold_kind": "Soglia {rule}: qui le soglie si scrivono su un altro valore (l'importo oppure il livello di rischio).",
  "errors.validation.chi_approva.threshold_empty": "Soglia {rule}: nessun valore la fa scattare.",
  "errors.validation.chi_approva.no_steps": "Soglia {rule}: serve almeno un passo di approvazione.",
  "errors.validation.chi_approva.too_many_steps": "Soglia {rule}: al massimo {max} passi.",
  "errors.validation.chi_approva.step_empty": "Soglia {rule}, passo {step}: scegli da 1 a {max} persone, ruoli o organi.",
  "errors.validation.chi_approva.approver_choice": "Soglia {rule}, passo {step}: ogni approvatore è una persona, un ruolo o un organo.",
  "errors.validation.chi_approva.role_unknown": "Soglia {rule}, passo {step}: il ruolo «{role}» non esiste più.",
  "errors.validation.chi_approva.body_unknown": "Soglia {rule}, passo {step}: nessun organo attivo «{body}».",
  "errors.validation.chi_approva.member_unknown": "Soglia {rule}, passo {step}: la persona scelta non c'è o non è attiva.",
  "errors.validation.chi_approva.threshold_order": "La soglia {rule} non scatta mai: quelle prima coprono già i suoi valori. Mettile in ordine crescente.",
  "errors.validation.chi_approva.uncovered": "Alcuni valori restano senza soglia: l'ultima deve valere per tutto il resto («Oltre»).",
  "errors.validation.chi_approva.outcome_phase": "La fase «{phase}» non esiste nel processo.",
  "errors.validation.chi_approva.stage_not_creatable": "Questo iter di approvazione non si crea da qui ({stage}).",
} satisfies Source;
