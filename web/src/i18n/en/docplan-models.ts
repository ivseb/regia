// Traduzione inglese di it/docplan-models.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/docplan-models";

export default {
  "docplan.tpl.duplicate": "Duplicate",
  "docplan.tpl.duplicateOf": "Duplicate: {name}",
  "docplan.tpl.copyName": "{name} (copy)",
  "docplan.tpl.keyAuto": "Filled in from the name; you can change it until you save. It cannot be changed afterwards.",
  "docplan.tpl.buildHint":
    "“Build” marks the phase where the work is built: the work packages created from the request's impacts go into that phase.",
  "docplan.tpl.systemHint": "System templates cannot be edited: to change the phases, duplicate one and adapt it.",
  "docplan.tpl.fase.Analisi": "What is needed is understood and the scope is set.",
  "docplan.tpl.fase.Disegno": "The solution is designed before it is built.",
  "docplan.tpl.fase.Sviluppo": "The work is built; the work packages created from the request go here.",
  "docplan.tpl.fase.Realizzazione": "The work is built; the work packages created from the request go here.",
  "docplan.tpl.fase.Test": "It is checked that everything works as expected.",
  "docplan.tpl.fase.Collaudo": "Whoever receives the work tries it and accepts it.",
  "docplan.tpl.fase.Rilascio": "It goes live.",
  "docplan.tpl.fase.Gara": "The supplier is chosen.",
  "docplan.tpl.fase.Esecuzione": "The supplier delivers what was contracted; the work packages go here.",
  "docplan.tpl.fase.Accettazione": "What was delivered is checked and the contract is closed.",
  "docplan.tpl.when": "Needed when",
  "docplan.tpl.always": "always",
  "docplan.tpl.onlyIf": "only if {when}",
  "docplan.tpl.whenEdit": "Change",
  "docplan.tpl.whenClose": "Close",
  "docplan.tpl.whenEditOf": "Change when phase {name} is needed",
  "docplan.tpl.whenHint":
    "For example: Project size is Large. The project starts with every phase; once the value is filled in, the phases it does not need leave and, if the value changes, come back. A phase does not leave if the project has already started or if it holds work, a milestone or a required document.",
  "docplan.history.phase_added": "Phase back in the plan: {document}",
  "docplan.history.phase_skipped": "Phase removed from the plan, not needed by this project: {document}",
  "docplan.tpl.fasi": "What happens in each phase",
} satisfies Translation<typeof it>;
