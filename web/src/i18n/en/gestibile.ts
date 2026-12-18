// What you can see you can also change: assets, campaigns and recipes, regulatory notices, problem links,
// evidence, audit engagements, incidents read from ServiceNow (C7-C21).
import type { Translation } from "../types";
import type it from "../it/gestibile";

export default {
  "gestibile.salva": "Save",
  "gestibile.modifica": "Edit",
  "gestibile.annulla": "Cancel",

  "gestibile.cmp.titolo": "Edit {code}",
  "gestibile.cmp.fatto": "Campaign {code} updated.",
  "gestibile.cmp.soggetto":
    "The CVE and the package cannot be changed: the list of services depends on them. If the subject is wrong, close the campaign and open another.",

  "gestibile.ricette.sezione": "Fix recipes",
  "gestibile.ricette.riga": "Recipes ({count})",
  "gestibile.ricette.titolo": "Edit {code}",
  "gestibile.ricette.fatto": "Recipe {code} updated.",
  "gestibile.ricette.tolta": "Recipe {code} removed.",
  "gestibile.ricette.usata": { one: "used by {count} campaign", other: "used by {count} campaigns" },
  "gestibile.ricette.libera": "not used",
  "gestibile.ricette.usata_modifica": {
    one: "{count} campaign uses it: it will see the corrected recipe.",
    other: "{count} campaigns use it: they will see the corrected recipe.",
  },
  "gestibile.ricette.togli": "Remove",
  "gestibile.ricette.togli_titolo": "Remove recipe {code} ({pkg})?",
  "gestibile.ricette.togli_usata": {
    one: "{count} campaign uses it: it stays open, but without a recipe.",
    other: "{count} campaigns use it: they stay open, but without a recipe.",
  },
  "gestibile.ricette.togli_libera": "No campaign uses it. It cannot be put back: if needed, write it again.",
  "gestibile.ricette.togli_si": "Yes, remove the recipe",
  "gestibile.ricette.togli_no": "No, keep it",

  "gestibile.notifica.correggi": "Correct the submission",
  "gestibile.notifica.riapri": "Go back: the notice is due",
  "gestibile.notifica.correggi_titolo": "Correct the recorded submission?",
  "gestibile.notifica.riapri_titolo": "Put the notice back among those to do?",
  "gestibile.notifica.correggi_testo":
    "Change the date, reference or channel. The earlier submission stays written in the incident history, with the reason.",
  "gestibile.notifica.riapri_testo":
    'It is no longer "not due": it goes back to do and the deadline starts again. The earlier reason stays in the history.',
  "gestibile.notifica.motivo": "Why (required)",
  "gestibile.notifica.correggi_si": "Correct the submission",
  "gestibile.notifica.riapri_si": "Put back to do",
  "gestibile.notifica.no": "Leave as is",

  "gestibile.timeline.prova":
    "Events cannot be edited or removed: they are evidence. To correct one, add a new event that amends it.",
  "gestibile.timeline.prova_lettura": "Events cannot be edited or removed: they are evidence.",

  "gestibile.problema.collega": "Link existing work",
  "gestibile.problema.collega_testo":
    "Pick work that already exists: from now on it counts as coming from this problem.",
  "gestibile.problema.lavoro": "Work",
  "gestibile.problema.cerca": "Search by key or title",
  "gestibile.problema.collega_si": "Link",
  "gestibile.problema.togli": "Remove",
  "gestibile.problema.togli_titolo": "Remove the link with {work}?",
  "gestibile.problema.togli_testo":
    "The work is not deleted or closed: it stays where it is, but no longer counts as coming from this problem.",
  "gestibile.problema.togli_continuita": "The finding is left without work and another can be created.",
  "gestibile.problema.togli_si": "Yes, remove the link",
  "gestibile.problema.togli_no": "No, keep it",

  "gestibile.evidenza.modifica": "Correct the evidence",
  "gestibile.evidenza.scaduta_testo":
    "The evidence has expired: if you correct it, it goes back to draft and must be validated again by another person.",
  "gestibile.evidenza.valida_dal": "Valid from",
  "gestibile.evidenza.salva_bozza": "Save and put back in draft",
  "gestibile.evidenza.bloccata":
    "The evidence is already approved and signed: it cannot be edited, or the signature would no longer hold.",
  "gestibile.evidenza.bloccata_rimedio":
    "The evidence is already approved and signed, so it cannot be edited (the signature would no longer hold). To change it, revoke it and upload the right one.",

  "gestibile.audit.modifica": "Edit the engagement",
  "gestibile.audit.chiuso":
    "The engagement is closed and cannot be reopened: the conclusions stay as they were. To go on, open a new engagement on the same scope.",
  "gestibile.audit.controlli_aiuto":
    "A control with samples, reviews, requests or findings already recorded cannot be removed.",
  "gestibile.audit.cambia_controlli": "Change the controls ({count})",

  "gestibile.sn.collega": "Link to an existing incident",
  "gestibile.sn.collega_testo": "If the incident is already in Regia, link it instead of creating another.",
  "gestibile.sn.cerca": "Search by key or title",
  "gestibile.sn.collega_si": "Link",
  "gestibile.sn.non_rilevanti": "Not relevant ({count})",
  "gestibile.sn.rimetti": "Put back on hold",
} satisfies Translation<typeof it>;
