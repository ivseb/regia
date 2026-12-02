// Field locks by stage (internal/engine/fields_blocchi.go, pages/Blocchi.tsx).
import type { Translation } from "../types";
import type it from "../it/blocchi";

export default {
  "blocchi.motivo": "Locked: {key} is in “{phase}” and this item can be changed up to “{until}”.",
  "blocchi.riporta": "Correct the stage back to “{until}”…",
  "blocchi.chiedi": "To change it, ask whoever manages {key} to take it back to “{until}” with “Correct the stage”.",
  "blocchi.richiedente": "The request has been submitted: you can edit it again only if it is sent back to you in “{until}”.",
  "blocchi.erroreRichiedente": "The request has already been submitted.",
  "blocchi.errore": "“{field}” can no longer be changed at this stage.",
  "blocchi.dopo": "After the correction {key} goes through the later stages again, approval included.",
  "blocchi.datiBloccati": "Some data is locked at this stage: it shows a padlock.",
  "blocchi.proposta.title": "Recommended locks for “{type}”",
  "blocchi.proposta.intro":
    "The starter process locks some data after certain stages: whoever needs to change it takes the item back with “Correct the stage”, and the item goes through approval again. These locks are not yet in force in your organization.",
  "blocchi.proposta.item": "{name}: editable up to “{until}”",
  "blocchi.proposta.richiedente": "Whoever opened the request can edit it up to “{until}”, and again when it is sent back to them",
  "blocchi.proposta.accept": "Put the locks in force",
  "blocchi.proposta.dismiss": "Dismiss the proposal",
  "blocchi.config.title": "Editable up to · {type}",
  "blocchi.config.intro":
    "After the chosen stage the field is read-only, with a padlock and the reason. To change it, take the item back with “Correct the stage”: this applies to everyone, administrators included.",
  "blocchi.config.field": "Field",
  "blocchi.config.until": "Editable",
  "blocchi.config.always": "Always",
  "blocchi.config.untilPhase": "up to “{phase}”",
  "blocchi.config.kindField": "Custom field",
  "blocchi.config.kindData": "Module data",
  "blocchi.config.default": "recommended: up to “{phase}”",
  "blocchi.config.richiedente": "Changes by whoever opened it",
  "blocchi.config.saved": "Saved",
  "blocchi.assoc.label": "Editable up to",
  "blocchi.assoc.suffix": " · editable up to “{stage}”",
  "blocchi.baseline": "Baseline {number} dates and estimates cannot be changed by hand: changing them takes a change request, which once approved becomes the next baseline.",
} satisfies Translation<typeof it>;
