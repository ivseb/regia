// Starter process update proposals (web/src/pages/ProcessProposals.tsx, engine/proposals.go).
import type { Translation } from "../types";
import type it from "../it/proposte";

export default {
  "proposte.riprendi_da_dove_era.title": "“{label}” can go back to the right stage",
  "proposte.riprendi_da_dove_era.body":
    "In the “{process}” process, “{label}” always goes back to “{to}”. With the update it goes back to the stage the work was in before it was suspended, and the same roles that can suspend can resume.",
  "proposte.conferma_avvio.title": "“{label}” can ask for confirmation",
  "proposte.conferma_avvio.body":
    "In the “{process}” process, “{label}” starts with one click. With the update it asks for confirmation and says what happens.",
  "proposte.ritiro_su_richiesta.title": "Withdrawing a request already taken on",
  "proposte.ritiro_su_richiesta.body":
    "In the “{process}” process, once the request is taken on the requester can no longer withdraw it. With the update there is “{label}”: whoever manages the demand withdraws it, with a reason.",
  "proposte.riapri_incidente.title": "Reopening a closed incident",
  "proposte.riapri_incidente.body":
    "In the “{process}” process a closed incident cannot be reopened. With the update there is “{label}”, with a reason: it goes back to “{to}”.",
  "proposte.annulla_in_gestione.title": "Cancelling an incident already being handled",
  "proposte.annulla_in_gestione.body":
    "In the “{process}” process, “{label}” is only available before the incident is taken on. With the update it can also be cancelled from “{phase}”, for example a false alarm found out late.",
  "proposte.riapri_sprint.title": "Reopening a closed sprint",
  "proposte.riapri_sprint.body":
    "In the “{process}” process a closed sprint cannot be reopened. With the update there is “{label}”, with a reason: the commitment taken at the start stays and unfinished items already moved stay where they are.",
  "proposte.annulla_sprint_attivo.title": "Cancelling a sprint started by mistake",
  "proposte.annulla_sprint_attivo.body":
    "In the “{process}” process, “{label}” is only available before the start. With the update it can also be cancelled from “{phase}”, with a reason: unfinished items go back to the backlog.",
  "proposte.ripristina_bozza.title": "Restoring an obsolete document",
  "proposte.avvio_senza_budget.title": "“{label}” without the budget notice for projects started from scratch",
  "proposte.avvio_senza_budget.body":
    "In the “{process}” process, “{label}” warns “budget not approved” even on a project with no requests and no budget. With the update the notice stays only for those who have a budget that is not approved yet.",
  "proposte.ripristina_bozza.body":
    "In the “{process}” process an obsolete document cannot go back. With the update there is “{label}”, with a reason: it goes back to “{to}” and can be reviewed and approved again.",
  "proposte.effect":
    "A new version of the process is published right away. Items in “{phase}” move to the new version; the others stay on theirs until you migrate them from the process.",
  "proposte.ready":
    "The current version of the process already has it: the items in “{phase}” only need to move to it.",
  "proposte.apply": "Update the process",
  "proposte.applyConfirm": "Publish a new version of the “{process}” process with “{label}”?",
  "proposte.move": "Move to the current version",
  "proposte.moveConfirm": "Move the items in “{phase}” to the current version?",
  "proposte.ask": "To apply it, ask whoever manages processes.",
  "proposte.askOwner": "To apply it, ask {who}, who is in charge of the process.",
  "proposte.done": {
    one: "Done: “{label}” is in version {version} of the “{process}” process; one item in this stage already uses it.",
    other:
      "Done: “{label}” is in version {version} of the “{process}” process; {count} items in this stage already use it.",
  },
} satisfies Translation<typeof it>;
