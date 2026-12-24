// Traduzione inglese di it/projects-amendments.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-amendments";

export default {
  "projects.amendments.decideWho": "The project's PM or PMO accepts or rejects.",
  "projects.amendments.revoke.open": "Revoke the acceptance",
  "projects.amendments.revoke.reason": "Why it must be revoked",
  "projects.amendments.revoke.confirm": "Confirm the revocation",
  "projects.amendments.revoke.keep": "Leave it as it is",
  "projects.amendments.revoke.done": "Acceptance revoked by {who} on {when}",
  "projects.amendments.revoke.claimHelp":
    "The progress claim goes back to rejected: it no longer counts for progress or amounts, and the supplier submits a new one with the right figures. The supplier contact is notified.",
  "projects.amendments.revoke.deliverableHelp":
    "The deliverable goes back to be delivered and the supplier delivers it again. The supplier contact is notified.",

  "projects.amendments.contact.noSupplier":
    "The contact is the supplier's person who submits progress claims and delivers deliverables. Choose the supplier above.",
  "projects.amendments.contact.invitedNote":
    "{name} has been invited and hasn't accepted yet: they will find the role on the work package when they sign in.",
  "projects.amendments.contact.invite": "Invite the supplier contact",
  "projects.amendments.contact.inviteHelp":
    "If the person isn't in Regia yet, invite them from here: they join with only the contact role on this work package and don't see the rest of the organization. Administrators are notified.",
  "projects.amendments.contact.name": "Full name",
  "projects.amendments.contact.email": "Email",
  "projects.amendments.contact.send": "Invite",
  "projects.amendments.contact.existing": "The person was already in Regia: they are now the supplier contact.",
  "projects.amendments.contact.emailed": "Invitation sent by email: the person is the supplier contact.",
  "projects.amendments.contact.notEmailed":
    "Invitation ready, but email isn't configured: administrators were notified and send the link from the person's page.",

  "projects.scadenza.title": "Deadline",
  "projects.scadenza.label": "Project deadline",
  "projects.scadenza.ofProject": "of the project",
  "projects.scadenza.from.regulatory": "regulatory deadline of the request",
  "projects.scadenza.from.desired": "desired date of the request",
  "projects.scadenza.none": "No deadline: the margin and the deadline signal can't be calculated",
  "projects.scadenza.save": "Save the deadline",
  "projects.scadenza.useRequest": "Use the request's",
  "projects.scadenza.clear": "Remove the deadline",
  "projects.scadenza.help":
    "When it must be finished by: it drives the margin and the “The forecast is past the deadline” signal.",
  "projects.scadenza.helpRequest": "The request's deadline applies now. If the project has its own, enter it here.",
  "projects.scadenza.newHelp":
    "When it must be finished by, even if the planned end is different. It drives the margin and the signal; you can change it later from the Overview.",
  "projects.scadenza.marker": "project deadline",
  "projects.overview.target.project": "Project deadline {date}",

  "projects.richieste.title": "Project requests",
  "projects.richieste.none": "No requests: the project was started from scratch.",
  "projects.richieste.additional": "The budget and impacts of this request are not in this project.",
  "projects.richieste.choose": "Choose an approved request…",
  "projects.richieste.attach": "Link a request",
  "projects.richieste.noCandidates": "No approved request without a project to link.",
  "projects.richieste.help":
    "Approved requests that don't have a project yet. Their impacts become work packages of this project.",

  "projects.coerenza.title": "Things that don't add up",
  "projects.coerenza.wp_started_project_planning": {
    one: "A work package is already “{state}” but the project is still in planning. Check the conditions for starting work.",
    other:
      "{count} work packages have already started but the project is still in planning. Check the conditions for starting work.",
  },
  "projects.coerenza.open_wps_project_closed": {
    one: "The project is closed or cancelled but a work package is still open: close or cancel it.",
    other: "The project is closed or cancelled but {count} work packages are still open: close or cancel them.",
  },
  "projects.coerenza.request_behind":
    "The project is in execution but request {key} is still “{state}”: move it to execution.",
  "projects.coerenza.request_open_project_closed":
    "The project is closed but request {key} is still “{state}”: close it.",
  "projects.coerenza.request_open_project_cancelled":
    "The project is cancelled but request {key} is still “{state}”: decide whether to withdraw it or link it to another project.",
  "projects.coerenza.request_closed_project_open": "Request {key} is already “{state}” but the project is still open.",
  "projects.coerenza.items_outside_dates": {
    one: "A plan item falls outside the project's dates: move the item or widen the dates.",
    other: "{count} plan items fall outside the project's dates: move the items or widen the dates.",
  },
  "projects.coerenza.deadline_after_regulatory":
    "The project deadline is after the request's regulatory deadline ({date}).",
} satisfies Translation<typeof it>;
