// Projects and suppliers, third wave of usability fixes: who decides on progress claims (G20),
// revoking an acceptance (G24), inviting the supplier contact (G25), project deadline (G27),
// consistency between project, work packages and request (G28), linking a request (F4).
import type { Translation } from "../types";
import type it from "../it/progetti-rettifiche";

export default {
  "progetti.rettifiche.decideWho": "The project's PM or PMO accepts or rejects.",
  "progetti.rettifiche.revoke.open": "Revoke the acceptance",
  "progetti.rettifiche.revoke.reason": "Why it must be revoked",
  "progetti.rettifiche.revoke.confirm": "Confirm the revocation",
  "progetti.rettifiche.revoke.keep": "Leave it as it is",
  "progetti.rettifiche.revoke.done": "Acceptance revoked by {who} on {when}",
  "progetti.rettifiche.revoke.claimHelp":
    "The progress claim goes back to rejected: it no longer counts for progress or amounts, and the supplier submits a new one with the right figures. The supplier contact is notified.",
  "progetti.rettifiche.revoke.deliverableHelp":
    "The deliverable goes back to be delivered and the supplier delivers it again. The supplier contact is notified.",

  "progetti.rettifiche.contact.noSupplier":
    "The contact is the supplier's person who submits progress claims and delivers deliverables. Choose the supplier above.",
  "progetti.rettifiche.contact.invitedNote":
    "{name} has been invited and hasn't accepted yet: they will find the role on the work package when they sign in.",
  "progetti.rettifiche.contact.invite": "Invite the supplier contact",
  "progetti.rettifiche.contact.inviteHelp":
    "If the person isn't in Regia yet, invite them from here: they join with only the contact role on this work package and don't see the rest of the organization. Administrators are notified.",
  "progetti.rettifiche.contact.name": "Full name",
  "progetti.rettifiche.contact.email": "Email",
  "progetti.rettifiche.contact.send": "Invite",
  "progetti.rettifiche.contact.existing": "The person was already in Regia: they are now the supplier contact.",
  "progetti.rettifiche.contact.emailed": "Invitation sent by email: the person is the supplier contact.",
  "progetti.rettifiche.contact.notEmailed":
    "Invitation ready, but email isn't configured: administrators were notified and send the link from the person's page.",

  "progetti.scadenza.title": "Deadline",
  "progetti.scadenza.label": "Project deadline",
  "progetti.scadenza.ofProject": "of the project",
  "progetti.scadenza.from.regulatory": "regulatory deadline of the request",
  "progetti.scadenza.from.desired": "desired date of the request",
  "progetti.scadenza.none": "No deadline: the margin and the deadline signal can't be calculated",
  "progetti.scadenza.save": "Save the deadline",
  "progetti.scadenza.useRequest": "Use the request's",
  "progetti.scadenza.clear": "Remove the deadline",
  "progetti.scadenza.help":
    "When it must be finished by: it drives the margin and the “The forecast is past the deadline” signal.",
  "progetti.scadenza.helpRequest": "The request's deadline applies now. If the project has its own, enter it here.",
  "progetti.scadenza.newHelp":
    "When it must be finished by, even if the planned end is different. It drives the margin and the signal; you can change it later from the Overview.",
  "progetti.scadenza.marker": "project deadline",
  "progetti.overview.target.project": "Project deadline {date}",

  "progetti.richieste.title": "Project requests",
  "progetti.richieste.none": "No requests: the project was started from scratch.",
  "progetti.richieste.choose": "Choose an approved request…",
  "progetti.richieste.attach": "Link a request",
  "progetti.richieste.noCandidates": "No approved request without a project to link.",
  "progetti.richieste.help":
    "Approved requests that don't have a project yet. Their impacts become work packages of this project.",

  "progetti.coerenza.title": "Things that don't add up",
  "progetti.coerenza.wp_started_project_planning": {
    one: "A work package is already “{state}” but the project is still in planning. Check the conditions for starting work.",
    other:
      "{count} work packages have already started but the project is still in planning. Check the conditions for starting work.",
  },
  "progetti.coerenza.open_wps_project_closed": {
    one: "The project is closed or cancelled but a work package is still open: close or cancel it.",
    other: "The project is closed or cancelled but {count} work packages are still open: close or cancel them.",
  },
  "progetti.coerenza.request_behind":
    "The project is in execution but request {key} is still “{state}”: move it to execution.",
  "progetti.coerenza.request_open_project_closed":
    "The project is closed but request {key} is still “{state}”: close it.",
  "progetti.coerenza.request_open_project_cancelled":
    "The project is cancelled but request {key} is still “{state}”: decide whether to withdraw it or link it to another project.",
  "progetti.coerenza.request_closed_project_open": "Request {key} is already “{state}” but the project is still open.",
  "progetti.coerenza.items_outside_dates": {
    one: "A plan item falls outside the project's dates: move the item or widen the dates.",
    other: "{count} plan items fall outside the project's dates: move the items or widen the dates.",
  },
  "progetti.coerenza.deadline_after_regulatory":
    "The project deadline is after the request's regulatory deadline ({date}).",
} satisfies Translation<typeof it>;
