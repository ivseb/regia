// Valutazioni sul progetto e sul work package (docs/sviluppo/valutazioni-progetto.md).
import type { Source } from "../types";

export default {
  // Sezione «Valutazioni» del progetto e del work package.
  "valutazioni.progetto.section.noneProject":
    "Nessuna valutazione sul progetto. Si aprono dalle regole dei processi del progetto e dei work package, oppure a mano.",
  "valutazioni.progetto.section.noneWp": "Nessuna valutazione su questo work package.",
  "valutazioni.progetto.section.wholeProject": "Intero progetto",
  "valutazioni.progetto.section.perProject": "per progetto",
  "valutazioni.progetto.section.perWp": "per work package",
  "valutazioni.progetto.section.workPackage": "Work package",
  "valutazioni.progetto.section.chooseWp": "Scegli il work package",
  "valutazioni.progetto.section.projectOpen": "{n} obbligatorie aperte sul progetto",
  "valutazioni.progetto.section.wpOpen": "{n} obbligatorie aperte sui work package",
  // Scheda della valutazione.
  "valutazioni.progetto.review.project": "Progetto",
  "valutazioni.progetto.review.workPackage": "Work package",
  // Configurazione dei tipi.
  "valutazioni.progetto.config.perProgetto": "Per progetto",
  "valutazioni.progetto.config.perWp": "Per work package (applicazione)",
  "valutazioni.progetto.config.interoProgetto": "Intero progetto",
  "valutazioni.progetto.config.ogniWp": "Ogni work package (applicazione)",
  "valutazioni.progetto.config.ambitoHint":
    "Richiesta e impatto: le regole del processo delle richieste. Progetto e work package: le regole dei processi del progetto e del work package.",
  // Regole a frase.
  "valutazioni.progetto.regole.soloWp": "Solo per i work package con",
  "valutazioni.progetto.regole.open_reviewWp": "apri la valutazione «{name}» (solo per i work package con {condition})",
} satisfies Source;
