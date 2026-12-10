// Errors for “everyone or one” signatures, a group as approver and a missing role on a document (K1 and K9, 10 Dec 2026).
import type { Translation } from "../types";
import type it from "../it/errors-tuttiuno";

export default {
  "errors.validation.approval.already_signed": "You have already signed this step: the other people still have to sign.",
  "errors.validation.approval.group_gone": "The group that must approve no longer exists: change who approves in “Who approves”.",
  "errors.validation.approval.group_empty": "The group “{group}” has no active members: add some in “People and groups” or change who approves in “Who approves”.",
  "errors.validation.approval.role_missing_control": "{type} {key} has no “{role}”: choose it in “More → Controlled document” before asking for approval.",
  "errors.validation.approval.role_unassignable": "{type} {key}: the step asks for “{role}”, which can't be assigned on a document. Whoever manages approvals can change the step in “Who approves”, for example by picking a group.",
  "errors.validation.chi_approva.group_unknown": "Threshold {rule}, step {step}: the chosen group does not exist.",
  "errors.validation.chi_approva.step_mode": "Threshold {rule}, step {step}: choose whether everyone must sign or one is enough.",
} satisfies Translation<typeof it>;
