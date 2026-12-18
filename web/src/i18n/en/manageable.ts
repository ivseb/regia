// Traduzione inglese di it/manageable.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/manageable";

export default {
  "manageable.salva": "Save",
  "manageable.modifica": "Edit",
  "manageable.annulla": "Cancel",

  "manageable.cmp.titolo": "Edit {code}",
  "manageable.cmp.fatto": "Campaign {code} updated.",
  "manageable.cmp.soggetto":
    "The CVE and the package cannot be changed: the list of services depends on them. If the subject is wrong, close the campaign and open another.",

  "manageable.ricette.sezione": "Fix recipes",
  "manageable.ricette.riga": "Recipes ({count})",
  "manageable.ricette.titolo": "Edit {code}",
  "manageable.ricette.fatto": "Recipe {code} updated.",
  "manageable.ricette.tolta": "Recipe {code} removed.",
  "manageable.ricette.usata": { one: "used by {count} campaign", other: "used by {count} campaigns" },
  "manageable.ricette.libera": "not used",
  "manageable.ricette.usata_modifica": {
    one: "{count} campaign uses it: it will see the corrected recipe.",
    other: "{count} campaigns use it: they will see the corrected recipe.",
  },
  "manageable.ricette.togli": "Remove",
  "manageable.ricette.togli_titolo": "Remove recipe {code} ({pkg})?",
  "manageable.ricette.togli_usata": {
    one: "{count} campaign uses it: it stays open, but without a recipe.",
    other: "{count} campaigns use it: they stay open, but without a recipe.",
  },
  "manageable.ricette.togli_libera": "No campaign uses it. It cannot be put back: if needed, write it again.",
  "manageable.ricette.togli_si": "Yes, remove the recipe",
  "manageable.ricette.togli_no": "No, keep it",

  "manageable.notifica.correggi": "Correct the submission",
  "manageable.notifica.riapri": "Go back: the notice is due",
  "manageable.notifica.correggi_titolo": "Correct the recorded submission?",
  "manageable.notifica.riapri_titolo": "Put the notice back among those to do?",
  "manageable.notifica.correggi_testo":
    "Change the date, reference or channel. The earlier submission stays written in the incident history, with the reason.",
  "manageable.notifica.riapri_testo":
    'It is no longer "not due": it goes back to do and the deadline starts again. The earlier reason stays in the history.',
  "manageable.notifica.motivo": "Why (required)",
  "manageable.notifica.correggi_si": "Correct the submission",
  "manageable.notifica.riapri_si": "Put back to do",
  "manageable.notifica.no": "Leave as is",

  "manageable.timeline.prova":
    "Events cannot be edited or removed: they are evidence. To correct one, add a new event that amends it.",
  "manageable.timeline.prova_lettura": "Events cannot be edited or removed: they are evidence.",

  "manageable.problema.collega": "Link existing work",
  "manageable.problema.collega_testo":
    "Pick work that already exists: from now on it counts as coming from this problem.",
  "manageable.problema.lavoro": "Work",
  "manageable.problema.cerca": "Search by key or title",
  "manageable.problema.collega_si": "Link",
  "manageable.problema.togli": "Remove",
  "manageable.problema.togli_titolo": "Remove the link with {work}?",
  "manageable.problema.togli_testo":
    "The work is not deleted or closed: it stays where it is, but no longer counts as coming from this problem.",
  "manageable.problema.togli_continuita": "The finding is left without work and another can be created.",
  "manageable.problema.togli_si": "Yes, remove the link",
  "manageable.problema.togli_no": "No, keep it",

  "manageable.evidenza.modifica": "Correct the evidence",
  "manageable.evidenza.scaduta_testo":
    "The evidence has expired: if you correct it, it goes back to draft and must be validated again by another person.",
  "manageable.evidenza.valida_dal": "Valid from",
  "manageable.evidenza.salva_bozza": "Save and put back in draft",
  "manageable.evidenza.bloccata":
    "The evidence is already approved and signed: it cannot be edited, or the signature would no longer hold.",
  "manageable.evidenza.bloccata_rimedio":
    "The evidence is already approved and signed, so it cannot be edited (the signature would no longer hold). To change it, revoke it and upload the right one.",

  "manageable.audit.modifica": "Edit the engagement",
  "manageable.audit.chiuso":
    "The engagement is closed and cannot be reopened: the conclusions stay as they were. To go on, open a new engagement on the same scope.",
  "manageable.audit.controlli_aiuto":
    "A control with samples, reviews, requests or findings already recorded cannot be removed.",
  "manageable.audit.cambia_controlli": "Change the controls ({count})",

  "manageable.sn.collega": "Link to an existing incident",
  "manageable.sn.collega_testo": "If the incident is already in Regia, link it instead of creating another.",
  "manageable.sn.cerca": "Search by key or title",
  "manageable.sn.collega_si": "Link",
  "manageable.sn.non_rilevanti": "Not relevant ({count})",
  "manageable.sn.rimetti": "Put back on hold",
} satisfies Translation<typeof it>;
