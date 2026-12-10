import type { Translation } from "../types";
import type it from "../it/lavoro-vista";

export default {
  "lavoro.vista.finito": "I'm done: {label}",
  "lavoro.vista.chiRivede": "Reviewed by: {who}",
  "lavoro.vista.chiRivedeChiPuo": "Whoever is allowed to close it or send it back reviews it.",
  "lavoro.vista.altro": "More",
  "lavoro.vista.altroLabel": "More: other actions on this work",
  "lavoro.vista.inviata": "Moved to \"{phase}\". Reviewed by: {who}.",
  "lavoro.vista.inviataNessuno": "Moved to \"{phase}\". Whoever can close it or send it back will review it.",
  "lavoro.vista.oreTitolo": "Hours on this work",
  "lavoro.vista.registraOre": "Log hours",
  "lavoro.vista.oreAnnulla": "Cancel",
  "lavoro.vista.oreSalvate": "Hours logged.",
  "lavoro.vista.oreTotale": "Hours logged: {time}",
  "lavoro.vista.oreNessuna": "No hours logged",
  "lavoro.vista.criteriInvito": "No criteria written yet. Write how we know the story is done: click below.",
  "lavoro.vista.criteriVuoti": "No criteria written.",
} satisfies Translation<typeof it>;
