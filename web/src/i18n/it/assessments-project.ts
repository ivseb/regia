// Valutazioni sul progetto e sul work package (docs/sviluppo/valutazioni-progetto.md).
import type { Source } from "../types";

export default {
  // Sezione «Valutazioni» del progetto e del work package.
  "assessments.progetto.section.noneProject":
    "Nessuna valutazione sul progetto. Si aprono dalle regole dei processi del progetto e dei work package, oppure a mano.",
  "assessments.progetto.section.noneWp": "Nessuna valutazione su questo work package.",
  "assessments.progetto.section.wholeProject": "Intero progetto",
  "assessments.progetto.section.perProject": "per progetto",
  "assessments.progetto.section.perWp": "per work package",
  "assessments.progetto.section.workPackage": "Work package",
  "assessments.progetto.section.chooseWp": "Scegli il work package",
  "assessments.progetto.section.projectOpen": "{n} obbligatorie aperte sul progetto",
  "assessments.progetto.section.wpOpen": "{n} obbligatorie aperte sui work package",
  // Scheda della valutazione.
  "assessments.progetto.review.project": "Progetto",
  "assessments.progetto.review.workPackage": "Work package",
  // Configurazione dei tipi.
  "assessments.progetto.config.perProgetto": "Per progetto",
  "assessments.progetto.config.perWp": "Per work package (applicazione)",
  "assessments.progetto.config.interoProgetto": "Intero progetto",
  "assessments.progetto.config.ogniWp": "Ogni work package (applicazione)",
  "assessments.progetto.config.ambitoHint":
    "Richiesta e impatto: le regole del processo delle richieste. Progetto e work package: le regole dei processi del progetto e del work package.",
  // Regole a frase.
  "assessments.progetto.regole.soloWp": "Solo per i work package con",
  "assessments.progetto.regole.open_reviewWp": "apri la valutazione «{name}» (solo per i work package con {condition})",
} satisfies Source;
