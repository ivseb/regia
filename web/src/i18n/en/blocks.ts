// Traduzione inglese di it/blocks.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/blocks";

export default {
  "blocks.motivo": "Locked: {key} is in “{phase}” and this item can be changed up to “{until}”.",
  "blocks.carryOver": "Correct the stage back to “{until}”…",
  "blocks.chiedi": "To change it, ask whoever manages {key} to take it back to “{until}” with “Correct the stage”.",
  "blocks.richiedente":
    "The request has been submitted: you can edit it again only if it is sent back to you in “{until}”.",
  "blocks.requesterError": "The request has already been submitted.",
  "blocks.errore": "“{field}” can no longer be changed at this stage.",
  "blocks.dopo": "After the correction {key} goes through the later stages again, approval included.",
  "blocks.serve.errore": "“{field}” cannot be cleared.",
  "blocks.serve.motivo":
    "{key} is in “{phase}” and this value is needed from “{since}” onwards (check “{gate}”): you can change it, not remove it.",
  "blocks.serve.sempre": "{key} needs this value from “{since}” (check “{gate}”): you can change it, not remove it.",
  "blocks.serve.breve": "Needed from “{since}” onwards: it can be changed, not cleared.",
  "blocks.serve.breveCampo": "“{field}” is needed from “{since}” onwards: it can be changed, not cleared.",
  "blocks.serve.officeField":
    "“{field}” is needed from “{since}” onwards: clearing it is an administrator override and stays in the history.",
  "blocks.serve.ufficio":
    "Needed from “{since}” onwards: clearing it is an administrator override and stays in the history.",
  "blocks.serve.carryOver": "To remove it, correct the stage back to “{until}”…",
  "blocks.serve.chiedi":
    "To remove it, ask whoever manages {key} to take it back to “{until}” with “Correct the stage”.",
  "blocks.proposta.title": "Recommended locks for “{type}”",
  "blocks.proposta.intro":
    "The starter process locks some data after certain stages: whoever needs to change it takes the item back with “Correct the stage”, and the item goes through approval again. These locks are not yet in force in your organization.",
  "blocks.proposta.item": "{name}: editable up to “{until}”",
  "blocks.proposta.richiedente":
    "Whoever opened the request can edit it up to “{until}”, and again when it is sent back to them",
  "blocks.proposta.accept": "Put the locks in force",
  "blocks.proposta.dismiss": "Dismiss the proposal",
  "blocks.config.title": "Editable up to · {type}",
  "blocks.config.intro":
    "After the chosen stage the field is read-only, with a padlock and the reason. To change it, take the item back with “Correct the stage”. Only the organization administrator can still change it, as administrator: it stays in the history.",
  "blocks.config.field": "Field",
  "blocks.config.until": "Editable",
  "blocks.config.always": "Always",
  "blocks.config.untilPhase": "up to “{phase}”",
  "blocks.config.kindField": "Custom field",
  "blocks.config.kindData": "Module data",
  "blocks.config.default": "recommended: up to “{phase}”",
  "blocks.config.richiedente": "Changes by whoever opened it",
  "blocks.config.saved": "Saved",
  "blocks.assoc.label": "Editable up to",
  "blocks.assoc.suffix": " · editable up to “{stage}”",
  "blocks.baseline":
    "Baseline {number} dates and estimates cannot be changed by hand: changing them takes a change request, which once approved becomes the next baseline.",
} satisfies Translation<typeof it>;
