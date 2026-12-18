// Traduzione inglese di it/settings-solo-model.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-solo-model";

export default {
  "settings.avvio.modello.persona_sola.nome": "Solo person / home lab",
  "settings.avvio.modello.persona_sola.testo":
    "For working alone: tasks, bugs and ideas on a kanban board, with a simple flow (To do, In progress, Done). Turns on work, DevSecOps, Knowledge and architecture; turns off demand and compliance.",
  "settings.avvio.kind.field": "Fields",
  "settings.avvio.kind.team": "Team",
  "settings.avvio.kind.board": "Board",
  "settings.persona.chiave": "Board key",
  "settings.persona.chiaveAiuto":
    "Capital letters and digits, starting with a letter (for example HL). It is part of every item's code, like HL-1.",
  "settings.persona.team": "Team name",
  "settings.persona.teamAiuto":
    "The team working on the board: you are its lead and only member, others can be added later.",
  "settings.persona.teamPredefinito": "Home lab",
  "settings.persona.spento": "turned off",
  "settings.persona.archiviato": "archived",
  "settings.persona.fattoVaiBoard": "Open the board",
  "settings.persona.nota":
    "Story, epic and sprint are archived only if they have no items. The new flow is published as a new version of each type's process: nothing is deleted.",
} satisfies Translation<typeof it>;
