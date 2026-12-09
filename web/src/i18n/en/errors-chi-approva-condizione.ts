import type { Translation } from "../types";
import type it from "../it/errors-chi-approva-condizione";

export default {
  "errors.validation.chi_approva.if_invalid": "Rule {rule} has a condition that cannot be understood: {error}",
  "errors.validation.chi_approva.if_order": "Rule {rule} never applies: an earlier rule without a condition already covers every case. Put it last.",
  "errors.validation.chi_approva.if_uncovered": "The last rule must apply to everything else: remove its condition.",
} satisfies Translation<typeof it>;
