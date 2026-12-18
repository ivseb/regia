// Traduzione inglese di it/manageable.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/manageable";

export default {
  "manageable.salva": "Save",
  "manageable.modifica": "Edit",
  "manageable.annulla": "Cancel",

  "manageable.cmp.titolo": "Edit {code}",
  "manageable.cmp.fatto": "Campaign {code} updated.",
  "manageable.cmp.subject":
    "The CVE and the package cannot be changed: the list of services depends on them. If the subject is wrong, close the campaign and open another.",

  "manageable.ricette.sezione": "Fix recipes",
  "manageable.ricette.riga": "Recipes ({count})",
  "manageable.ricette.titolo": "Edit {code}",
  "manageable.ricette.fatto": "Recipe {code} updated.",
  "manageable.ricette.tolta": "Recipe {code} removed.",
  "manageable.ricette.used": { one: "used by {count} campaign", other: "used by {count} campaigns" },
  "manageable.ricette.free": "not used",
  "manageable.ricette.used_edit": {
    one: "{count} campaign uses it: it will see the corrected recipe.",
    other: "{count} campaigns use it: they will see the corrected recipe.",
  },
  "manageable.ricette.drop": "Remove",
  "manageable.ricette.drop_title": "Remove recipe {code} ({pkg})?",
  "manageable.ricette.drop_used": {
    one: "{count} campaign uses it: it stays open, but without a recipe.",
    other: "{count} campaigns use it: they stay open, but without a recipe.",
  },
  "manageable.ricette.drop_free": "No campaign uses it. It cannot be put back: if needed, write it again.",
  "manageable.ricette.drop_yes": "Yes, remove the recipe",
  "manageable.ricette.drop_no": "No, keep it",

  "manageable.notifica.fix": "Correct the submission",
  "manageable.notifica.riapri": "Go back: the notice is due",
  "manageable.notifica.fix_title": "Correct the recorded submission?",
  "manageable.notifica.reopen_title": "Put the notice back among those to do?",
  "manageable.notifica.fix_text":
    "Change the date, reference or channel. The earlier submission stays written in the incident history, with the reason.",
  "manageable.notifica.reopen_text":
    'It is no longer "not due": it goes back to do and the deadline starts again. The earlier reason stays in the history.',
  "manageable.notifica.motivo": "Why (required)",
  "manageable.notifica.fix_yes": "Correct the submission",
  "manageable.notifica.reopen_yes": "Put back to do",
  "manageable.notifica.no": "Leave as is",

  "manageable.timeline.prova":
    "Events cannot be edited or removed: they are evidence. To correct one, add a new event that amends it.",
  "manageable.timeline.test_read": "Events cannot be edited or removed: they are evidence.",

  "manageable.problema.collega": "Link existing work",
  "manageable.problema.link_text": "Pick work that already exists: from now on it counts as coming from this problem.",
  "manageable.problema.lavoro": "Work",
  "manageable.problema.cerca": "Search by key or title",
  "manageable.problema.link_yes": "Link",
  "manageable.problema.drop": "Remove",
  "manageable.problema.drop_title": "Remove the link with {work}?",
  "manageable.problema.drop_text":
    "The work is not deleted or closed: it stays where it is, but no longer counts as coming from this problem.",
  "manageable.problema.drop_continuity": "The finding is left without work and another can be created.",
  "manageable.problema.drop_yes": "Yes, remove the link",
  "manageable.problema.drop_no": "No, keep it",

  "manageable.evidenza.modifica": "Correct the evidence",
  "manageable.evidenza.overdue_text":
    "The evidence has expired: if you correct it, it goes back to draft and must be validated again by another person.",
  "manageable.evidenza.valid_from": "Valid from",
  "manageable.evidenza.save_draft": "Save and put back in draft",
  "manageable.evidenza.blocked":
    "The evidence is already approved and signed: it cannot be edited, or the signature would no longer hold.",
  "manageable.evidenza.blocked_remedy":
    "The evidence is already approved and signed, so it cannot be edited (the signature would no longer hold). To change it, revoke it and upload the right one.",

  "manageable.audit.modifica": "Edit the engagement",
  "manageable.audit.chiuso":
    "The engagement is closed and cannot be reopened: the conclusions stay as they were. To go on, open a new engagement on the same scope.",
  "manageable.audit.controls_help":
    "A control with samples, reviews, requests or findings already recorded cannot be removed.",
  "manageable.audit.change_controls": "Change the controls ({count})",

  "manageable.sn.collega": "Link to an existing incident",
  "manageable.sn.link_text": "If the incident is already in Regia, link it instead of creating another.",
  "manageable.sn.cerca": "Search by key or title",
  "manageable.sn.link_yes": "Link",
  "manageable.sn.not_relevant": "Not relevant ({count})",
  "manageable.sn.putBack": "Put back on hold",
} satisfies Translation<typeof it>;
