// Traduzione inglese di it/work-view.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-view";

export default {
  "work.vista.finito": "I'm done: {label}",
  "work.vista.chiRivede": "Reviewed by: {who}",
  "work.vista.chiRivedeChiPuo": "Whoever is allowed to close it or send it back reviews it.",
  "work.vista.altro": "More",
  "work.vista.altroLabel": "More: other actions on this work",
  "work.vista.inviata": 'Moved to "{phase}". Reviewed by: {who}.',
  "work.vista.inviataNessuno": 'Moved to "{phase}". Whoever can close it or send it back will review it.',
  "work.vista.oreTitolo": "Hours on this work",
  "work.vista.registraOre": "Log hours",
  "work.vista.oreAnnulla": "Cancel",
  "work.vista.oreSalvate": "Hours logged.",
  "work.vista.oreTotale": "Hours logged: {time}",
  "work.vista.oreNessuna": "No hours logged",
  "work.vista.criteriInvito": "No criteria written yet. Write how we know the story is done: click below.",
  "work.vista.criteriVuoti": "No criteria written.",
} satisfies Translation<typeof it>;
