import type { Source } from "../types";

export default {
  // Errori delle regole dell'IdP, della coda «da collocare» e degli incarichi da regola.
  "errors.validation.idp_rule.scope": "Choose where the rule applies: on the primary unit or on the organization.",
  "errors.validation.idp_rule.role": "This role cannot be given by a rule with this scope.",
  "errors.validation.idp_rule.confirm_org": "A rule on the organization needs explicit confirmation.",
  "errors.validation.idp_rule.duplicate": "The rule already exists.",
  "errors.validation.idp_queue.value": "The department is not valid or already has a unit.",
  "errors.validation.idp_queue.unit": "The unit does not exist or cannot be used.",
  "errors.validation.assignment.idp_rule": "An IdP rule gives this assignment: it cannot be revoked by hand.",
} satisfies Source;
