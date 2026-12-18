// Difetti di interazione: avviso delle modifiche non salvate, durate scritte a parole.
import type { Source } from "../types";

export default {
  "interactions.nonSalvate": "Hai modifiche non salvate. Se esci da questa pagina andranno perse. Uscire comunque?",
  "interactions.durataNonValida": "«{text}» non è una durata: scrivi per esempio 1h30, 1,5, 2 ore o 45 min.",
} satisfies Source;
