// Traduzione inglese di it/controlRoom.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/controlRoom";

export default {
  "controlRoom.crumb.portfolio": "portfolio",
  "controlRoom.view.main": "Ranking and scenarios",
  "controlRoom.row.up": "Move {key} up (now at position {n})",
  "controlRoom.row.down": "Move {key} down (now at position {n})",
  "controlRoom.rowDetail.mandatoryDown":
    "A regulatory obligation stays above non-mandatory requests: it cannot go below one.",
  "controlRoom.rowDetail.plainUp":
    "Non-mandatory requests stay below regulatory obligations: this one cannot go above one.",
  "controlRoom.rowDetail.plainDown": "This one is already at the bottom of the ranking.",
  "controlRoom.rowDetail.firstUp": "This one is already at the top of the ranking.",
  "controlRoom.drag.handle":
    "Drag {key} to move it in the ranking (now at position {n}). With the keyboard, use the arrows.",
  "controlRoom.drag.refused": "{key} stays where it is. {why}",
  "controlRoom.drag.dismiss": "Dismiss the notice",

  "controlRoom.ranking.projects": "Project status",
  "controlRoom.ranking.projectsHint": "The traffic lights of running projects: time, budget, risks.",
  "controlRoom.simulate.simula": "Simulate",
} satisfies Translation<typeof it>;
