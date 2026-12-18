// Traduzione inglese di it/portal-usability.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/portal-usability";

export default {
  "portal.fase.triage": "First review",
  "portal.fase.prioritizzazione": "In the ranking",

  "portal.esito.in": "{phase} in “{from}” on {when}.",
  "portal.esito.noFrom": "{phase} on {when}.",
  "portal.esito.reason": "Reason",
  "portal.esito.continues": "Continues in {key}",
  "portal.esito.continuesTitle": "Continues in {key}: {title}",
  "portal.esito.stoppedHere": "it stopped here",
  "portal.consegnato.title": "What was delivered",
  "portal.consegnato.project": "Project",
  "portal.consegnato.release": "Release",
  "portal.consegnato.releaseDate": "{version}, in production since {when}",
  "portal.consegnato.releaseNoDate": "{version}",
  "portal.consegnato.noRelease": "no production release recorded",

  "portal.nuova.stepOf": "Step {n} of {total}: {name}",
  "portal.nuova.driverExamples": "Examples for each reason",
  "portal.nuova.driverHint.strategic": "it serves a company goal, for example opening a new service or a new market.",
  "portal.nuova.driverHint.regulatory": "a law, a regulation or an authority asks for it, usually with a deadline.",
  "portal.nuova.driverHint.operational": "today the work stalls or is done by hand, and it is needed to keep working.",
  "portal.nuova.driverHint.efficiency": "doing the same work with less time or lower costs.",
  "portal.nuova.driverHint.risk": "it avoids an outage, a security problem or damage.",
  "portal.nuova.files.title": "Attachments",
  "portal.nuova.files.optional": "optional",
  "portal.nuova.files.hint":
    "Documents, diagrams or screenshots that help to understand the need. They stay in the draft and become attachments of the request when you send it (at most {max} files).",
  "portal.nuova.files.add": "Add a file",
  "portal.nuova.files.none": "No attachments.",
  "portal.nuova.files.remove": "Remove",
  "portal.nuova.files.removeNamed": "Remove the attachment {name}",
  "portal.nuova.files.uploading": "Uploading {name}…",
  "portal.nuova.files.full": "You have reached the maximum of {max} files.",
  "portal.nuova.optionalEmpty": "optional, not given",
  "portal.nuova.after.title": "After you send it",
  "portal.nuova.after.read":
    "The request goes to whoever follows it: they read it, check it is complete and write to you here if they need more.",
  "portal.nuova.after.follow": "You follow its status on the request page: you also get a notification at every step.",
  "portal.nuova.after.fix":
    "Until it is taken on you can correct it; afterwards you can tell whoever follows it what needs to be corrected.",

  "portal.notif.movedMany": { one: "{count} request moved to “{to}”", other: "{count} requests moved to “{to}”" },
  "portal.notif.last": "latest:",
  "portal.notif.firma": "<b>Waiting for your decision:</b> {key} “{title}”",
  "portal.home.showAll": "Show all ({count})",
  "portal.home.showFewer": "Show fewer",
  "portal.home.showClosed": "Show closed ({count})",
  "portal.home.hideClosed": "Hide closed",
  "portal.home.noneOpen": "No open requests.",

  "portal.sollecita.button": "Nudge",
  "portal.sollecita.title": "Nudge whoever follows it",
  "portal.sollecita.what":
    "You send a notice to {who}: it reminds them you are waiting for an answer. You can do it once a day.",
  "portal.sollecita.message": "Message (optional)",
  "portal.sollecita.confirm": "Send the nudge",
  "portal.sollecita.done": "You nudged {when}: you can do it again tomorrow.",
  "portal.notif.nudge": "<b>{actor}</b> is waiting for an answer on <b>{key}</b>: “{quote}”",
  "portal.notif.nudgeNoNote": "<b>{actor}</b> is waiting for an answer on <b>{key}</b>.",
} satisfies Translation<typeof it>;
