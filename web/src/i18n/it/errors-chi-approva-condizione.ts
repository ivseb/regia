// Errori di «Chi approva» per la condizione libera di una regola (C13).
import type { Source } from "../types";

export default {
  "errors.validation.chi_approva.if_invalid": "La regola {rule} ha una condizione che non si capisce: {error}",
  "errors.validation.chi_approva.if_order": "La regola {rule} non scatta mai: una regola prima, senza condizione, vale già per tutti i casi. Mettila per ultima.",
  "errors.validation.chi_approva.if_uncovered": "L'ultima regola deve valere per tutto il resto: toglile la condizione.",
} satisfies Source;
