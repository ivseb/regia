// Traduzione inglese di it/proposals.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/proposals";

export default {
  "proposals.resume_where_left.title": "“{label}” can go back to the right stage",
  "proposals.resume_where_left.body":
    "In the “{process}” process, “{label}” always goes back to “{to}”. With the update it goes back to the stage the work was in before it was suspended, and the same roles that can suspend can resume.",
  "proposals.confirm_start.title": "“{label}” can ask for confirmation",
  "proposals.confirm_start.body":
    "In the “{process}” process, “{label}” starts with one click. With the update it asks for confirmation and says what happens.",
  "proposals.withdraw_on_request.title": "Withdrawing a request already taken on",
  "proposals.withdraw_on_request.body":
    "In the “{process}” process, once the request is taken on the requester can no longer withdraw it. With the update there is “{label}”: whoever manages the demand withdraws it, with a reason.",
  "proposals.reopen_incident.title": "Reopening a closed incident",
  "proposals.reopen_incident.body":
    "In the “{process}” process a closed incident cannot be reopened. With the update there is “{label}”, with a reason: it goes back to “{to}”.",
  "proposals.cancel_in_progress.title": "Cancelling an incident already being handled",
  "proposals.cancel_in_progress.body":
    "In the “{process}” process, “{label}” is only available before the incident is taken on. With the update it can also be cancelled from “{phase}”, for example a false alarm found out late.",
  "proposals.reopen_sprint.title": "Reopening a closed sprint",
  "proposals.reopen_sprint.body":
    "In the “{process}” process a closed sprint cannot be reopened. With the update there is “{label}”, with a reason: the commitment taken at the start stays and unfinished items already moved stay where they are.",
  "proposals.cancel_active_sprint.title": "Cancelling a sprint started by mistake",
  "proposals.cancel_active_sprint.body":
    "In the “{process}” process, “{label}” is only available before the start. With the update it can also be cancelled from “{phase}”, with a reason: unfinished items go back to the backlog.",
  "proposals.restore_draft.title": "Restoring an obsolete document",
  "proposals.start_without_budget.title": "“{label}” without the budget notice for projects started from scratch",
  "proposals.start_without_budget.body":
    "In the “{process}” process, “{label}” warns “budget not approved” even on a project with no requests and no budget. With the update the notice stays only for those who have a budget that is not approved yet.",
  "proposals.restore_draft.body":
    "In the “{process}” process an obsolete document cannot go back. With the update there is “{label}”, with a reason: it goes back to “{to}” and can be reviewed and approved again.",
  "proposals.effect":
    "A new version of the process is published right away. Items in “{phase}” move to the new version; the others stay on theirs until you migrate them from the process.",
  "proposals.ready":
    "The current version of the process already has it: the items in “{phase}” only need to move to it.",
  "proposals.apply": "Update the process",
  "proposals.applyConfirm": "Publish a new version of the “{process}” process with “{label}”?",
  "proposals.move": "Move to the current version",
  "proposals.moveConfirm": "Move the items in “{phase}” to the current version?",
  "proposals.ask": "To apply it, ask whoever manages processes.",
  "proposals.askOwner": "To apply it, ask {who}, who is in charge of the process.",
  "proposals.done": {
    one: "Done: “{label}” is in version {version} of the “{process}” process; one item in this stage already uses it.",
    other:
      "Done: “{label}” is in version {version} of the “{process}” process; {count} items in this stage already use it.",
  },
} satisfies Translation<typeof it>;
