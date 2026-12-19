import type { Source } from "../types";

export default {
  // Errori delle regole dell'IdP, della coda «da collocare» e degli incarichi da regola.
  "errors.validation.idp_rule.scope": "Scegli dove vale la regola: sull'unità principale o sull'organizzazione.",
  "errors.validation.idp_rule.role": "Questo ruolo non si può dare per regola con questo ambito.",
  "errors.validation.idp_rule.confirm_org": "Una regola sull'organizzazione si conferma in modo esplicito.",
  "errors.validation.idp_rule.duplicate": "La regola c'è già.",
  "errors.validation.idp_queue.value": "Il reparto non è valido o ha già un'unità.",
  "errors.validation.idp_queue.unit": "L'unità non c'è o non si può usare.",
  "errors.validation.assignment.idp_rule": "Questo incarico lo dà una regola dell'IdP: non si revoca a mano.",
} satisfies Source;
