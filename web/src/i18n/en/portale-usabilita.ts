import type { Translation } from "../types";
import type it from "../it/portale-usabilita";

export default {
  "portale.fase.triage": "First review",
  "portale.fase.prioritizzazione": "In the ranking",

  "portale.esito.in": "{phase} in “{from}” on {when}.",
  "portale.esito.noFrom": "{phase} on {when}.",
  "portale.esito.reason": "Reason",
  "portale.esito.continues": "Continues in {key}",
  "portale.esito.continuesTitle": "Continues in {key}: {title}",
  "portale.esito.stoppedHere": "it stopped here",
  "portale.consegnato.title": "What was delivered",
  "portale.consegnato.project": "Project",
  "portale.consegnato.release": "Release",
  "portale.consegnato.releaseDate": "{version}, in production since {when}",
  "portale.consegnato.releaseNoDate": "{version}",
  "portale.consegnato.noRelease": "no production release recorded",

  "portale.nuova.stepOf": "Step {n} of {total}: {name}",
  "portale.nuova.driverExamples": "Examples for each reason",
  "portale.nuova.driverHint.strategic": "it serves a company goal, for example opening a new service or a new market.",
  "portale.nuova.driverHint.regulatory": "a law, a regulation or an authority asks for it, usually with a deadline.",
  "portale.nuova.driverHint.operational": "today the work stalls or is done by hand, and it is needed to keep working.",
  "portale.nuova.driverHint.efficiency": "doing the same work with less time or lower costs.",
  "portale.nuova.driverHint.risk": "it avoids an outage, a security problem or damage.",
  "portale.nuova.files.title": "Attachments",
  "portale.nuova.files.optional": "optional",
  "portale.nuova.files.hint":
    "Documents, diagrams or screenshots that help to understand the need. They stay in the draft and become attachments of the request when you send it (at most {max} files).",
  "portale.nuova.files.add": "Add a file",
  "portale.nuova.files.none": "No attachments.",
  "portale.nuova.files.remove": "Remove",
  "portale.nuova.files.removeNamed": "Remove the attachment {name}",
  "portale.nuova.files.uploading": "Uploading {name}…",
  "portale.nuova.files.full": "You have reached the maximum of {max} files.",
  "portale.nuova.optionalEmpty": "optional, not given",
  "portale.nuova.after.title": "After you send it",
  "portale.nuova.after.read":
    "The request goes to whoever follows it: they read it, check it is complete and write to you here if they need more.",
  "portale.nuova.after.follow": "You follow its status on the request page: you also get a notification at every step.",
  "portale.nuova.after.fix":
    "Until it is taken on you can correct it; afterwards you can tell whoever follows it what needs to be corrected.",

  "portale.notif.movedMany": { one: "{count} request moved to “{to}”", other: "{count} requests moved to “{to}”" },
  "portale.notif.last": "latest:",
  "portale.notif.firma": "<b>Waiting for your decision:</b> {key} “{title}”",
  "portale.home.showAll": "Show all ({count})",
  "portale.home.showFewer": "Show fewer",
  "portale.home.showClosed": "Show closed ({count})",
  "portale.home.hideClosed": "Hide closed",
  "portale.home.noneOpen": "No open requests.",

  // «Nudge» (C7).
  "portale.sollecita.button": "Nudge",
  "portale.sollecita.title": "Nudge whoever follows it",
  "portale.sollecita.what":
    "You send a notice to {who}: it reminds them you are waiting for an answer. You can do it once a day.",
  "portale.sollecita.message": "Message (optional)",
  "portale.sollecita.confirm": "Send the nudge",
  "portale.sollecita.done": "You nudged {when}: you can do it again tomorrow.",
  "portale.notif.nudge": "<b>{actor}</b> is waiting for an answer on <b>{key}</b>: “{quote}”",
  "portale.notif.nudgeNoNote": "<b>{actor}</b> is waiting for an answer on <b>{key}</b>.",
} satisfies Translation<typeof it>;
