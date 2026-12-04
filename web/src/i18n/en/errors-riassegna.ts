import type { Translation } from "../types";
import type it from "../it/errors-riassegna";

export default {
  "errors.validation.approval.reassign_reason": "Write why you are reassigning the step: it stays in the request history.",
  "errors.validation.approval.reassign_closed": "The step has already been decided or the request is closed: it cannot be reassigned.",
  "errors.validation.approval.reassign_member": "Choose an active person in the organization (not a portal-only user).",
  "errors.validation.approval.reassign_requester": "Whoever asked for the approval cannot decide it: choose someone else.",
  "errors.validation.approval.reassign_same": "The step already belongs to this person.",
  "errors.validation.approval.reassign_excluded": "This person asked for the approval or already decided another step of it: choose someone else.",
  "errors.validation.approval.admin_reason": "Write why you decide as administrator: it stays in the request history and is read by whoever would have decided.",
} satisfies Translation<typeof it>;
