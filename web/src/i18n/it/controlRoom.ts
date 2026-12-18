// Testi dei gruppi di chiavi «controlRoom.crumb.», «controlRoom.view.», «controlRoom.row.», «controlRoom.rowDetail.», «controlRoom.drag.», «controlRoom.ranking.», «controlRoom.simulate.».
import type { Source } from "../types";

export default {
  "controlRoom.crumb.portfolio": "portafoglio",
  "controlRoom.view.main": "Classifica e scenari",
  "controlRoom.row.up": "Sposta {key} più in alto (ora in posizione {n})",
  "controlRoom.row.down": "Sposta {key} più in basso (ora in posizione {n})",
  "controlRoom.rowDetail.mandatoryDown":
    "Un obbligo normativo resta sopra le richieste non obbligatorie: non può scendere sotto una di esse.",
  "controlRoom.rowDetail.plainUp":
    "Le richieste non obbligatorie restano sotto gli obblighi normativi: questa non può salire sopra uno di essi.",
  "controlRoom.rowDetail.plainDown": "Questa è già in fondo alla classifica.",
  "controlRoom.rowDetail.firstUp": "Questa è già in cima alla classifica.",
  "controlRoom.drag.handle":
    "Trascina {key} per spostarlo in graduatoria (ora in posizione {n}). Con la tastiera usa le frecce.",
  "controlRoom.drag.refused": "{key} resta dov'è. {why}",
  "controlRoom.drag.dismiss": "Chiudi l'avviso",

  // Graduatoria: lo stato dei progetti in vista.
  "controlRoom.ranking.projects": "Stato dei progetti",
  "controlRoom.ranking.projectsHint": "I semafori dei progetti in corso: tempi, budget, rischi.",
  "controlRoom.simulate.simula": "Simula",
} satisfies Source;
