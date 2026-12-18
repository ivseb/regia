// Plan templates: duplicate a template, key generated from the name, one line for every phase of the system templates.
import type { Translation } from "../types";
import type it from "../it/pianodoc-modelli";

export default {
  "pianodoc.tpl.duplicate": "Duplicate",
  "pianodoc.tpl.duplicateOf": "Duplicate: {name}",
  "pianodoc.tpl.copyName": "{name} (copy)",
  "pianodoc.tpl.keyAuto": "Filled in from the name; you can change it until you save. It cannot be changed afterwards.",
  "pianodoc.tpl.buildHint":
    "“Build” marks the phase where the work is built: the work packages created from the request's impacts go into that phase.",
  "pianodoc.tpl.systemHint": "System templates cannot be edited: to change the phases, duplicate one and adapt it.",
  "pianodoc.tpl.fase.Analisi": "What is needed is understood and the scope is set.",
  "pianodoc.tpl.fase.Disegno": "The solution is designed before it is built.",
  "pianodoc.tpl.fase.Sviluppo": "The work is built; the work packages created from the request go here.",
  "pianodoc.tpl.fase.Realizzazione": "The work is built; the work packages created from the request go here.",
  "pianodoc.tpl.fase.Test": "It is checked that everything works as expected.",
  "pianodoc.tpl.fase.Collaudo": "Whoever receives the work tries it and accepts it.",
  "pianodoc.tpl.fase.Rilascio": "It goes live.",
  "pianodoc.tpl.fase.Gara": "The supplier is chosen.",
  "pianodoc.tpl.fase.Esecuzione": "The supplier delivers what was contracted; the work packages go here.",
  "pianodoc.tpl.fase.Accettazione": "What was delivered is checked and the contract is closed.",
  "pianodoc.tpl.when": "Needed when",
  "pianodoc.tpl.always": "always",
  "pianodoc.tpl.onlyIf": "only if {when}",
  "pianodoc.tpl.whenEdit": "Change",
  "pianodoc.tpl.whenClose": "Close",
  "pianodoc.tpl.whenEditOf": "Change when phase {name} is needed",
  "pianodoc.tpl.whenHint":
    "For example: Project size is Large. The project starts with every phase; once the value is filled in, the phases it does not need leave and, if the value changes, come back. A phase does not leave if the project has already started or if it holds work, a milestone or a required document.",
  "pianodoc.history.phase_added": "Phase back in the plan: {document}",
  "pianodoc.history.phase_skipped": "Phase removed from the plan, not needed by this project: {document}",
  "pianodoc.tpl.fasi": "What happens in each phase",
} satisfies Translation<typeof it>;
