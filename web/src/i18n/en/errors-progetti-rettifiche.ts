// Project and supplier errors, third wave of usability fixes (G24, G25).
import type { Translation } from "../types";
import type it from "../it/errors-progetti-rettifiche";

export default {
  "errors.validation.projects.revoke_reason": "Explain why the acceptance must be revoked.",
  "errors.validation.projects.revoke_status": "Only an acceptance can be revoked: the progress claim or deliverable isn't accepted.",
  "errors.validation.projects.contact_email": "Invalid email address.",
  "errors.validation.projects.contact_suspended": "This person is suspended: ask an administrator to reactivate them.",
} satisfies Translation<typeof it>;
